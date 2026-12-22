// Package tests runs the cases in spec/conformance over REST and over MCP.
package tests

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Channel-Commons/channel-protocol/reference/client"
	"github.com/Channel-Commons/channel-protocol/reference/listen"
	"github.com/Channel-Commons/channel-protocol/reference/network"
	"github.com/Channel-Commons/channel-protocol/reference/protocol"
	"github.com/Channel-Commons/channel-protocol/reference/service"
)

const testNetwork = "example.net"

// world is one empty network with its participants.
type world struct {
	t       *testing.T
	ctx     context.Context
	mcp     bool
	dir     string
	stale   time.Duration
	life    time.Duration
	assign  bool          // the network assigns URLs
	through bool          // use a service's own operations through the network
	device  *atomic.Value // whose device connects, if the network recognises any
	apps    []string
	views   []string // services whose views the network offers
	people  []protocol.Identity
	closed  bool
	root    *swap
	rootURL string
	ana     *client.Client // owns the service
	ben     *client.Client
	cal     *client.Client
}

// swap lets a test restart a server at the same URL.
type swap struct{ h atomic.Value }

type boxed struct{ http.Handler }

func (s *swap) set(h http.Handler) { s.h.Store(boxed{h}) }
func (s *swap) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.h.Load().(boxed).ServeHTTP(w, r)
}

var stopped = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { panic(http.ErrAbortHandler) })

func serveHTTP(h http.Handler) *httptest.Server {
	server := httptest.NewUnstartedServer(h)
	server.Listener = listen.FullClose(server.Listener)
	server.Start()
	return server
}

func quiet() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }

// each runs a case over both interfaces, each time from an empty network.
func each(t *testing.T, name string, run func(w *world)) {
	for _, via := range []string{"REST", "MCP"} {
		t.Run(name+"/"+via, func(t *testing.T) {
			t.Parallel()
			ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
			t.Cleanup(cancel)
			w := &world{t: t, ctx: ctx, mcp: via == "MCP", dir: t.TempDir(), root: &swap{}}
			server := serveHTTP(w.root)
			t.Cleanup(func() { server.CloseClientConnections(); server.Close() })
			w.rootURL = server.URL
			w.startRoot()
			w.ana, w.ben, w.cal = w.person("ana"), w.person("ben"), w.person("cal")
			run(w)
		})
	}
}

func (w *world) startRoot() {
	n, err := network.New(network.Config{Name: testNetwork, URL: w.rootURL, Dir: w.dir, StaleAfter: w.stale, TokenLife: w.life,
		AllowURL: !w.assign, HTTP: &http.Client{}, Log: quiet(), Apps: w.apps, RenewAgain: 500 * time.Millisecond, Identify: w.identify(), People: w.people, Closed: w.closed, Views: w.views})
	if err != nil {
		w.t.Fatal(err)
	}
	w.root.set(n.Handler())
}

func (w *world) identify() func(context.Context, string) (string, error) {
	if w.device == nil {
		return nil
	}
	return func(context.Context, string) (string, error) { return w.device.Load().(string), nil }
}

func (w *world) stranger() *client.Client {
	return client.New(w.rootURL, protocol.NewKey(), &http.Client{}, w.mcp)
}

func (w *world) person(id string) *client.Client {
	w.t.Helper()
	c := w.stranger()
	if _, err := w.register(c, client.NewID(), id); err != nil {
		w.t.Fatalf("register %s: %v", id, err)
	}
	return c
}

func (w *world) register(c *client.Client, messageID, id string) (*protocol.Reply, error) {
	return c.Send(w.ctx, messageID, protocol.Message{Type: "identity.register", Body: protocol.MessageBody{ID: id}})
}

// text returns the two channels of the first exchange.
func text() service.Config {
	return service.Config{Name: "helpdesk", Description: "Answers questions", Owner: "ana", Channels: []service.ChannelConfig{
		{Channel: protocol.Channel{Name: "Questions", Description: "Send a question", Path: "/questions", Delivery: "queue", Stream: "text", QueueMode: "remove"},
			Access: service.Policy{Write: service.Open}},
		{Channel: protocol.Channel{Name: "Answers", Description: "Follow the answers", Path: "/answers", Delivery: "broadcast", Stream: "text"},
			Access: service.Policy{Read: service.Open, Write: service.Ask}},
		{Channel: protocol.Channel{Name: "Archive", Description: "Every answer", Path: "/archive", Delivery: "queue", Stream: "text", QueueMode: "retain"},
			Access: service.Policy{Read: service.Open}},
	}}
}

type running struct {
	*service.Service
	url    string
	dir    string
	server *swap
	stop   context.CancelFunc
}

