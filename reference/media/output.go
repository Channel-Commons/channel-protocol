package media

import (
	"context"
	"crypto/rand"
	"fmt"
	"log/slog"
	"os"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/Channel-Commons/channel-protocol/reference/protocol"
	"github.com/Channel-Commons/channel-protocol/reference/rpc"
)

// output hands the fragments that one ffmpeg makes to any number of listeners.
type output struct {
	name    string
	segment time.Duration // length of a fragment
	log     *slog.Logger

	mu       sync.Mutex
	timeline protocol.Timeline
	hubs     map[string]*hub
	last     time.Time
	changed  chan struct{} // closed when the output starts or stops
}

type hub struct {
	start     []byte
	latest    []byte
	listeners map[chan []byte]bool
}

// outputs names what each of ffmpeg's outputs carries.
var outputs = []string{key([]string{protocol.Video, protocol.Audio}), protocol.Video, protocol.Audio}

func newOutput(name string, segment time.Duration, log *slog.Logger) *output {
	return &output{name: name, segment: segment, log: log, hubs: map[string]*hub{}, changed: make(chan struct{})}
}

// tee tells ffmpeg to write the outputs to three pipes, starting at first.
func tee(first int, segment time.Duration) string {
	return fmt.Sprintf("[f=mp4:%[1]s]pipe:%[2]d|[f=mp4:%[1]s:select=v]pipe:%[3]d|[f=mp4:%[1]s:select=a:frag_duration=%[5]d]pipe:%[4]d",
		movflags, first, first+1, first+2, segment.Microseconds())
}

func closeAll(files []*os.File) {
	for _, f := range files {
		f.Close()
	}
}

func pipes(n int) (readers, writers []*os.File, err error) {
	for range n {
		r, w, err := os.Pipe()
		if err != nil {
			closeAll(readers)
			closeAll(writers)
			return nil, nil, err
		}
		readers, writers = append(readers, r), append(writers, w)
	}
	return readers, writers, nil
}

// read takes fragments from ffmpeg until every output has ended. It cancels
// ffmpeg if one is damaged or all are quiet for too long.
func (s *output) read(ctx context.Context, cancel context.CancelFunc, readers []*os.File) {
	s.mu.Lock()
	s.last = time.Now()
	s.mu.Unlock()
	go s.watch(ctx, cancel)
	var wg sync.WaitGroup
	for i, name := range outputs {
		wg.Go(func() {
			err := Split(readers[i], func(start []byte) { s.begin(name, start) }, func(f []byte) { s.fragment(name, f) })
			if err != nil && ctx.Err() == nil {
				s.log.Warn("output ended early", "source", s.name, "part", name, "error", err)
				cancel()
			}
		})
	}
	wg.Wait()
}

// Timeline returns the current timeline, or unavailable if the given parts
// cannot be joined now.
func (s *output) Timeline(parts ...string) (protocol.Timeline, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	h := s.hubs[key(parts)]
	if s.timeline.ID == "" || len(parts) > 0 && (h == nil || h.latest == nil) {
		return protocol.Timeline{}, protocol.Errorf(protocol.Unavailable, "the source is not playing now")
	}
	return s.timeline, nil
}

func (s *output) watch(ctx context.Context, cancel context.CancelFunc) {
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			s.mu.Lock()
			quiet := time.Since(s.last)
			s.mu.Unlock()
			if quiet > stall {
				s.log.Warn("source gave no output", "source", s.name)
				cancel()
				return
			}
		}
	}
}

func key(parts []string) string { return strings.Join(parts, "+") }

func (s *output) begin(name string, start []byte) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.hubs[name] = &hub{start: start, listeners: map[chan []byte]bool{}}
}

func (s *output) fragment(name string, f []byte) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.last = time.Now()
	if s.timeline.ID == "" {
		s.timeline = protocol.Timeline{ID: "t-" + rand.Text(), Epoch: s.last.Add(-s.segment).UTC()}
		s.log.Info("source playing", "source", s.name, "timeline", s.timeline.ID)
	}
	h := s.hubs[name]
	if h.latest == nil {
		s.signal()
	}
	h.latest = f
	for l := range h.listeners {
		select {
		case l <- f:
		default: // too far behind
			delete(h.listeners, l)
			close(l)
		}
	}
}

func (s *output) stop() {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, h := range s.hubs {
		for l := range h.listeners {
			close(l)
		}
	}
	s.hubs = map[string]*hub{}
	s.timeline = protocol.Timeline{}
	s.signal()
}

// signal wakes everyone in await. The lock must be held.
func (s *output) signal() {
	close(s.changed)
	s.changed = make(chan struct{})
}

// await waits until the parts can be joined.
func (s *output) await(ctx context.Context, parts []string) error {
	for {
		s.mu.Lock()
		h, changed := s.hubs[key(parts)], s.changed
		ready := h != nil && h.latest != nil
		s.mu.Unlock()
		if ready {
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-changed:
		}
	}
}

// send gives the parts to a listener until it leaves, ctx ends or the output
// stops. An error means that nothing was sent.
func (s *output) send(ctx context.Context, w *rpc.Stream, parts []string) error {
	s.mu.Lock()
	h := s.hubs[key(parts)]
	if h == nil || h.latest == nil {
		s.mu.Unlock()
		return protocol.Errorf(protocol.Unavailable, "the source is not playing now")
	}
	l := make(chan []byte, backlog)
	h.listeners[l] = true
	first := append(slices.Clone(h.start), h.latest...)
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		delete(h.listeners, l)
		s.mu.Unlock()
	}()
	setType(w, parts)
	for next, ok := first, true; ok; {
		if _, err := w.Write(next); err != nil {
			return nil
		}
		select {
		case <-ctx.Done():
			return nil
		case next, ok = <-l:
		}
	}
	return nil
}

func setType(w *rpc.Stream, parts []string) {
	w.Header().Set("Content-Type", Type(parts))
	w.Header().Set("Cache-Control", "no-store")
}
