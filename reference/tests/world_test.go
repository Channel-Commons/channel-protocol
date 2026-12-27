// Package tests runs the cases in spec/conformance over REST and over MCP.
package tests

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Channel-Commons/channel-protocol/reference/client"
	"github.com/Channel-Commons/channel-protocol/reference/media"
	"github.com/Channel-Commons/channel-protocol/reference/protocol"
	"github.com/Channel-Commons/channel-protocol/reference/service"
	"github.com/Channel-Commons/channel-protocol/reference/testbed"
)

const testNetwork = testbed.Network

// bed is where the networks run. CHANNEL_TESTBED is the control address of one
// somewhere else, and CHANNEL_TESTBED_TOKEN its token. Without it, one runs in
// this process, with as many copies of each program as CHANNEL_COPIES says.
var bed = sync.OnceValue(func() *control {
	if url := os.Getenv("CHANNEL_TESTBED"); url != "" {
		return &control{url: url, token: os.Getenv("CHANNEL_TESTBED_TOKEN")}
	}
	dir, err := os.MkdirTemp("", "channel-bed-")
	if err != nil {
		panic(err)
	}
	copies, _ := strconv.Atoi(os.Getenv("CHANNEL_COPIES"))
	cfg := testbed.Config{Open: testbed.Loopback, Copies: copies, Log: quiet(), Store: testbed.Files(dir),
		Dir: func(name string) string { return filepath.Join(dir, name) }}
	if copies > 1 {
		cfg.Store = testbed.Memories()
	}
	here := testbed.New(cfg)
	url, _, err := testbed.Loopback(here.Handler())
	if err != nil {
		panic(err)
	}
	return &control{url: url, here: here, dir: dir}
})

type control struct {
	url, token string
	here       *testbed.Bed // nil if the bed runs somewhere else
	dir        string
}

func (c *control) do(ctx context.Context, name string, in testbed.Command) (out testbed.Answer, err error) {
	raw, err := json.Marshal(in)
	if err != nil {
		return out, err
	}
	r, err := http.NewRequestWithContext(ctx, "POST", c.url+"/"+name, bytes.NewReader(raw))
	if err != nil {
		return out, err
	}
	r.Header.Set("Authorization", "Bearer "+c.token)
	res, err := http.DefaultClient.Do(r)
	if err != nil {
		return out, err
	}
	defer res.Body.Close()
	if err := json.NewDecoder(res.Body).Decode(&out); err != nil {
		return out, errors.New(res.Status)
	}
	if out.Error != "" {
		err = errors.New(out.Error)
	}
	return out, err
}

// world is one empty network with its participants.
type world struct {
	t       *testing.T
	ctx     context.Context
	mcp     bool
	id      string
	stale   time.Duration
	life    time.Duration
	assign  bool    // the network assigns URLs
	through bool    // use a service's own operations through the network
	device  *device // whose device connects, if the network recognises any
	apps    []string
	views   []string // services whose views the network offers
	people  []protocol.Identity
	closed  bool
	copies  int // of the root, if not what the bed says
	rootURL string
	ana     *client.Client // owns the service
	ben     *client.Client
	cal     *client.Client
}

type device struct{ w *world }

func (d *device) Store(identity string) { d.w.do("device", testbed.Command{Text: identity}) }

func quiet() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }

// do gives the bed a command about this world.
func (w *world) do(name string, in testbed.Command) testbed.Answer {
	w.t.Helper()
	in.World = w.id
	out, err := bed().do(w.ctx, name, in)
	if err != nil {
		w.t.Fatalf("test bed, %s: %v", name, err)
	}
	return out
}

// each runs a case over both interfaces, each time from an empty network.
func each(t *testing.T, name string, run func(w *world)) {
	for _, via := range []string{"REST", "MCP"} {
		t.Run(name+"/"+via, func(t *testing.T) {
			t.Parallel()
			ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
			t.Cleanup(cancel)
			w := &world{t: t, ctx: ctx, mcp: via == "MCP"}
			made := w.do("world", testbed.Command{Options: w.options()})
			w.id, w.rootURL = made.World, made.URL
			t.Cleanup(func() {
				ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
				defer cancel()
				if _, err := bed().do(ctx, "close", testbed.Command{World: w.id}); err != nil {
					t.Logf("test bed, close: %v", err)
				}
			})
			w.ana, w.ben, w.cal = w.person("ana"), w.person("ben"), w.person("cal")
			run(w)
		})
	}
}

