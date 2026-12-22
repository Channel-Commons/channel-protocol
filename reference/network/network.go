// Package network implements the network root.
package network

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/Channel-Commons/channel-protocol/reference/client"
	"github.com/Channel-Commons/channel-protocol/reference/protocol"
	"github.com/Channel-Commons/channel-protocol/reference/queue"
	"github.com/Channel-Commons/channel-protocol/reference/rpc"
	"github.com/Channel-Commons/channel-protocol/reference/store"
)

type Config struct {
	Name       string        // the network, such as example.net
	Address    string        // where the root answers. Defaults to Name
	URL        string        // base URL of the root
	Dir        string        // where state is kept
	StaleAfter time.Duration // default 90 seconds
	TokenLife  time.Duration // default and maximum 10 minutes
	AllowURL   bool          // let owners name a service URL, for local use
	HTTP       *http.Client  // used to forward requests
	Log        *slog.Logger

	// Identify says whose connection comes from an address, or "". With it,
	// people need no key.
	Identify func(ctx context.Context, remote string) (string, error)
	// People are added if they are not registered yet. Unless it is nil, apps
	// of anyone else are signed out.
	People []protocol.Identity
	// Closed refuses new identities that register with a key.
	Closed bool
	// Apps lists the client identifiers of apps that may ask people to sign
	// in. Each is the URL of the app's own description.
	Apps []string
	// Views lists the services whose views the network offers to AI apps. A
	// view is a page that can have the app call its service's tools, with the
	// person's rights. Views are not part of the draft.
	Views      []string
	RenewAgain time.Duration // how long a used renewal token still works, default 30 seconds
}

type member struct {
	protocol.Identity
	Key string `json:"key"`
}

type listing struct {
	protocol.Service
	Key       string    `json:"key"`
	Seen      time.Time `json:"seen"`
	Withdrawn bool      `json:"withdrawn,omitempty"`
}

type state struct {
	Key        protocol.Key        `json:"key"`
	Identities map[string]*member  `json:"identities"`
	Services   map[string]*listing `json:"services"`
	Queue      *queue.Queue        `json:"queue"`
	Replies    map[string]string   `json:"replies"` // sender and message id to reply
	Apps       map[string]*signIn  `json:"apps,omitempty"`
}

type Network struct {
	cfg  Config
	path string
	via  *client.REST
	web  *http.Client // for descriptions of apps
	mu   sync.Mutex
	s    state

	offers  map[string]*offers // by URL
	clients map[string]*clientInfo
	asks    map[string]*ask // waiting for a person, by hash
	codes   map[string]*ask // by hash
}

func New(cfg Config) (*Network, error) {
	if cfg.Address == "" {
		cfg.Address = cfg.Name
	}
	if cfg.StaleAfter == 0 {
		cfg.StaleAfter = 90 * time.Second
	}
	if cfg.RenewAgain == 0 {
		cfg.RenewAgain = 30 * time.Second
	}
	if cfg.TokenLife == 0 || cfg.TokenLife > protocol.MaxTokenLife {
		cfg.TokenLife = protocol.MaxTokenLife
	}
	n := &Network{cfg: cfg, path: filepath.Join(cfg.Dir, "network.json"), via: &client.REST{HTTP: client.Direct(cfg.HTTP), Most: maxAnswer},
		web: client.Direct(&http.Client{}), offers: map[string]*offers{}, clients: map[string]*clientInfo{}, asks: map[string]*ask{}, codes: map[string]*ask{}}
	n.s = state{Identities: map[string]*member{}, Services: map[string]*listing{},
		Queue: queue.New(protocol.Remove), Replies: map[string]string{}, Apps: map[string]*signIn{}}
	if err := store.Load(n.path, &n.s); err != nil {
		return nil, err
	}
	if n.s.Key.IsZero() {
		n.s.Key = protocol.NewKey()
	}
	for _, p := range cfg.People {
		if err := protocol.CheckName("id", p.ID); err != nil {
			return nil, err
		}
		if m := n.s.Identities[p.ID]; m == nil {
			n.s.Identities[p.ID] = &member{Identity: p}
		} else if m.Key != "" {
			cfg.Log.Warn("this person registered with a key before, and that key still works", "identity", p.ID)
		}
	}
	for id, s := range n.s.Apps {
		listed := cfg.People == nil || slices.ContainsFunc(cfg.People, func(p protocol.Identity) bool { return p.ID == s.Identity })
		if !n.canSignIn() || !listed || !slices.Contains(cfg.Apps, s.Client) {
			cfg.Log.Info("app signed out, because it or its person is no longer listed", "app", s.Name, "identity", s.Identity)
			delete(n.s.Apps, id)
		}
	}
	return n, n.save()
}

