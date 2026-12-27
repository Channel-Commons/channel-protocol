// Package service implements a service: its access rules, channels and link to
// the network.
package service

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/Channel-Commons/channel-protocol/reference/client"
	"github.com/Channel-Commons/channel-protocol/reference/media"
	"github.com/Channel-Commons/channel-protocol/reference/protocol"
	"github.com/Channel-Commons/channel-protocol/reference/queue"
	"github.com/Channel-Commons/channel-protocol/reference/rpc"
	"github.com/Channel-Commons/channel-protocol/reference/store"
)

// ChannelConfig is a channel, who may use it and what feeds it.
type ChannelConfig struct {
	protocol.Channel
	Access Policy `json:"access"`
	Source string `json:"source,omitempty"` // name of a media source
}

type Config struct {
	Name        string                  `json:"name"`
	Description string                  `json:"description"`
	Owner       string                  `json:"owner"`
	Channels    []ChannelConfig         `json:"channels"`
	Sources     map[string]media.Config `json:"sources,omitempty"`

	// A program that uses this package can add feeds of its own, which channels
	// name as their source, and operations.
	Feeds      map[string]media.Feed `json:"-"`
	Operations []Operation           `json:"-"`
	// Views are pages for AI apps, beside the player's own.
	Views []View `json:"-"`

	Network   string        `json:"-"` // entry URL of the network root
	URL       string        `json:"-"` // where this service answers
	Dir       string        `json:"-"` // where clips are kept, and state unless Store is set
	Store     store.Store   `json:"-"` // where state is kept
	Key       protocol.Key  `json:"-"` // by default it is made and kept with the state
	Heartbeat time.Duration `json:"-"` // default 30 seconds
	HTTP      *http.Client  `json:"-"`
	Log       *slog.Logger  `json:"-"`
}

type state struct {
	Key        protocol.Key               `json:"key,omitzero"`
	Network    protocol.NetworkInfo       `json:"network"`
	Record     protocol.Service           `json:"record"`
	Registered bool                       `json:"registered"`
	Grants     map[string]*protocol.Grant `json:"grants"`
	Queues     map[string]*queue.Queue    `json:"queues"`
	Sequences  map[string]int64           `json:"sequences"`
	Positions  map[string]json.RawMessage `json:"positions,omitempty"` // what each source remembers
	Published  map[string]queue.Seen      `json:"published"`
	Recent     map[string][]recent        `json:"recent,omitempty"` // broadcast items that other copies may not have sent yet
}

type Service struct {
	cfg     Config
	link    *client.Client
	ops     []*rpc.Op
	sources map[string]media.Feed
	added   []*rpc.Op // Config.Operations

	mu        sync.Mutex
	st        *store.Kept[state]
	listeners map[string]map[*listener]bool
	waiting   map[string]chan struct{} // closed when a queue gets an item
}

// listener receives the items of a text broadcast after a sequence number.
type listener struct {
	items chan protocol.Item
	after int64
}