func (w *world) options() testbed.Options {
	return testbed.Options{StaleAfter: w.stale, TokenLife: w.life, RenewAgain: 500 * time.Millisecond, AssignURL: w.assign,
		Closed: w.closed, Recognise: w.device != nil, Apps: w.apps, Views: w.views, People: w.people, Copies: w.copies}
}

func (w *world) startRoot() { w.t.Helper(); w.do("root", testbed.Command{Options: w.options()}) }

// play answers requests to a server that the test itself plays, and returns
// its URL. Given the URL of a stopped service, it answers in its place.
func (w *world) play(url string, h http.Handler) string {
	url = w.do("outside", testbed.Command{URL: url}).URL
	go func() {
		for w.ctx.Err() == nil {
			q, err := bed().do(w.ctx, "asked", testbed.Command{World: w.id, URL: url})
			if err != nil {
				return // the world has ended
			}
			if q.ID == "" {
				continue
			}
			go func() {
				r, err := http.ReadRequest(bufio.NewReader(bytes.NewReader(q.Raw)))
				if err != nil {
					return
				}
				got := httptest.NewRecorder()
				h.ServeHTTP(got, r)
				var raw bytes.Buffer
				res := got.Result()
				res.ContentLength = int64(got.Body.Len())
				if res.Write(&raw) == nil {
					_, _ = bed().do(w.ctx, "answer", testbed.Command{World: w.id, URL: url, ID: q.ID, Raw: raw.Bytes()})
				}
			}()
		}
	}()
	return url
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
	*service.Service // nil if the bed runs somewhere else
	url              string
	stop             func()
}

// start runs a service without registering it.
func (w *world) start(cfg service.Config) *running {
	w.t.Helper()
	r := &running{url: w.do("service", testbed.Command{}).URL}
	r.stop = func() { w.do("stop", testbed.Command{URL: r.url}) }
	w.run(r, cfg)
	return r
}

// lend gives a bed somewhere else the files that sources play.
func (w *world) lend(sources map[string]media.Config) map[string]media.Config {
	lent := map[string]media.Config{}
	for name, src := range sources {
		for _, at := range []*string{&src.Input, &src.Folder} {
			if *at == "" || strings.Contains(*at, "://") {
				continue
			}
			sent, _ := files.LoadOrStore(*at, sync.OnceValues(func() (string, error) { return send(*at) }))
			path, err := sent.(func() (string, error))()
			if err != nil {
				w.t.Fatalf("test bed, file: %v", err)
			}
			*at = path
		}
		lent[name] = src
	}
	return lent
}

var files sync.Map // path here to a function that returns the path there

// send copies a file, or everything in a folder, and returns its path there.
func send(at string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	base := filepath.Dir(at)
	there := ""
	err := filepath.WalkDir(at, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		name, _ := filepath.Rel(base, path)
		out, err := bed().do(ctx, "file", testbed.Command{Text: filepath.ToSlash(name), Raw: raw})
		inside, _ := filepath.Rel(at, path)
		there = strings.TrimSuffix(strings.TrimSuffix(out.Text, filepath.ToSlash(inside)), "/")
		if inside == "." {
			there = out.Text
		}
		return err
	})
	return there, err
}

func (w *world) run(r *running, cfg service.Config) {
	w.t.Helper()
	here := bed().here
	if here == nil {
		cfg.Sources = w.lend(cfg.Sources)
	}
	if cfg.Feeds == nil && cfg.Operations == nil && cfg.Views == nil {
		w.do("run", testbed.Command{URL: r.url, Service: cfg})
	} else if here == nil {
		w.t.Skip("this service has parts written in Go, which only a bed in this process can run")
	} else if err := here.Find(w.id).Run(r.url, cfg); err != nil {
		w.t.Fatal(err)
	}
	if here != nil {
		r.Service = here.Find(w.id).Program(r.url)
	}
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