// memberKey stands in for the key of a person who has none.
func memberKey(id string) string { return "identity:" + id }

func (n *Network) save() error { return store.Save(n.path, &n.s) }

// authenticate accepts a proof from any key, or a token addressed to the root.
func (n *Network) authenticate(bearer string) (*rpc.Caller, error) {
	n.mu.Lock()
	defer n.mu.Unlock()
	if protocol.Kind(bearer) == protocol.TokenKind {
		c, err := protocol.Verify(bearer, protocol.TokenKind, n.s.Key.Public())
		if err != nil {
			return nil, err
		}
		m := n.s.Identities[c.Subject]
		if c.Audience != n.cfg.Address || c.Issuer != n.cfg.Name || m == nil {
			return nil, protocol.Errorf(protocol.Unauthenticated, "the token is not for this network root")
		}
		// Removing an app takes effect at once here.
		if s := n.s.Apps[c.SignIn]; c.App != "" && (s == nil || s.Identity != m.ID) {
			return nil, protocol.Errorf(protocol.Unauthenticated, "%s no longer allows %s", m.ID, c.App)
		}
		caller := &rpc.Caller{Key: m.Key, Identity: m.ID, App: c.App, SignIn: c.SignIn, Until: c.ExpiresAt}
		if caller.Key == "" {
			caller.Key = memberKey(m.ID)
		}
		return caller, nil
	}
	c, err := protocol.Verify(bearer, protocol.ProofKind, "")
	if err != nil {
		return nil, err
	}
	if c.Audience != n.cfg.Name {
		return nil, protocol.Errorf(protocol.Unauthenticated, "the proof is for another network")
	}
	caller := &rpc.Caller{Key: c.Key}
	for _, m := range n.s.Identities {
		if m.Key == c.Key {
			caller.Identity = m.ID
		}
	}
	for _, l := range n.s.Services {
		if l.Key == c.Key && !l.Withdrawn {
			caller.Service = l.Name
		}
	}
	return caller, nil
}

func needIdentity(c *rpc.Caller) error {
	if c.Identity == "" {
		return protocol.Errorf(protocol.AccessDenied, "register an identity first")
	}
	return nil
}

func needMember(c *rpc.Caller) error {
	if c.Service != "" {
		return nil
	}
	return needIdentity(c)
}

func rootChannel(path string) error {
	if path != "/" {
		return protocol.Errorf(protocol.NotFound, "the network root has no channel %s", path)
	}
	return nil
}

