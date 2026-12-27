// Package testbed runs networks that exist only for a test, with invented
// people. Another program controls them over HTTP, so the same cases can check
// a network on this machine or in another place.
//
// Whoever reaches the control address can do anything to these networks. Never
// run one beside a network that is in use.
package testbed

import (
	"bufio"
	"bytes"
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/Channel-Commons/channel-protocol/reference/network"
	"github.com/Channel-Commons/channel-protocol/reference/protocol"
	"github.com/Channel-Commons/channel-protocol/reference/service"
	"github.com/Channel-Commons/channel-protocol/reference/store"
)

// Network is the name of every network here.
const Network = "example.net"

// Config says where the networks of a test bed run.
type Config struct {
	// Open gives a server its own URL, and returns how to close it.
	Open func(h http.Handler) (url string, closed func(), err error)
	// Store returns the place for the state of one program. The same name
	// always means the same place. Each copy of a program asks for its own.
	Store func(name string) store.Store
	// Dir returns a directory for the clips of one service, or for files to
	// play.
	Dir func(name string) string
	// Key signs for the networks. By default each makes its own.
	Key protocol.Signer
	// Copies of each root and service answer in turn. The default is 1.
	Copies int
	// Token must come with each control request, unless it is empty.
	Token string
	Log   *slog.Logger
}

// Options describe a network root.
type Options struct {
	StaleAfter, TokenLife, RenewAgain time.Duration
	AssignURL, Closed                 bool
	Recognise                         bool // whose device connects, as Device says
	Apps, Views                       []string
	People                            []protocol.Identity
	Copies                            int // instead of what the bed says
}

// Bed runs worlds.
type Bed struct {
	cfg    Config
	mu     sync.Mutex
	worlds map[string]*World
}

func New(cfg Config) *Bed {
	cfg.Copies = max(cfg.Copies, 1)
	return &Bed{cfg: cfg, worlds: map[string]*World{}}
}

// World is one network with its services.
type World struct {
	ID, URL string

	bed      *Bed
	ctx      context.Context
	cancel   context.CancelFunc
	root     *server
	state    string // name of the root's store
	device   atomic.Value
	mu       sync.Mutex
	services map[string]*running
	outside  map[string]*outside
	closers  []func()
}

// server answers with one of several handlers in turn.
type server struct {
	next     atomic.Int64
	handlers atomic.Pointer[[]http.Handler]
}

func (s *server) set(h ...http.Handler) { s.handlers.Store(&h) }

func (s *server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	all := *s.handlers.Load()
	if len(all) == 0 {
		panic(http.ErrAbortHandler) // nothing runs here
	}
	all[int(s.next.Add(1))%len(all)].ServeHTTP(w, r)
}

// faulty can refuse to save, as a full disk would.
type faulty struct {
	store.Store
	broken *atomic.Bool
}

func (f faulty) Save(raw []byte, was string) (string, error) {
	if f.broken.Load() {
		return "", errors.New("saving fails, because the test asked for it")
	}
	return f.Store.Save(raw, was)
}

type running struct {
	*server
	first  *service.Service
	state  string // name of its store
	broken atomic.Bool
	stops  []func()
	ended  chan time.Time
	prefix atomic.Value
}

// World starts a network root with nothing in it.
func (b *Bed) World(o Options) (*World, error) {
	w := &World{ID: strings.ToLower(rand.Text()[:10]), bed: b, root: &server{}, services: map[string]*running{}, outside: map[string]*outside{}}
	w.ctx, w.cancel = context.WithCancel(context.Background())
	w.root.set()
	w.state = w.ID + "/network"
	var err error
	if w.URL, err = w.open(w.root); err != nil {
		return nil, err
	}
	b.mu.Lock()
	b.worlds[w.ID] = w
	b.mu.Unlock()
	return w, w.Root(o)
}

func (w *World) open(h http.Handler) (string, error) {
	url, closed, err := w.bed.cfg.Open(h)
	if err == nil {
		w.mu.Lock()
		w.closers = append(w.closers, closed)
		w.mu.Unlock()
	}
	return url, err
}

// Root starts the network root again with other options.
func (w *World) Root(o Options) error {
	cfg := network.Config{Name: Network, URL: w.URL, Key: w.bed.cfg.Key, StaleAfter: o.StaleAfter,
		TokenLife: o.TokenLife, RenewAgain: o.RenewAgain, AllowURL: !o.AssignURL, HTTP: &http.Client{}, Log: w.bed.cfg.Log,
		Apps: o.Apps, People: o.People, Closed: o.Closed, Views: o.Views}
	if o.Recognise {
		cfg.Identify = func(context.Context, string) (string, error) {
			id, _ := w.device.Load().(string)
			return id, nil
		}
	}
	copies := o.Copies
	if copies == 0 {
		copies = w.bed.cfg.Copies
	}
	var all []http.Handler
	for range copies {
		cfg.Store = w.bed.cfg.Store(w.state)
		n, err := network.New(cfg)
		if err != nil {
			return err
		}
		all = append(all, n.Handler())
	}
	w.root.set(all...)
	return nil
}