func New(cfg Config) (*Service, error) {
	if err := protocol.CheckName("service name", cfg.Name); err != nil {
		return nil, err
	}
	if err := protocol.CheckName("owner", cfg.Owner); err != nil {
		return nil, err
	}
	if cfg.Heartbeat == 0 {
		cfg.Heartbeat = 30 * time.Second
	}
	if cfg.Store == nil {
		cfg.Store = store.File(filepath.Join(cfg.Dir, "service.json"))
	}
	s := &Service{cfg: cfg, sources: map[string]media.Feed{},
		listeners: map[string]map[*listener]bool{}}
	if err := protocol.CheckChannels(s.channels()); err != nil {
		return nil, err
	}
	var err error
	s.st, err = store.Keep(cfg.Store, func() state {
		return state{Grants: map[string]*protocol.Grant{}, Queues: map[string]*queue.Queue{}, Sequences: map[string]int64{},
			Published: map[string]queue.Seen{}, Positions: map[string]json.RawMessage{}, Recent: map[string][]recent{}}
	})
	if err != nil {
		return nil, err
	}
	s.st.Changed = s.deliver
	for name, c := range cfg.Sources {
		feed, err := media.New(name, c, cfg.Log)
		if err != nil {
			return nil, err
		}
		s.sources[name] = feed
	}
	for name, feed := range cfg.Feeds {
		if s.sources[name] != nil {
			return nil, fmt.Errorf("there are two sources named %s", name)
		}
		s.sources[name] = feed
	}
	for name, feed := range s.sources {
		r, ok := feed.(media.Reporter)
		if memory := s.st.Value.Positions[name]; ok && memory != nil {
			if err := r.Restore(memory); err != nil {
				return nil, fmt.Errorf("source %s cannot continue: %w", name, err)
			}
		}
	}
	for _, c := range cfg.Channels {
		for _, policy := range []string{c.Access.of(protocol.Read), c.Access.of(protocol.Write)} {
			if policy != Open && policy != Ask && policy != Closed {
				return nil, fmt.Errorf("channel %s: unknown access policy %q", c.Path, policy)
			}
		}
		switch isMedia := c.Delivery == protocol.Broadcast && c.Stream != protocol.Text; {
		case isMedia && s.sources[c.Source] == nil:
			return nil, fmt.Errorf("channel %s needs a source", c.Path)
		case c.Delivery == protocol.Queue && c.Source != "":
			return nil, fmt.Errorf("queue %s cannot have a source", c.Path)
		case c.Source != "" && s.sources[c.Source] == nil:
			return nil, fmt.Errorf("channel %s names an unknown source", c.Path)
		case cfg.Sources[c.Source].Folder != "" && c.OnWake != "" && c.OnWake != protocol.Resume:
			return nil, fmt.Errorf("channel %s plays files, so its on_wake can only be resume", c.Path)
		}
	}
	if err := s.checkPlayers(); err != nil {
		return nil, err
	}
	for _, make := range cfg.Operations {
		op, err := make(s)
		if err != nil {
			return nil, err
		}
		s.added = append(s.added, op)
	}
	names := map[string]bool{}
	for _, op := range s.operations() {
		if names[op.Info.Name] {
			return nil, fmt.Errorf("there are two operations named %s", op.Info.Name)
		}
		names[op.Info.Name] = true
	}
	if err := s.checkViews(s.operations()); err != nil {
		return nil, err
	}
	if err := store.Again(s.prepare); err != nil {
		return nil, err
	}
	s.link = client.New(cfg.Network, s.key(), cfg.HTTP, false)
	return s, nil
}

// prepare adds what the configuration says to the state.
func (s *Service) prepare() error {
	if s.cfg.Key.IsZero() && s.st.Value.Key.IsZero() {
		s.st.Value.Key = protocol.NewKey()
	}
	for _, c := range s.cfg.Channels {
		if c.Delivery == protocol.Queue {
			if q := s.st.Value.Queues[c.Path]; q == nil {
				s.st.Value.Queues[c.Path] = queue.New(c.QueueMode)
			} else {
				q.Mode = c.QueueMode
			}
		}
	}
	return s.save()
}

// key signs for the service.
func (s *Service) key() protocol.Key {
	if !s.cfg.Key.IsZero() {
		return s.cfg.Key
	}
	return s.st.Value.Key
}

func (s *Service) save() error { return s.st.Save() }

// unread is how long a copy may go on without reading the shared state. After
// that it cannot know who still has access.
const unread = 3 * time.Second

// refresh takes over what other copies of the service have saved. The lock
// must be held.
func (s *Service) refresh() error {
	if err := s.st.Refresh(); err != nil {
		s.cfg.Log.Error("state not read", "error", err)
		return protocol.Errorf(protocol.Unavailable, "%s cannot read its records now", s.cfg.Name)
	}
	return nil
}

