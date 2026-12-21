// Package media turns a file or URL into live fragmented MP4 with ffmpeg and
// sends it to any number of listeners.
package media

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os/exec"
	"slices"
	"strings"
	"time"

	"github.com/Channel-Commons/channel-protocol/reference/protocol"
	"github.com/Channel-Commons/channel-protocol/reference/rpc"
)

const (
	segment  = 2 * time.Second                                                     // time between points where a listener can join
	backlog  = 15                                                                  // fragments a listener may fall behind
	stall    = 30 * time.Second                                                    // without output before ffmpeg is restarted
	movflags = "movflags=+frag_keyframe+empty_moov+default_base_moof+skip_trailer" // without skip_trailer, ffmpeg remembers every fragment
)

// Config describes what feeds a channel: one input that is always playing, or
// a folder of videos that people choose from. An input must have both picture
// and sound.
type Config struct {
	Folder      string `json:"folder,omitempty"`
	IdleSeconds int    `json:"idle_seconds,omitempty"` // without viewers before a folder's channel goes offline, default 300

	Input    string  `json:"input,omitempty"` // file or URL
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

	*output
}

func newSource(name string, cfg Config, log *slog.Logger) *Source {
	return &Source{name: name, cfg: cfg, log: log, output: newOutput(name, segment, log)}
}

// Connect reports whether the parts can be joined now. A source is always
// meant to play, so it is never offline.
func (s *Source) Connect(_ context.Context, parts []string) (*protocol.Timeline, error) {
	t, err := s.Timeline(parts...)
	return &t, err
}

// Serve sends the selected parts until the listener leaves, ctx ends or the
// source stops. An error means that nothing was sent.
func (s *Source) Serve(ctx context.Context, w *rpc.Stream, parts []string) error {
	return s.send(ctx, w, parts)
}

// Feed sends pictures and sound to a channel.
type Feed interface {
	Run(ctx context.Context)
	// Connect prepares the parts for a listener that has access. It returns no
	// timeline if the channel is offline.
	Connect(ctx context.Context, parts []string) (*protocol.Timeline, error)
	// Serve sends the parts. It waits while the channel is offline.
	Serve(ctx context.Context, w *rpc.Stream, parts []string) error
}

// Report is what a feed tells its users, and what it remembers if the service
// restarts. Both are sent and kept as JSON.
type Report struct {
	Status    any
	Memory    any
	Timeline  string   // where the status was read, if the channel is live
	MediaTime *float64 // the same
}

// Reporter is a feed whose status changes. A service announces each change on
// the text channels that name the feed, and keeps its memory.
type Reporter interface {
	Feed
	Changes() <-chan struct{}
	Report() Report
	// Restore receives the memory of an earlier run before the first Run.
	Restore(memory json.RawMessage) error
}

// New opens the kind of feed that cfg describes.
func New(name string, cfg Config, log *slog.Logger) (Feed, error) {
	switch {
	case (cfg.Folder == "") == (cfg.Input == ""):
		return nil, fmt.Errorf("source %s needs either an input or a folder", name)
	case cfg.Folder != "":
		return newPlayer(name, cfg, log)
	}
	return newSource(name, cfg, log), nil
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
		"-c:a", "aac", "-b:a", "128k", "-ac", "2", "-flags", "+global_header", "-f", "tee", tee(3, segment))
}

func (s *Source) play(ctx context.Context) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	cmd := exec.CommandContext(ctx, "ffmpeg", s.args()...)
	var stderr tail
	cmd.Stderr = &stderr
	readers, writers, err := pipes(len(outputs))
	if err != nil {
		return err
	}
	defer closeAll(readers)
	cmd.ExtraFiles = writers
	err = cmd.Start()
	closeAll(writers)
	if err != nil {
		return err
	}
	s.read(ctx, cancel, readers)
	if err := cmd.Wait(); err != nil {
		return fmt.Errorf("%w: %s", err, strings.TrimSpace(string(stderr)))
	}
	return errors.New("the input ended")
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
func ServeFile(ctx context.Context, w *rpc.Stream, path string) error {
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
	_, copyErr := io.Copy(w, out)
	if copyErr != nil {
		_ = cmd.Process.Kill()
	}
	return errors.Join(copyErr, cmd.Wait())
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
