// Package media turns a file or URL into live fragmented MP4 with ffmpeg and
// sends it to any number of listeners.
package media

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"os/exec"
	"slices"
	"strings"
	"sync"
	"time"

	"crypto/rand"

	"github.com/Channel-Commons/channel-protocol/reference/protocol"
)

const (
	segment  = 2 * time.Second  // time between points where a listener can join
	backlog  = 15               // fragments a listener may fall behind
	stall    = 30 * time.Second // without output before ffmpeg is restarted
	movflags = "movflags=+frag_keyframe+empty_moov+default_base_moof"
)

// Config describes a source. It must have both picture and sound.
type Config struct {
	Input    string  `json:"input"` // file or URL
	Loop     bool    `json:"loop,omitempty"`
	Captions []Cue   `json:"captions,omitempty"`
	Length   float64 `json:"length,omitempty"` // seconds, needed to repeat captions
}

// Cue is a caption at a time in the input.
type Cue struct {
	At   float64 `json:"at"`
	Text string  `json:"text"`
}

// Source runs ffmpeg whether or not anyone listens.
type Source struct {
	name string
	cfg  Config
	log  *slog.Logger

	mu       sync.Mutex
	timeline protocol.Timeline
	hubs     map[string]*hub
	last     time.Time
}

type hub struct {
	start     []byte
	latest    []byte
	listeners map[chan []byte]bool
}

func New(name string, cfg Config, log *slog.Logger) *Source {
	return &Source{name: name, cfg: cfg, log: log, hubs: map[string]*hub{}}
}

// Select resolves the parts a client asked for.
func Select(stream, asked string) ([]string, error) {
	have := protocol.Parts(stream)
	if asked == "" {
		return have, nil
	}
	want := strings.Split(asked, ",")
	for i, part := range want {
		if !slices.Contains(have, part) || slices.Contains(want[:i], part) {
			return nil, protocol.Errorf(protocol.InvalidRequest, "a %s channel cannot send parts %q", stream, asked)
		}
	}
	return slices.DeleteFunc(have, func(p string) bool { return !slices.Contains(want, p) }), nil
}

// Type is the media type for a set of parts.
func Type(parts []string) string {
	if !slices.Contains(parts, protocol.Video) {
		return "audio/mp4"
	}
	return "video/mp4"
}

// Streamable reports whether ServeFile can play a clip of this type.
func Streamable(mediaType string) bool { return mediaType == "video/mp4" || mediaType == "audio/mp4" }

// Timeline returns the current timeline, or unavailable if the given parts
// cannot be joined now.
func (s *Source) Timeline(parts ...string) (protocol.Timeline, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	h := s.hubs[key(parts)]
	if s.timeline.ID == "" || len(parts) > 0 && (h == nil || h.latest == nil) {
		return protocol.Timeline{}, protocol.Errorf(protocol.Unavailable, "the source is not playing now")
	}
	return s.timeline, nil
}

// Run keeps the source playing until ctx ends.
func (s *Source) Run(ctx context.Context) {
	for wait := time.Second; ctx.Err() == nil; {
		began := time.Now()
		err := s.play(ctx)
		s.stop()
		if ctx.Err() != nil {
			return
		}
		if time.Since(began) > time.Minute {
			wait = time.Second
		}
		s.log.Warn("source stopped, restarting", "source", s.name, "error", err, "wait", wait.String())
		select {
		case <-ctx.Done():
		case <-time.After(wait):
		}
		wait = min(2*wait, 30*time.Second)
	}
}

func (s *Source) args() []string {
	args := []string{"-nostdin", "-hide_banner", "-loglevel", "error", "-re"}
	if s.cfg.Loop {
		args = append(args, "-stream_loop", "-1")
	}
	if strings.HasPrefix(s.cfg.Input, "http://") || strings.HasPrefix(s.cfg.Input, "https://") {
		args = append(args, "-reconnect", "1", "-reconnect_on_network_error", "1", "-reconnect_delay_max", "10", "-rw_timeout", "20000000")
	}
	return append(args, "-i", s.cfg.Input, "-map", "0:v:0", "-map", "0:a:0",
		"-c:v", "libx264", "-preset", "veryfast", "-crf", "20", "-pix_fmt", "yuv420p", "-sc_threshold", "0",
		"-force_key_frames", fmt.Sprintf("expr:gte(t,n_forced*%g)", segment.Seconds()),
		"-c:a", "aac", "-b:a", "128k", "-ac", "2", "-flags", "+global_header", "-f", "tee",
		"[f=mp4:"+movflags+"]pipe:3|[f=mp4:"+movflags+":select=v]pipe:4|[f=mp4:"+movflags+":select=a:frag_duration=2000000]pipe:5")
}