// again repeats an operation when another copy of the service changed the
// state first.
func again[In, Out any](op func(context.Context, *rpc.Caller, In) (Out, error)) func(context.Context, *rpc.Caller, In) (Out, error) {
	return func(ctx context.Context, c *rpc.Caller, in In) (out Out, err error) {
		err = store.Again(func() error { out, err = op(ctx, c, in); return err })
		return out, err
	}
}

func (s *Service) channels() []protocol.Channel {
	var out []protocol.Channel
	for _, c := range s.cfg.Channels {
		out = append(out, c.Channel)
	}
	return out
}

func (s *Service) channel(path string) (*ChannelConfig, error) {
	for i := range s.cfg.Channels {
		if s.cfg.Channels[i].Path == path {
			return &s.cfg.Channels[i], nil
		}
	}
	return nil, protocol.Errorf(protocol.NotFound, "%s has no channel %s", s.cfg.Name, path)
}

// Run follows the service's registration and runs its sources until ctx ends.
func (s *Service) Run(ctx context.Context) {
	var running sync.WaitGroup
	defer running.Wait()
	for _, src := range s.sources {
		running.Go(func() { src.Run(ctx) })
	}
	for _, c := range s.cfg.Channels {
		if c.Source == "" || c.Stream != protocol.Text {
			continue
		}
		if src, ok := s.sources[c.Source].(*media.Source); ok {
			go src.Captions(ctx, func(t protocol.Timeline, at float64, text string) {
				item := protocol.Item{ID: client.NewID(), Writer: s.cfg.Owner, MediaType: "text/plain", Content: text, Timeline: t.ID, MediaTime: &at}
				if err := store.Again(func() error { _, err := s.send(c.Path, item, false); return err }); err != nil {
					s.cfg.Log.Error("caption not sent", "error", err)
				}
			})
		}
	}
	for name, src := range s.sources {
		if r, ok := src.(media.Reporter); ok {
			running.Go(func() { s.follow(ctx, name, r) })
		}
	}
	if s.st.Shared() {
		running.Go(func() { s.watch(ctx) })
	}
	for {
		wait := min(2*time.Second, s.cfg.Heartbeat)
		if s.sync(ctx) {
			wait = s.cfg.Heartbeat
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
		}
	}
}

// sync asks the network for this service's registration and sends a heartbeat.
func (s *Service) sync(ctx context.Context) bool {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	d, err := s.link.Describe(ctx, s.cfg.Network) // never cached, so a replaced root is noticed
	if err != nil {
		s.cfg.Log.Warn("network root not reachable", "error", err)
		return s.registered()
	}
	s.mu.Lock()
	if s.st.Value.Network.Key == "" {
		s.st.Value.Network = d.Network
		if err := s.save(); err != nil {
			s.cfg.Log.Error("state not saved", "error", err)
		}
	}
	replaced := s.st.Value.Network.Key != d.Network.Key || s.st.Value.Network.Name != d.Network.Name
	if !replaced {
		s.st.Value.Network = d.Network // the ways to sign in can change
	}
	s.mu.Unlock()
	if replaced {
		s.mu.Lock()
		s.st.Value.Registered = false
		if err := s.save(); err != nil {
			s.cfg.Log.Error("state not saved", "error", err)
		}
		s.mu.Unlock()
		s.cfg.Log.Error("the network root has another name or key than before, so its identities cannot be checked. " +
			"If the network was replaced on purpose, delete this service's state and register it again")
		return true // nothing to wait for, so check at the heartbeat's pace
	}
	err = s.link.Root(ctx, "write_item", protocol.WriteRequest{Channel: "/", ID: client.NewID(),
		Content: string(mustJSON(protocol.Message{Type: "service.heartbeat", Body: protocol.MessageBody{Name: s.cfg.Name}}))}, nil)
	var record *protocol.Service
	if err == nil {
		record, err = s.link.Find(ctx, s.cfg.Name)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	was := s.st.Value.Registered
	switch protocol.Code(err) {
	case "":
		s.st.Value.Record = *record
		s.st.Value.Registered = record.Owner == s.cfg.Owner
	case protocol.NotFound, protocol.AccessDenied:
		s.st.Value.Registered = false
	default:
		s.cfg.Log.Warn("registration not checked", "error", err)
		return was
	}
	if was != s.st.Value.Registered {
		s.cfg.Log.Info("registration changed", "registered", s.st.Value.Registered, "owner", s.st.Value.Record.Owner)
	}
	var old []recent
	for path := range s.st.Value.Recent { // nothing broadcast is kept
		old = append(old, s.trim(path, backlog)...)
	}
	if err := s.save(); errors.Is(err, store.ErrChanged) {
		// Another copy was first. This is tidying, and the next heartbeat does it.
	} else if err != nil {
		s.cfg.Log.Error("state not saved", "error", err)
	} else {
		s.discard(old)
	}
	return s.st.Value.Registered
}

func mustJSON(v any) []byte {
	raw, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return raw
}

func (s *Service) registered() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.st.Value.Registered
}