// Handler serves the root.
func (n *Network) Handler() http.Handler {
	s := &rpc.Server{Name: n.cfg.Name, Authenticate: n.authenticate, Ready: func() error { return nil }, Log: n.cfg.Log,
		Tools: n.tools, Guarded: len(n.cfg.Views) > 0, Recognise: n.recognisedCaller, Routes: n.signInRoutes(),
		Instructions: "A Channel network. Tools named SERVICE__OPERATION act on that service at once and for everyone who uses its channel. " +
			"search finds services and channels. An operation that needs a right you lack is refused. request_access asks the owner for it."}
	if n.canSignIn() {
		s.SignIn = func() string { return n.cfg.URL + rpc.ResourcePath + "/mcp" }
	}
	describe := rpc.Define("describe", "GET", "/.well-known/channel", "Describe this service and its operations",
		func(context.Context, *rpc.Caller, protocol.Empty) (protocol.Description, error) {
			return n.describe(s), nil
		})
	describe.Public = true
	token := rpc.Define("issue_token", "POST", "/v1/tokens", "Get a token for one service", n.token)
	token.Recognised = n.cfg.Identify != nil
	s.Ops = []*rpc.Op{
		describe,
		rpc.Define("write_item", "POST", "/v1/queue/items", "Send a registration message to the network", n.write),
		rpc.Define("inspect_queue", "GET", "/v1/queue", "List replies waiting for you, without content", n.inspect),
		rpc.Define("pull_item", "POST", "/v1/queue/pulls", "Lease your next reply", n.pull),
		rpc.Define("ack_item", "POST", "/v1/queue/acknowledgements", "Consume a leased reply", n.ack),
		token,
		rpc.Define("search", "GET", "/v1/services", "Find services and channels", n.search),
		rpc.Define("get_service", "GET", "/v1/services/{name}", "Look up one service", n.lookup),
		rpc.Define("request_access", "POST", "/v1/access", "Forward an access request to a service", n.forwardAccess),
		rpc.Define("connect", "POST", "/v1/connections", "Ask a service how to receive a broadcast", n.forwardConnect),
		rpc.Define("call_service", "POST", "/v1/calls", "Use an operation that a service adds. get_service lists them", n.callService),
		rpc.Define("list_apps", "GET", "/v1/apps", "List the apps that you allow to act for you", n.listApps),
		rpc.Define("remove_app", "POST", "/v1/apps/removals", "Stop an app from acting for you", n.removeApp),
	}
	return n.recognised(s.Handler())
}

func (n *Network) describe(s *rpc.Server) protocol.Description {
	var ways []string
	if !n.cfg.Closed {
		ways = append(ways, protocol.ByKey)
	}
	if n.cfg.Identify != nil {
		ways = append(ways, protocol.ByConnection)
	}
	if n.canSignIn() {
		ways = append(ways, protocol.ByOAuth)
	}
	d := protocol.Description{Role: "network", Revisions: protocol.Revisions, Registered: true,
		Network: protocol.NetworkInfo{Name: n.cfg.Name, Key: n.s.Key.Public(), Identification: ways}, Key: n.s.Key.Public(),
		Interfaces: protocol.Interfaces{REST: n.cfg.URL, MCP: n.cfg.URL + "/mcp"},
		Service: protocol.Service{Name: "network", Description: "Registers identities and services", Address: n.cfg.Address,
			URL: n.cfg.URL, Status: "online", Channels: []protocol.Channel{{Name: "Administration",
				Description: "Registration messages and private replies", Path: "/", Address: n.cfg.Address + "/",
				Delivery: protocol.Queue, Stream: protocol.Text, QueueMode: protocol.Remove}}}}
	for _, op := range s.Ops {
		d.Operations = append(d.Operations, op.Info)
	}
	return d
}