func (s *Source) play(ctx context.Context) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	cmd := exec.CommandContext(ctx, "ffmpeg", s.args()...)
	var stderr tail
	cmd.Stderr = &stderr
	names := []string{key([]string{protocol.Video, protocol.Audio}), protocol.Video, protocol.Audio}
	var readers []*os.File
	closeAll := func(files []*os.File) {
		for _, f := range files {
			f.Close()
		}
	}
	for range names {
		r, w, err := os.Pipe()
		if err != nil {
			closeAll(readers)
			closeAll(cmd.ExtraFiles)
			return err
		}
		readers = append(readers, r)
		cmd.ExtraFiles = append(cmd.ExtraFiles, w)
	}
	defer closeAll(readers)
	err := cmd.Start()
	closeAll(cmd.ExtraFiles)
	if err != nil {
		return err
	}
	s.mu.Lock()
	s.last = time.Now()
	s.mu.Unlock()
	go s.watch(ctx, cancel)
	var wg sync.WaitGroup
	for i, name := range names {
		wg.Go(func() {
			err := Split(readers[i], func(start []byte) { s.begin(name, start) }, func(f []byte) { s.fragment(name, f) })
			if err != nil {
				s.log.Warn("output ended early", "source", s.name, "part", name, "error", err)
				cancel()
			}
		})
	}
	wg.Wait()
	if err := cmd.Wait(); err != nil {
		return fmt.Errorf("%w: %s", err, strings.TrimSpace(string(stderr)))
	}
	return errors.New("the input ended")
}

func (s *Source) watch(ctx context.Context, cancel context.CancelFunc) {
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

func (s *Source) begin(name string, start []byte) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.hubs[name] = &hub{start: start, listeners: map[chan []byte]bool{}}
}

func (s *Source) fragment(name string, f []byte) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.last = time.Now()
	if s.timeline.ID == "" {
		s.timeline = protocol.Timeline{ID: "t-" + rand.Text(), Epoch: s.last.Add(-segment).UTC()}
		s.log.Info("source playing", "source", s.name, "timeline", s.timeline.ID)
	}
	h := s.hubs[name]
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

func (s *Source) stop() {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, h := range s.hubs {
		for l := range h.listeners {
			close(l)
		}
	}
	s.hubs = map[string]*hub{}
	s.timeline = protocol.Timeline{}
}

// Serve sends the selected parts until the listener leaves, ctx ends or the
// source stops. An error means that nothing was sent.
func (s *Source) Serve(ctx context.Context, w http.ResponseWriter, parts []string, timeout time.Duration) (int64, error) {
	s.mu.Lock()
	h := s.hubs[key(parts)]
	if h == nil || h.latest == nil {
		s.mu.Unlock()
		return 0, protocol.Errorf(protocol.Unavailable, "the source is not playing now")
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
	w.Header().Set("Content-Type", Type(parts))
	w.Header().Set("Cache-Control", "no-store")
	control := http.NewResponseController(w)
	var sent int64
	for next, ok := first, true; ok; {
		_ = control.SetWriteDeadline(time.Now().Add(timeout))
		n, err := w.Write(next)
		sent += int64(n)
		if err != nil || control.Flush() != nil {
			return sent, nil
		}
		select {
		case <-ctx.Done():
			return sent, nil
		case next, ok = <-l:
		}
	}
	return sent, nil
}

// Captions sends each cue at its time on the source's timeline.
func (s *Source) Captions(ctx context.Context, send func(t protocol.Timeline, at float64, text string)) {
	sleep := func(d time.Duration) bool {
		select {
		case <-ctx.Done():
			return false
		case <-time.After(max(d, 0)):
			return true
		}
	}
	for ctx.Err() == nil {
		t, err := s.Timeline()
		if err != nil || len(s.cfg.Captions) == 0 {
			sleep(100 * time.Millisecond)
			continue
		}
		same := func() bool { now, err := s.Timeline(); return err == nil && now.ID == t.ID }
		for round := 0.0; same(); round++ {
			for _, cue := range s.cfg.Captions {
				at := round*s.cfg.Length + cue.At
				if !sleep(time.Until(t.Epoch.Add(time.Duration(at*float64(time.Second))))) || !same() {
					break
				}
				send(t, at, cue.Text)
			}
			if !s.cfg.Loop || s.cfg.Length <= 0 {
				for same() && sleep(time.Second) {
				}
			}
		}
	}
}

// ServeFile sends a stored clip at playing speed.
func ServeFile(ctx context.Context, w http.ResponseWriter, path string) error {
	cmd := exec.CommandContext(ctx, "ffmpeg", "-nostdin", "-hide_banner", "-loglevel", "error", "-re", "-i", path,
		"-c", "copy", "-f", "mp4", "-movflags", strings.TrimPrefix(movflags, "movflags="), "pipe:1")
	out, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	w.Header().Set("Content-Type", "video/mp4")
	w.Header().Set("Cache-Control", "no-store")
	_, copyErr := io.Copy(flusher{w}, out)
	if copyErr != nil {
		_ = cmd.Process.Kill()
	}
	return errors.Join(copyErr, cmd.Wait())
}

type flusher struct{ http.ResponseWriter }

func (f flusher) Write(p []byte) (int, error) {
	n, err := f.ResponseWriter.Write(p)
	if err == nil {
		err = http.NewResponseController(f.ResponseWriter).Flush()
	}
	return n, err
}

// tail keeps the end of ffmpeg's messages.
type tail []byte

func (t *tail) Write(p []byte) (int, error) {
	*t = append(*t, p...)
	if over := len(*t) - 2000; over > 0 {
		*t = (*t)[over:]
	}
	return len(p), nil
}