func (s *Service) ready() error {
	s.mu.Lock()
	if !s.st.Value.Registered { // unless another copy has just learned that it is
		_ = s.refresh()
	}
	s.mu.Unlock()
	if !s.registered() {
		return protocol.Errorf(protocol.Unavailable, "%s is not registered on its network", s.cfg.Name)
	}
	return nil
}

func (s *Service) authenticate(bearer string) (*rpc.Caller, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.refresh(); err != nil {
		return nil, err
	}
	c, err := protocol.Verify(bearer, protocol.TokenKind, s.st.Value.Network.Key)
	if err != nil {
		return nil, err
	}
	if c.Issuer != s.st.Value.Network.Name || c.Audience != s.st.Value.Record.Address || c.Subject == "" {
		return nil, protocol.Errorf(protocol.Unauthenticated, "the token is for another service or network")
	}
	return &rpc.Caller{Identity: c.Subject, Act: c.Act, App: c.App}, nil
}

func (s *Service) operations() []*rpc.Op {
	describe := rpc.Define("describe", "GET", "/.well-known/channel", "Describe this service and its operations", s.describe)
	describe.Public = true
	ops := []*rpc.Op{
		describe,
		rpc.Define("request_access", "POST", "/v1/access", "Ask for read or write access to a channel", again(s.requestAccess)),
		rpc.Define("list_access", "GET", "/v1/access", "List your grants, or all grants if you own the service", s.listAccess),
		rpc.Define("decide_access", "POST", "/v1/access/decisions", "Owner only: grant, refuse or withdraw access", again(s.decideAccess)),
		rpc.Define("connect", "POST", "/v1/connections", "Learn where and how to receive a broadcast", s.connect),
		rpc.Define("listen", "", "", "Receive items from a text broadcast as they are sent", s.listen),
		rpc.Define("publish", "POST", "/v1/broadcast/items", "Send an item to a text broadcast", again(s.publish)),
		rpc.Define("inspect_queue", "GET", "/v1/queue", "List queue items without their content", s.inspect),
		rpc.Define("write_item", "POST", "/v1/queue/items", "Add an item to a queue", again(s.write)),
		rpc.Define("pull_item", "POST", "/v1/queue/pulls", "Lease the next queue item", again(s.pull)),
		rpc.Define("ack_item", "POST", "/v1/queue/acknowledgements", "Consume a leased queue item", again(s.ack)),
	}
	return append(append(ops, s.playerOps()...), s.added...)
}