// Device says whose device the next connections come from.
func (w *World) Device(identity string) { w.device.Store(identity) }

// Forget gives the root an empty state, as if someone had replaced it.
func (w *World) Forget() {
	w.root.set()
	w.state = w.ID + "/network-" + strings.ToLower(rand.Text()[:5])
}

// Service gives a service a URL. It does not run yet.
func (w *World) Service() (string, error) {
	r := &running{server: &server{}, ended: make(chan time.Time, 16)}
	r.set()
	url, err := w.open(r)
	if err != nil {
		return "", err
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	r.state = fmt.Sprintf("%s/service-%d", w.ID, len(w.services))
	w.services[url] = r
	return url, nil
}

func (w *World) service(url string) (*running, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if r := w.services[url]; r != nil {
		return r, nil
	}
	return nil, fmt.Errorf("no service at %s", url)
}

// Run starts the service at a URL, from what it has saved.
func (w *World) Run(url string, cfg service.Config) error {
	r, err := w.service(url)
	if err != nil {
		return err
	}
	cfg.Network, cfg.URL, cfg.HTTP, cfg.Log = w.URL, url, &http.Client{}, w.bed.cfg.Log
	cfg.Dir = w.bed.cfg.Dir(w.ID + "/" + cfg.Name)
	if cfg.Heartbeat == 0 {
		cfg.Heartbeat = 200 * time.Millisecond
	}
	copies := w.bed.cfg.Copies
	if len(cfg.Sources)+len(cfg.Feeds) > 0 {
		copies = 1 // a source plays in one place
	}
	var all []http.Handler
	r.first, r.stops = nil, nil
	for range copies {
		cfg.Store = faulty{w.bed.cfg.Store(r.state), &r.broken}
		s, err := service.New(cfg)
		if err != nil {
			return err
		}
		if r.first == nil {
			r.first = s
		}
		h := s.Handler()
		all = append(all, http.HandlerFunc(func(rw http.ResponseWriter, q *http.Request) {
			if prefix, _ := r.prefix.Load().(string); prefix != "" && q.Method == http.MethodGet && strings.HasPrefix(q.URL.Path, prefix) {
				defer func() {
					select {
					case r.ended <- time.Now():
					default:
					}
				}()
			}
			h.ServeHTTP(rw, q)
		}))
		ctx, cancel := context.WithCancel(w.ctx)
		done := make(chan struct{})
		go func() { s.Run(ctx); close(done) }()
		r.stops = append(r.stops, func() { cancel(); <-done })
	}
	r.set(all...)
	return nil
}

// Program returns the service at a URL, or its first copy, for a test in the
// same process.
func (w *World) Program(url string) *service.Service {
	if r, err := w.service(url); err == nil {
		return r.first
	}
	return nil
}

// Stop ends the first copies of a service. With 0 it ends all of them.
func (w *World) Stop(url string, copies int) error {
	r, err := w.service(url)
	if err != nil {
		return err
	}
	if copies == 0 || copies > len(r.stops) {
		copies = len(r.stops)
	}
	r.set((*r.handlers.Load())[copies:]...)
	var all sync.WaitGroup
	for _, stop := range r.stops[:copies] {
		all.Go(stop)
	}
	all.Wait()
	r.stops = r.stops[copies:]
	return nil
}

// Break makes a service fail to save, or lets it save again.
func (w *World) Break(url string, broken bool) error {
	r, err := w.service(url)
	if err == nil {
		r.broken.Store(broken)
	}
	return err
}

// Watch starts to notice when the service has finished with a GET request for
// a path that begins with prefix.
func (w *World) Watch(url, prefix string) error {
	r, err := w.service(url)
	if err != nil {
		return err
	}
	for len(r.ended) > 0 {
		<-r.ended
	}
	r.prefix.Store(prefix)
	return nil
}

// Ended waits for a request that Watch notices.
func (w *World) Ended(url string, most time.Duration) (bool, error) {
	r, err := w.service(url)
	if err != nil {
		return false, err
	}
	select {
	case <-r.ended:
		return true, nil
	case <-time.After(most):
		return false, nil
	}
}

// Close ends everything in the world.
func (w *World) Close() {
	w.cancel()
	w.bed.mu.Lock()
	delete(w.bed.worlds, w.ID)
	w.bed.mu.Unlock()
	w.mu.Lock()
	defer w.mu.Unlock()
	var all sync.WaitGroup
	for _, r := range w.services {
		for _, stop := range r.stops {
			all.Go(stop)
		}
	}
	all.Wait()
	for _, closed := range w.closers {
		closed()
	}
}

// Find returns a world by its identifier, or nil.
func (b *Bed) Find(id string) *World {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.worlds[id]
}

// outside is a server that the test itself plays. The bed passes requests on
// and the test answers them, so nothing has to reach the test's machine.
type outside struct {
	asked   chan *question
	mu      sync.Mutex
	waiting map[string]*question
}

type question struct {
	id     string
	raw    []byte
	answer chan []byte
}

func (o *outside) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	var raw bytes.Buffer
	if err := r.Write(&raw); err != nil {
		panic(http.ErrAbortHandler)
	}
	q := &question{id: rand.Text(), raw: raw.Bytes(), answer: make(chan []byte, 1)}
	o.mu.Lock()
	o.waiting[q.id] = q
	o.mu.Unlock()
	defer func() {
		o.mu.Lock()
		delete(o.waiting, q.id)
		o.mu.Unlock()
	}()
	select {
	case o.asked <- q:
	case <-r.Context().Done():
		return
	}
	select {
	case answer := <-q.answer:
		res, err := http.ReadResponse(bufio.NewReader(bytes.NewReader(answer)), r)
		if err != nil {
			panic(http.ErrAbortHandler)
		}
		defer res.Body.Close()
		for k, v := range res.Header {
			w.Header()[k] = v
		}
		w.WriteHeader(res.StatusCode)
		_, _ = io.Copy(w, res.Body)
	case <-r.Context().Done():
	}
}