// start runs a service process without registering it.
func (w *world) start(cfg service.Config) *running {
	w.t.Helper()
	r := &running{server: &swap{}}
	r.server.set(stopped)
	server := serveHTTP(r.server)
	w.t.Cleanup(func() { server.CloseClientConnections(); server.Close() })
	r.url, r.dir = server.URL, w.t.TempDir()
	w.run(r, cfg)
	w.t.Cleanup(func() { r.stop() })
	return r
}

func (w *world) run(r *running, cfg service.Config) {
	w.t.Helper()
	cfg.Network, cfg.URL, cfg.Dir, cfg.HTTP, cfg.Log = w.rootURL, r.url, r.dir, &http.Client{}, quiet()
	if cfg.Heartbeat == 0 {
		cfg.Heartbeat = 200 * time.Millisecond
	}
	s, err := service.New(cfg)
	if err != nil {
		w.t.Fatal(err)
	}
	r.Service = s
	r.server.set(s.Handler())
	ctx, cancel := context.WithCancel(w.ctx)
	done := make(chan struct{})
	go func() { s.Run(ctx); close(done) }()
	r.stop = func() { cancel(); <-done; r.server.set(stopped) }
}

// restart runs the service again from its saved state.
func (w *world) restart(r *running, cfg service.Config) {
	w.t.Helper()
	r.stop()
	w.run(r, cfg)
	w.until("the service is open again", func() bool {
		d, err := w.stranger().Describe(w.ctx, r.url)
		return err == nil && d.Registered
	})
}

// offer reads the registration message that a service proposes.
func (w *world) offer(r *running) protocol.Message {
	w.t.Helper()
	var d *protocol.Description
	w.until("the service has consented", func() bool {
		var err error
		d, err = w.stranger().Describe(w.ctx, r.url)
		return err == nil && d.Consent != ""
	})
	return protocol.Message{Type: "service.register", Body: protocol.MessageBody{Description: d.Service.Description,
		Channels: d.Service.Channels, Consent: d.Consent, URL: r.url}}
}

// serve starts a service, registers it to ana and waits until it is open.
func (w *world) serve(cfg service.Config) (*running, *protocol.Service) {
	w.t.Helper()
	r := w.start(cfg)
	reply, err := w.ana.Send(w.ctx, client.NewID(), w.offer(r))
	if err != nil {
		w.t.Fatalf("register service: %v", err)
	}
	w.until("the service is open", func() bool {
		d, err := w.stranger().Describe(w.ctx, r.url)
		return err == nil && d.Registered
	})
	return r, reply.Service
}

func (w *world) until(what string, ok func() bool) {
	w.t.Helper()
	for end := time.Now().Add(10 * time.Second); time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
		if ok() {
			return
		}
	}
	w.t.Fatalf("timed out waiting until %s", what)
}

// code fails the test unless err has the expected code. "" means success.
func (w *world) code(what string, err error, want string) {
	w.t.Helper()
	if got := protocol.Code(err); got != want {
		w.t.Fatalf("%s: got %q (%v), want %q", what, got, err, want)
	}
}

func same[T any](w *world, what string, got, want T) {
	w.t.Helper()
	g, _ := json.Marshal(got)
	x, _ := json.Marshal(want)
	if string(g) != string(x) {
		w.t.Fatalf("%s: got %s, want %s", what, g, x)
	}
}

func (w *world) access(c *client.Client, s *protocol.Service, channel, right string) string {
	w.t.Helper()
	var out protocol.GrantResult
	w.code("request access", c.Do(w.ctx, s, "request_access", protocol.AccessRequest{Channel: channel, Right: right}, &out), "")
	return out.Grant.Status
}

func (w *world) decide(s *protocol.Service, in protocol.AccessDecision) {
	w.t.Helper()
	w.code(in.Decision, w.ana.Do(w.ctx, s, "decide_access", in, nil), "")
}

func (w *world) write(c *client.Client, s *protocol.Service, channel, id, content string) error {
	return c.Do(w.ctx, s, "write_item", protocol.WriteRequest{Channel: channel, ID: id, Content: content}, nil)
}

func (w *world) publish(s *protocol.Service, id string) protocol.Item {
	w.t.Helper()
	var out protocol.ItemResult
	w.code("publish", w.ana.Do(w.ctx, s, "publish", protocol.PublishRequest{Channel: "/answers", ID: id, Content: "answer " + id}, &out), "")
	return out.Item
}

func (w *world) pull(c *client.Client, s *protocol.Service, channel string, seconds int) (protocol.PullResult, error) {
	var out protocol.PullResult
	err := c.Do(w.ctx, s, "pull_item", protocol.PullRequest{Channel: channel, LeaseSeconds: seconds}, &out)
	return out, err
}

func (w *world) ack(c *client.Client, s *protocol.Service, channel, lease string) error {
	return c.Do(w.ctx, s, "ack_item", protocol.AckRequest{Channel: channel, Lease: lease}, nil)
}

func content(p protocol.PullResult) string {
	if p.Item == nil {
		return "(none)"
	}
	return p.Item.Content
}