// Handler serves the service's interfaces.
func (s *Service) Handler() http.Handler {
	s.ops = s.operations()
	server := &rpc.Server{Name: s.cfg.Name, Ops: s.ops, Authenticate: s.authenticate, Ready: s.ready, Log: s.cfg.Log}
	server.Channel = func(w http.ResponseWriter, r *http.Request) { s.openStream(server, w, r) }
	server.Routes = map[string]http.HandlerFunc{
		"GET /v1/queue/clips/{lease}":        func(w http.ResponseWriter, r *http.Request) { s.clip(server, w, r, false) },
		"GET /v1/queue/clips/{lease}/stream": func(w http.ResponseWriter, r *http.Request) { s.clip(server, w, r, true) },
	}
	server.SignIn = func() string {
		s.mu.Lock()
		defer s.mu.Unlock()
		if !slices.Contains(s.st.Value.Network.Identification, protocol.ByOAuth) {
			return ""
		}
		return s.cfg.URL + rpc.ResourcePath + "/mcp"
	}
	for _, path := range []string{"", "/mcp"} {
		server.Routes["GET "+rpc.ResourcePath+path] = func(w http.ResponseWriter, r *http.Request) {
			if server.SignIn() == "" {
				rpc.WriteError(w, protocol.Errorf(protocol.NotFound, "apps cannot sign in here"))
				return
			}
			rpc.WriteResource(w, s.cfg.Name, s.cfg.URL+path, s.cfg.Network)
		}
	}
	s.serveViews(server)
	return server.Handler()
}

func (s *Service) describe(ctx context.Context, _ *rpc.Caller, _ protocol.Empty) (protocol.Description, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	d := protocol.Description{Role: "service", Revisions: protocol.Revisions, Network: s.st.Value.Network,
		Key: s.key().Public(), Registered: s.st.Value.Registered,
		Interfaces: protocol.Interfaces{REST: s.cfg.URL, MCP: s.cfg.URL + "/mcp"},
		Service: protocol.Service{Name: s.cfg.Name, Description: s.cfg.Description, URL: s.cfg.URL,
			Owner: s.cfg.Owner, Channels: s.channels()}}
	if s.st.Value.Registered {
		offered := d.Service
		d.Service = s.st.Value.Record
		if !matches(offered, d.Service) {
			d.Offered = &offered
		}
	} else if s.st.Value.Network.Name != "" {
		d.Consent = s.key().Sign(protocol.ConsentKind, protocol.Claims{Key: s.key().Public(),
			Audience: s.st.Value.Network.Name, Subject: s.cfg.Name, Owner: s.cfg.Owner})
	}
	for _, op := range s.ops {
		info := op.Info
		if info.Name == "listen" {
			info.Method, info.Path = "GET", "{channel}"
		}
		d.Operations = append(d.Operations, info)
	}
	return d, nil
}

// matches reports whether the owner has registered what this process offers.
func matches(offered, record protocol.Service) bool {
	channels := slices.Clone(record.Channels)
	for i := range channels {
		channels[i].Address = ""
	}
	return offered.Description == record.Description && slices.Equal(offered.Channels, channels)
}