// Outside opens a server that the test plays. With the URL of a service that
// has stopped, the test answers in its place.
func (w *World) Outside(url string) (string, error) {
	o := &outside{asked: make(chan *question), waiting: map[string]*question{}}
	if url == "" {
		var err error
		if url, err = w.open(o); err != nil {
			return "", err
		}
	} else {
		r, err := w.service(url)
		if err != nil {
			return "", err
		}
		r.set(o)
	}
	w.mu.Lock()
	w.outside[url] = o
	w.mu.Unlock()
	return url, nil
}

// Command is what a control request carries. Each one uses some of it.
type Command struct {
	World, URL, Text, ID string
	Options              Options
	Service              service.Config
	Raw                  []byte
	Yes                  bool
	Copies               int
	Wait                 time.Duration
}

// Answer is what the bed answers.
type Answer struct {
	World, URL, ID, Text, Error string
	Raw                         []byte
	Yes                         bool
}

// Handler serves the control address. Each request is POST /NAME with JSON.
func (b *Bed) Handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/health" {
			_, _ = io.WriteString(w, "ok\n")
			return
		}
		sent := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
		if b.cfg.Token != "" && subtle.ConstantTimeCompare([]byte(sent), []byte(b.cfg.Token)) != 1 {
			http.Error(w, "the control token is missing", http.StatusUnauthorized)
			return
		}
		var in Command
		var out Answer
		err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 128<<20)).Decode(&in)
		if err == nil {
			out, err = b.do(r.Context(), strings.TrimPrefix(r.URL.Path, "/"), in)
		}
		if err != nil {
			out.Error = err.Error()
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(out)
	})
}

func (b *Bed) do(ctx context.Context, name string, in Command) (out Answer, err error) {
	if name == "file" {
		out.Text, err = b.file(in.Text, in.Raw)
		return out, err
	}
	if name == "world" {
		w, err := b.World(in.Options)
		if err != nil {
			return out, err
		}
		return Answer{World: w.ID, URL: w.URL}, nil
	}
	w := b.Find(in.World)
	if w == nil {
		return out, errors.New("no such world")
	}
	switch name {
	case "root":
		err = w.Root(in.Options)
	case "device":
		w.Device(in.Text)
	case "forget":
		w.Forget()
	case "service":
		out.URL, err = w.Service()
	case "run":
		err = w.Run(in.URL, in.Service)
	case "stop":
		err = w.Stop(in.URL, in.Copies)
	case "break":
		err = w.Break(in.URL, in.Yes)
	case "watch":
		err = w.Watch(in.URL, in.Text)
	case "ended":
		out.Yes, err = w.Ended(in.URL, min(in.Wait, 30*time.Second))
	case "outside":
		out.URL, err = w.Outside(in.URL)
	case "asked", "answer":
		err = w.play(ctx, name, in, &out)
	case "close":
		w.Close()
	default:
		err = fmt.Errorf("unknown command %q", name)
	}
	return out, err
}

// file keeps a file that a service is to play, and returns its path here.
func (b *Bed) file(name string, raw []byte) (string, error) {
	if !filepath.IsLocal(name) {
		return "", errors.New("the name of a file must stay inside the bed's folder")
	}
	path := filepath.Join(b.cfg.Dir("files"), name)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return "", err
	}
	return path, os.WriteFile(path, raw, 0o600)
}

// play passes a request to the test, or its answer back.
func (w *World) play(ctx context.Context, name string, in Command, out *Answer) error {
	w.mu.Lock()
	o := w.outside[in.URL]
	w.mu.Unlock()
	if o == nil {
		return errors.New("no such server")
	}
	if name == "answer" {
		o.mu.Lock()
		defer o.mu.Unlock()
		if q := o.waiting[in.ID]; q != nil {
			delete(o.waiting, in.ID)
			q.answer <- in.Raw
		}
		return nil
	}
	select {
	case q := <-o.asked:
		out.ID, out.Raw = q.id, q.raw
	case <-time.After(20 * time.Second): // nobody asked yet
	case <-ctx.Done():
	case <-w.ctx.Done():
	}
	return nil
}