func (n *Network) write(_ context.Context, c *rpc.Caller, in protocol.WriteRequest) (protocol.ItemResult, error) {
	var out protocol.ItemResult
	if err := rootChannel(in.Channel); err != nil {
		return out, err
	}
	if c.App != "" {
		return out, protocol.Errorf(protocol.AccessDenied, "an app cannot register or change anything here. The person must")
	}
	if in.ContentBase64 != "" || len(in.Content) > 1<<20 {
		return out, protocol.Errorf(protocol.InvalidRequest, "a registration message is JSON text of at most 1 MB")
	}
	d := json.NewDecoder(strings.NewReader(in.Content))
	d.DisallowUnknownFields()
	var m protocol.Message
	if err := d.Decode(&m); err != nil {
		return out, protocol.Errorf(protocol.InvalidRequest, "the message is not valid: %s", strings.TrimPrefix(err.Error(), "json: "))
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	if m.Type == "service.heartbeat" {
		l := n.s.Services[m.Body.Name]
		if l == nil || l.Withdrawn {
			return out, protocol.Errorf(protocol.NotFound, "no service %s", m.Body.Name)
		}
		if l.Key != c.Key {
			return out, protocol.Errorf(protocol.AccessDenied, "only the service can send its heartbeat")
		}
		l.Seen = time.Now().UTC()
		return protocol.ItemResult{Item: protocol.Item{ID: in.ID, Writer: l.Name, WrittenAt: l.Seen}}, n.save()
	}
	digest := queue.Digest(in.Content)
	old, err := queue.Retry(n.s.Queue.Seen, c.Key, in.ID, digest)
	if err != nil {
		return out, err
	}
	if old != nil {
		n.offer(c.Key, in.ID, n.s.Replies[c.Key+" "+in.ID])
		return protocol.ItemResult{Item: *old}, n.save()
	}
	n.s.Queue.Next++
	out.Item = protocol.Item{ID: in.ID, Sequence: n.s.Queue.Next, Writer: c.Key, MediaType: "application/json",
		Size: len(in.Content), WrittenAt: time.Now().UTC()}
	queue.Remember(n.s.Queue.Seen, digest, out.Item)
	reply := protocol.Reply{InReplyTo: in.ID, OK: true}
	if err := n.apply(c, m, &reply); err != nil {
		reply = protocol.Reply{InReplyTo: in.ID, Error: protocol.AsError(err)}
	}
	raw, err := json.Marshal(reply)
	if err != nil {
		return out, err
	}
	n.s.Replies[c.Key+" "+in.ID] = string(raw)
	n.offer(c.Key, in.ID, string(raw))
	n.cfg.Log.Info("registration", "type", m.Type, "ok", reply.OK)
	return out, n.save()
}

// offer queues a reply unless the same one is still waiting.
func (n *Network) offer(key, id, reply string) {
	for _, e := range n.s.Queue.Entries {
		if e.To == key && e.Item.ID == "r-"+id {
			return
		}
	}
	n.s.Queue.Add(queue.Entry{To: key, Item: protocol.Item{ID: "r-" + id, Writer: n.cfg.Name,
		MediaType: "application/json", Size: len(reply), Content: reply}})
}

func (n *Network) apply(c *rpc.Caller, m protocol.Message, reply *protocol.Reply) error {
	switch m.Type {
	case "identity.register":
		return n.registerIdentity(c, m.Body, reply)
	case "service.register":
		return n.registerService(c, m.Body, reply)
	case "service.update", "service.withdraw":
		l := n.s.Services[m.Body.Name]
		if l == nil || l.Withdrawn {
			return protocol.Errorf(protocol.NotFound, "no service %s", m.Body.Name)
		}
		if c.Identity == "" || c.Identity != l.Owner {
			return protocol.Errorf(protocol.AccessDenied, "only the owner can change %s", l.Name)
		}
		if m.Type == "service.withdraw" {
			l.Withdrawn = true
			reply.Service = &l.Service
			return nil
		}
		next := l.Service
		if m.Body.Description != "" {
			next.Description = m.Body.Description
		}
		if m.Body.Channels != nil {
			next.Channels = m.Body.Channels
		}
		if err := complete(&next); err != nil {
			return err
		}
		l.Service = next
		reply.Service = n.view(l)
		return nil
	}
	return protocol.Errorf(protocol.InvalidRequest, "unknown message type %q", m.Type)
}

func (n *Network) registerIdentity(c *rpc.Caller, b protocol.MessageBody, reply *protocol.Reply) error {
	if err := protocol.CheckName("id", b.ID); err != nil {
		return err
	}
	if err := protocol.CheckText("display_name", b.DisplayName, 100, false); err != nil {
		return err
	}
	if c.Identity != "" {
		return protocol.Errorf(protocol.Conflict, "this key already belongs to %s", c.Identity)
	}
	if n.cfg.Closed {
		return protocol.Errorf(protocol.AccessDenied, "this network does not accept new identities with a key. Its operator adds people")
	}
	if n.s.Identities[b.ID] != nil {
		return protocol.Errorf(protocol.Conflict, "the id %s is taken", b.ID)
	}
	m := &member{Identity: protocol.Identity{ID: b.ID, DisplayName: b.DisplayName}, Key: c.Key}
	n.s.Identities[b.ID] = m
	reply.Identity = &m.Identity
	return nil
}

func (n *Network) registerService(c *rpc.Caller, b protocol.MessageBody, reply *protocol.Reply) error {
	if c.Identity == "" {
		return protocol.Errorf(protocol.AccessDenied, "a service needs an owner with a registered identity")
	}
	consent, err := protocol.Verify(b.Consent, protocol.ConsentKind, "")
	if err != nil || consent.Audience != n.cfg.Name || consent.Owner != c.Identity {
		return protocol.Errorf(protocol.AccessDenied, "the service has not consented to %s as its owner", c.Identity)
	}
	name := consent.Subject
	if err := protocol.CheckName("service name", name); err != nil {
		return err
	}
	if b.Name != "" && b.Name != name {
		return protocol.Errorf(protocol.InvalidRequest, "the consent is for a service named %s", name)
	}
	address := name + "." + n.cfg.Name
	old := n.s.Services[name]
	if address == n.cfg.Address || old != nil && (!old.Withdrawn || old.Owner != c.Identity) {
		return protocol.Errorf(protocol.Conflict, "the service name %s is taken", name)
	}
	l := &listing{Key: consent.Key, Seen: time.Now().UTC(), Service: protocol.Service{Name: name,
		Description: b.Description, Address: address, URL: "https://" + address, Owner: c.Identity, Channels: b.Channels}}
	if b.URL != "" {
		if !n.cfg.AllowURL {
			return protocol.Errorf(protocol.InvalidRequest, "this network assigns service URLs")
		}
		l.URL = b.URL
	}
	if err := complete(&l.Service); err != nil {
		return err
	}
	n.s.Services[name] = l
	reply.Service = n.view(l)
	return nil
}

// complete checks what the owner supplied and assigns channel addresses.
func complete(s *protocol.Service) error {
	if err := protocol.CheckText("description", s.Description, 500, true); err != nil {
		return err
	}
	if err := protocol.CheckChannels(s.Channels); err != nil {
		return err
	}
	s.Channels = slices.Clone(s.Channels)
	for i := range s.Channels {
		s.Channels[i].Address = s.Address + s.Channels[i].Path
	}
	return nil
}

func (n *Network) view(l *listing) *protocol.Service {
	s := l.Service
	s.Status = "online"
	if time.Since(l.Seen) > n.cfg.StaleAfter {
		s.Status = "stale"
	}
	return &s
}

func (n *Network) inspect(_ context.Context, c *rpc.Caller, in protocol.InspectRequest) (protocol.ItemList, error) {
	if err := rootChannel(in.Channel); err != nil {
		return protocol.ItemList{}, err
	}
	limit, err := queue.Limit(in.Limit)
	if err != nil {
		return protocol.ItemList{}, err
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	return protocol.ItemList{Items: n.s.Queue.Inspect(c.Key, limit, time.Now())}, nil
}

func (n *Network) pull(_ context.Context, c *rpc.Caller, in protocol.PullRequest) (protocol.PullResult, error) {
	if err := rootChannel(in.Channel); err != nil {
		return protocol.PullResult{}, err
	}
	life, err := queue.Life(in.LeaseSeconds)
	if err != nil {
		return protocol.PullResult{}, err
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	e, lease, expires := n.s.Queue.Pull(c.Key, life, time.Now())
	if e == nil {
		return protocol.PullResult{}, nil
	}
	item := e.Item
	return protocol.PullResult{Item: &item, Lease: lease, LeaseExpiresAt: &expires}, n.save()
}

func (n *Network) ack(_ context.Context, c *rpc.Caller, in protocol.AckRequest) (protocol.AckResult, error) {
	if err := rootChannel(in.Channel); err != nil {
		return protocol.AckResult{}, err
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	if _, err := n.s.Queue.Ack(c.Key, in.Lease, time.Now()); err != nil {
		return protocol.AckResult{}, err
	}
	return protocol.AckResult{Consumed: true}, n.save()
}

func (n *Network) token(_ context.Context, c *rpc.Caller, in protocol.TokenRequest) (protocol.TokenResult, error) {
	if err := needIdentity(c); err != nil {
		return protocol.TokenResult{}, err
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	if in.Audience != n.cfg.Address {
		name, _ := strings.CutSuffix(in.Audience, "."+n.cfg.Name)
		if l := n.s.Services[name]; l == nil || l.Withdrawn || l.Address != in.Audience {
			return protocol.TokenResult{}, protocol.Errorf(protocol.NotFound, "no service at %s", in.Audience)
		}
	}
	return n.mint(c, in.Audience, ""), nil
}

// mint issues a token for the caller. One for the root itself does not outlast
// the token that asked for it, so nobody can renew one for ever.
func (n *Network) mint(c *rpc.Caller, audience, act string) protocol.TokenResult {
	now := time.Now()
	expires := now.Add(n.cfg.TokenLife).UTC()
	claims := protocol.Claims{Issuer: n.cfg.Name, Subject: c.Identity, Audience: audience, Act: act, App: c.App, IssuedAt: now.Unix()}
	if audience == n.cfg.Address {
		claims.SignIn = c.SignIn
		if c.Until != 0 && c.Until < expires.Unix() {
			expires = time.Unix(c.Until, 0).UTC()
		}
	}
	claims.ExpiresAt = expires.Unix()
	return protocol.TokenResult{Identity: c.Identity, ExpiresAt: expires, Token: n.s.Key.Sign(protocol.TokenKind, claims)}
}

func (n *Network) search(_ context.Context, c *rpc.Caller, in protocol.SearchRequest) (protocol.ServiceList, error) {
	out := protocol.ServiceList{Services: []protocol.Service{}}
	if err := needMember(c); err != nil {
		return out, err
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	for _, l := range n.s.Services {
		text := l.Name + " " + l.Description + " " + l.Address
		for _, ch := range l.Channels {
			text += " " + strings.Join([]string{ch.Name, ch.Description, ch.Address, ch.Delivery, ch.Stream}, " ")
		}
		text = strings.ToLower(text)
		missing := func(word string) bool { return !strings.Contains(text, word) }
		if !l.Withdrawn && !slices.ContainsFunc(strings.Fields(strings.ToLower(in.Q)), missing) {
			out.Services = append(out.Services, *n.view(l))
		}
	}
	slices.SortFunc(out.Services, func(a, b protocol.Service) int { return strings.Compare(a.Name, b.Name) })
	return out, nil
}

func (n *Network) lookup(ctx context.Context, c *rpc.Caller, in protocol.NameRequest) (protocol.ServiceResult, error) {
	if err := needMember(c); err != nil {
		return protocol.ServiceResult{}, err
	}
	var ops []protocol.Operation
	if c.Service != in.Name { // a service that looks itself up may not be answering yet
		ops, _ = n.added(ctx, in.Name, true)
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	l := n.s.Services[in.Name]
	if l == nil || l.Withdrawn {
		return protocol.ServiceResult{}, protocol.Errorf(protocol.NotFound, "no service %s", in.Name)
	}
	return protocol.ServiceResult{Service: *n.view(l), Operations: ops}, nil
}

// forward makes a request at a service on behalf of the caller, with a new
// token for that service.
func (n *Network) forward(ctx context.Context, c *rpc.Caller, service string, call func(ctx context.Context, url, token string) error) error {
	if err := needIdentity(c); err != nil {
		return err
	}
	n.mu.Lock()
	l := n.s.Services[service]
	if l == nil || l.Withdrawn {
		n.mu.Unlock()
		return protocol.Errorf(protocol.NotFound, "no service %s", service)
	}
	url, token := l.URL, n.mint(c, l.Address, "network").Token
	n.mu.Unlock()
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	err := call(ctx, url, token)
	if protocol.Code(err) == protocol.Unavailable {
		n.cfg.Log.Warn("forwarding failed", "service", service, "error", err)
		return protocol.Errorf(protocol.Unavailable, "%s cannot be used now", service)
	}
	return err
}

func (n *Network) forwardAccess(ctx context.Context, c *rpc.Caller, in protocol.ForwardedAccessRequest) (out protocol.GrantResult, err error) {
	err = n.forward(ctx, c, in.Service, func(ctx context.Context, url, token string) error {
		return n.via.Call(ctx, url, token, "request_access", protocol.AccessRequest{Channel: in.Channel, Right: in.Right}, &out, nil)
	})
	return out, err
}

func (n *Network) forwardConnect(ctx context.Context, c *rpc.Caller, in protocol.ForwardedConnectRequest) (out protocol.Connection, err error) {
	err = n.forward(ctx, c, in.Service, func(ctx context.Context, url, token string) error {
		return n.via.Call(ctx, url, token, "connect", protocol.ConnectRequest{Channel: in.Channel, Parts: in.Parts}, &out, nil)
	})
	return out, err
}