func (s *Service) requestAccess(_ context.Context, c *rpc.Caller, in protocol.AccessRequest) (protocol.GrantResult, error) {
	ch, err := s.channel(in.Channel)
	if err == nil {
		err = checkRight(in.Right)
	}
	if err != nil {
		return protocol.GrantResult{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	g := protocol.Grant{Identity: c.Identity, Channel: in.Channel, Right: in.Right, Status: "granted"}
	if c.Identity == s.st.Value.Record.Owner {
		return protocol.GrantResult{Grant: g}, nil
	}
	old := s.current(c.Identity, in.Channel, in.Right)
	if old != nil && old.Status != "expired" {
		return protocol.GrantResult{Grant: *old}, nil
	}
	switch policy := ch.Access.of(in.Right); {
	case policy == Closed: // not stored, so a later change of policy applies
		g.Status = "refused"
		return protocol.GrantResult{Grant: g}, nil
	case policy == Ask || old != nil:
		g.Status = "pending"
	}
	s.st.Value.Grants[grantKey(c.Identity, in.Channel, in.Right)] = &g
	s.cfg.Log.Info("access requested", "identity", c.Identity, "channel", in.Channel, "right", in.Right, "status", g.Status, "act", c.Act)
	return protocol.GrantResult{Grant: g}, s.save()
}

func (s *Service) listAccess(_ context.Context, c *rpc.Caller, in protocol.AccessList) (protocol.GrantList, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := protocol.GrantList{Grants: []protocol.Grant{}}
	for _, stored := range s.st.Value.Grants {
		g := s.current(stored.Identity, stored.Channel, stored.Right)
		if (c.Identity == s.st.Value.Record.Owner || g.Identity == c.Identity) && (in.Channel == "" || g.Channel == in.Channel) {
			out.Grants = append(out.Grants, *g)
		}
	}
	slices.SortFunc(out.Grants, func(a, b protocol.Grant) int {
		return strings.Compare(grantKey(a.Identity, a.Channel, a.Right), grantKey(b.Identity, b.Channel, b.Right))
	})
	return out, nil
}

func (s *Service) decideAccess(_ context.Context, c *rpc.Caller, in protocol.AccessDecision) (protocol.GrantResult, error) {
	var out protocol.GrantResult
	s.mu.Lock()
	defer s.mu.Unlock()
	if c.Identity != s.st.Value.Record.Owner {
		return out, protocol.Errorf(protocol.AccessDenied, "only the owner can decide access")
	}
	if c.App != "" {
		return out, protocol.Errorf(protocol.AccessDenied, "an app cannot decide access. The owner must do it")
	}
	_, err := s.channel(in.Channel)
	if err == nil {
		err = checkRight(in.Right)
	}
	if err == nil {
		err = protocol.CheckName("identity", in.Identity)
	}
	if err != nil {
		return out, err
	}
	if in.Identity == s.st.Value.Record.Owner {
		return out, protocol.Errorf(protocol.InvalidRequest, "the owner always has access")
	}
	g := &protocol.Grant{Identity: in.Identity, Channel: in.Channel, Right: in.Right}
	switch in.Decision {
	case "grant":
		g.Status = "granted"
		if in.ExpiresIn < 0 || in.ExpiresIn > 10*365*24*3600 {
			return out, protocol.Errorf(protocol.InvalidRequest, "expires_in is out of range")
		}
		if in.ExpiresIn > 0 {
			t := time.Now().Add(time.Duration(in.ExpiresIn) * time.Second).UTC()
			g.ExpiresAt = &t
		}
	case "refuse":
		g.Status = "refused"
	case "withdraw":
		g.Status = "withdrawn"
	default:
		return out, protocol.Errorf(protocol.InvalidRequest, "decision must be grant, refuse or withdraw")
	}
	s.st.Value.Grants[grantKey(in.Identity, in.Channel, in.Right)] = g
	s.cfg.Log.Info("access decided", "identity", in.Identity, "channel", in.Channel, "right", in.Right, "status", g.Status)
	return protocol.GrantResult{Grant: *g}, s.save()
}

// queueFor checks the channel and the right. The lock must be held.
func (s *Service) queueFor(c *rpc.Caller, path, right string) (*queue.Queue, error) {
	ch, err := s.channel(path)
	if err != nil {
		return nil, err
	}
	if err := s.allowed(c.Identity, path, right); err != nil {
		return nil, err
	}
	if ch.Delivery != protocol.Queue {
		return nil, protocol.Errorf(protocol.InvalidRequest, "%s is a broadcast, not a queue", path)
	}
	return s.st.Value.Queues[path], nil
}

func (s *Service) inspect(_ context.Context, c *rpc.Caller, in protocol.InspectRequest) (protocol.ItemList, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	q, err := s.queueFor(c, in.Channel, protocol.Read)
	if err != nil {
		return protocol.ItemList{}, err
	}
	limit, err := queue.Limit(in.Limit)
	if err != nil {
		return protocol.ItemList{}, err
	}
	return protocol.ItemList{Items: q.Inspect(c.Identity, limit, time.Now())}, nil
}

func (s *Service) write(_ context.Context, c *rpc.Caller, in protocol.WriteRequest) (protocol.ItemResult, error) {
	var out protocol.ItemResult
	s.mu.Lock()
	defer s.mu.Unlock()
	q, err := s.queueFor(c, in.Channel, protocol.Write)
	if err != nil {
		return out, err
	}
	if (in.Content == "") == (in.ContentBase64 == "") {
		return out, protocol.Errorf(protocol.InvalidRequest, "give either content or content_base64")
	}
	ch, _ := s.channel(in.Channel)
	if (ch.Stream == protocol.Text) != (in.Content != "") {
		return out, protocol.Errorf(protocol.InvalidRequest, "a %s queue takes %s", ch.Stream,
			map[bool]string{true: "content", false: "content_base64"}[ch.Stream == protocol.Text])
	}
	digest := queue.Digest(in.Content, in.ContentBase64, in.MediaType)
	old, err := queue.Retry(q.Seen, c.Identity, in.ID, digest)
	if err != nil {
		return out, err
	}
	if old != nil {
		return protocol.ItemResult{Item: *old}, s.save() // the first attempt may have failed here
	}
	e := queue.Entry{Item: protocol.Item{ID: in.ID, Writer: c.Identity, MediaType: in.MediaType, Content: in.Content, Size: len(in.Content)}}
	if in.ContentBase64 != "" {
		raw, err := base64.StdEncoding.DecodeString(in.ContentBase64)
		if err != nil {
			return out, protocol.Errorf(protocol.InvalidRequest, "content_base64 is not valid base64")
		}
		if in.MediaType == "" {
			return out, protocol.Errorf(protocol.InvalidRequest, "bytes need a media_type")
		}
		e.Item.Size = len(raw)
		e.Blob = "blob-" + client.NewID()
		if err := os.MkdirAll(s.cfg.Dir, 0o700); err != nil {
			return out, err
		}
		if err := os.WriteFile(filepath.Join(s.cfg.Dir, e.Blob), raw, 0o600); err != nil {
			return out, err
		}
	} else if in.MediaType == "" {
		e.Item.MediaType = "text/plain"
	}
	out.Item = q.Add(e)
	queue.Remember(q.Seen, digest, out.Item)
	if err := s.save(); err != nil {
		if e.Blob != "" {
			_ = os.Remove(filepath.Join(s.cfg.Dir, e.Blob))
		}
		return out, err
	}
	s.arrived(in.Channel)
	return out, nil
}

func (s *Service) pull(_ context.Context, c *rpc.Caller, in protocol.PullRequest) (protocol.PullResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	q, err := s.queueFor(c, in.Channel, protocol.Read)
	if err != nil {
		return protocol.PullResult{}, err
	}
	life, err := queue.Life(in.LeaseSeconds)
	if err != nil {
		return protocol.PullResult{}, err
	}
	e, lease, expires := q.Pull(c.Identity, life, time.Now())
	if e == nil {
		return protocol.PullResult{}, nil
	}
	item := e.Item
	if e.Blob != "" {
		item.URL = s.st.Value.Record.URL + "/v1/queue/clips/" + lease
		if media.Streamable(item.MediaType) {
			item.StreamURL = item.URL + "/stream"
		}
	}
	return protocol.PullResult{Item: &item, Lease: lease, LeaseExpiresAt: &expires}, s.save()
}

func (s *Service) ack(_ context.Context, c *rpc.Caller, in protocol.AckRequest) (protocol.AckResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	q, err := s.queueFor(c, in.Channel, protocol.Read)
	if err != nil {
		return protocol.AckResult{}, err
	}
	gone, err := q.Ack(c.Identity, in.Lease, time.Now())
	if err != nil {
		return protocol.AckResult{}, err
	}
	if err := s.save(); err != nil {
		return protocol.AckResult{}, err
	}
	if gone != nil && gone.Blob != "" {
		if err := os.Remove(filepath.Join(s.cfg.Dir, gone.Blob)); err != nil {
			s.cfg.Log.Warn("clip not deleted", "error", err)
		}
	}
	return protocol.AckResult{Consumed: true}, nil
}
