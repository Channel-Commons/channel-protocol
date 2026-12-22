package media

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"sync"
	"time"

	"github.com/Channel-Commons/channel-protocol/reference/protocol"
	"github.com/Channel-Commons/channel-protocol/reference/rpc"
)

// Everything on a stage is converted to this, so that a change of video never
// changes the format of the stream.
const (
	Width, Height = 1280, 720
	Rate          = 30 // pictures in a second
	samples       = 48000
	pictureSize   = Width * Height * 3 / 2
	soundSize     = samples / Rate * 2 * 2 // stereo, 16 bits
)

// Frame is a picture and the sound that goes with it: planar YUV 4:2:0 in
// limited range, and a thirtieth of a second of 48 kHz stereo in 16 bits.
type Frame struct{ Picture, Sound []byte }

// Program decides what a stage shows. The stage calls Open, Next and Close
// from one goroutine, and Wakes from any.
type Program interface {
	// Wakes reports whether a viewer may start the channel.
	Wakes() bool
	// Open prepares the first picture when the channel starts.
	Open(ctx context.Context) error
	// Next returns what to show for picture number tick since the start. It
	// must not wait. Without a picture the last one stays, and without sound
	// there is silence.
	Next(tick int64, viewers int) Frame
	// Close is called when the channel has gone offline.
	Close()
}

// Stage sends a program to a channel. One encoder runs for as long as the
// channel is live, so viewers stay connected whatever the program does. It
// stops when nobody has watched for a while, and a viewer starts it again.
type Stage struct {
	*output
	program Program
	idle    time.Duration

	mu       sync.Mutex
	want     bool // the channel should be live
	viewers  int
	coming   int       // viewers waiting for the channel to start
	used     time.Time // when someone last watched or used it
	wake     chan struct{}
	changes  chan struct{}
	failedAt time.Time
}

// NewStage goes offline after idle without viewers, or never if idle is 0.
func NewStage(name string, program Program, idle time.Duration, log *slog.Logger) *Stage {
	return &Stage{output: newOutput(name, time.Second, log), program: program, idle: idle,
		wake: make(chan struct{}, 1), changes: make(chan struct{}, 1)}
}

// Start makes the channel live, or keeps it live for another idle time.
func (s *Stage) Start() {
	s.mu.Lock()
	s.used, s.want = time.Now(), true
	s.mu.Unlock()
	notify(s.wake)
}

// End takes the channel offline, even while someone watches.
func (s *Stage) End() {
	s.mu.Lock()
	s.want = false
	s.mu.Unlock()
}

// Changes receives a value after Announce, and when the channel goes live or
// offline.
func (s *Stage) Changes() <-chan struct{} { return s.changes }

// Announce says that the program's status has changed.
func (s *Stage) Announce() { notify(s.changes) }

func notify(c chan struct{}) {
	select {
	case c <- struct{}{}:
	default:
	}
}

// Live returns the timeline, or nil while the channel is offline.
func (s *Stage) Live() *protocol.Timeline {
	if t, err := s.Timeline(outputs[0]); err == nil {
		return &t
	}
	return nil
}

// Seconds is the time in the stream of a picture.
func Seconds(tick int64) float64 { return float64((tick*1000+Rate/2)/Rate) / 1000 }

// rouse makes an idle channel live again for a viewer.
func (s *Stage) rouse() (coming, failed bool) {
	if !s.program.Wakes() {
		return false, false
	}
	s.Start()
	s.mu.Lock()
	defer s.mu.Unlock()
	return true, time.Since(s.failedAt) < 5*time.Second
}

// Connect wakes an idle channel and gives it a moment to start.
func (s *Stage) Connect(ctx context.Context, parts []string) (*protocol.Timeline, error) {
	s.count(&s.coming, 1)
	defer s.count(&s.coming, -1)
	if coming, failed := s.rouse(); coming {
		ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
		defer cancel()
		if failed || s.await(ctx, parts) != nil {
			return nil, protocol.Errorf(protocol.Unavailable, "the video did not start")
		}
	}
	if t, err := s.Timeline(parts...); err == nil {
		return &t, nil
	}
	return nil, nil
}

// Serve answers at once and sends when the channel is live.
func (s *Stage) Serve(ctx context.Context, w *rpc.Stream, parts []string) error {
	s.count(&s.viewers, 1)
	defer s.count(&s.viewers, -1)
	s.rouse()
	setType(w, parts)
	w.Start()
	for s.await(ctx, parts) == nil {
		if s.send(ctx, w, parts) == nil {
			break
		}
	}
	return nil
}

// After returns what follows a part that Recent numbered. Asking counts as
// watching, so it wakes an idle channel as a viewer does.
func (s *Stage) After(ctx context.Context, timeline string, last int) (Recent, error) {
	s.count(&s.viewers, 1)
	defer s.count(&s.viewers, -1)
	if s.Live() == nil {
		if _, err := s.Connect(ctx, protocol.Parts(protocol.AudioVideo)); err != nil {
			return Recent{}, err
		}
	}
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	return s.after(ctx, timeline, last)
}

func (s *Stage) count(who *int, by int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	*who += by
	s.used = time.Now()
}

// Run encodes whenever the channel should be live, until ctx ends.
func (s *Stage) Run(ctx context.Context) {
	for {
		s.mu.Lock()
		want := s.want
		s.mu.Unlock()
		if !want {
			select {
			case <-ctx.Done():
				return
			case <-s.wake:
				continue
			}
		}
		err := s.encode(ctx)
		s.stop()
		s.program.Close()
		s.mu.Lock()
		if ctx.Err() == nil && err != nil {
			s.failedAt = time.Now()
			s.want = s.want && s.program.Wakes()
		}
		s.mu.Unlock()
		s.Announce()
		if ctx.Err() != nil {
			return
		}
		if err != nil {
			s.log.Error("channel stopped, restarting", "source", s.name, "error", err)
			select {
			case <-ctx.Done():
				return
			case <-time.After(2 * time.Second):
			}
		} else {
			s.log.Info("channel offline", "source", s.name)
		}
	}
}

// encode keeps one ffmpeg fed until the channel should go offline.
func (s *Stage) encode(ctx context.Context) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	size := fmt.Sprintf("%dx%d", Width, Height)
	// The inputs describe themselves completely. Examining one would stop
	// ffmpeg from reading the other.
	cmd := exec.CommandContext(ctx, "ffmpeg", "-nostdin", "-hide_banner", "-loglevel", "error",
		"-probesize", "32", "-analyzeduration", "0", "-thread_queue_size", "4", "-f", "rawvideo", "-pix_fmt", "yuv420p", "-s", size, "-r", fmt.Sprint(Rate), "-i", "pipe:3",
		"-probesize", "32", "-analyzeduration", "0", "-thread_queue_size", "64", "-f", "s16le", "-ar", fmt.Sprint(samples), "-ac", "2", "-i", "pipe:4",
		"-map", "0:v", "-map", "1:a", "-c:v", "libx264", "-preset", "veryfast", "-tune", "zerolatency", "-crf", "21",
		"-maxrate", "5M", "-bufsize", "5M", "-pix_fmt", "yuv420p", "-g", fmt.Sprint(Rate), "-keyint_min", fmt.Sprint(Rate), "-sc_threshold", "0",
		"-color_range", "tv", "-colorspace", "bt709", "-color_primaries", "bt709", "-color_trc", "bt709",
		"-c:a", "aac", "-b:a", "160k", "-flags", "+global_header", "-f", "tee", tee(5, s.segment))
	var stderr tail
	cmd.Stderr = &stderr
	in, feed, err := pipes(2)
	if err != nil {
		return err
	}
	defer closeAll(feed)
	out, sink, err := pipes(len(outputs))
	if err != nil {
		closeAll(in)
		return err
	}
	defer closeAll(out)
	cmd.ExtraFiles = append(in, sink...)
	err = cmd.Start()
	closeAll(cmd.ExtraFiles)
	if err != nil {
		return err
	}
	finished := make(chan struct{})
	go func() { s.read(ctx, cancel, out); close(finished) }()
	go func() {
		if s.await(ctx, protocol.Parts(protocol.AudioVideo)) == nil {
			s.Announce() // live
		}
	}()
	pumpErr := s.pump(ctx, feed)
	cancel()
	<-finished
	_ = cmd.Wait() // killed above
	if pumpErr != nil && len(stderr) > 0 {
		return fmt.Errorf("%w: %s", pumpErr, bytes.TrimSpace(stderr))
	}
	return pumpErr
}

// pump sends one picture with its sound to the encoder every thirtieth of a
// second.
func (s *Stage) pump(ctx context.Context, feed []*os.File) error {
	pictures, sounds := make(chan []byte, 2), make(chan []byte, 2)
	failed := make(chan error, 2)
	var writers sync.WaitGroup
	defer writers.Wait()
	defer closeAll(feed) // releases a writer that is waiting for the encoder
	defer close(pictures)
	defer close(sounds)
	for i, from := range []chan []byte{pictures, sounds} {
		writers.Go(func() {
			for b := range from {
				if _, err := feed[i].Write(b); err != nil {
					failed <- err
					return
				}
			}
		})
	}
	silence, picture := make([]byte, soundSize), Black()
	if err := s.program.Open(ctx); err != nil {
		return err
	}
	began, frames := time.Now(), 0
	for tick := int64(1); ; tick++ {
		if late := time.Since(began) - time.Duration(frames)*time.Second/Rate; late < 0 {
			select {
			case <-ctx.Done():
				return errors.New("the encoder stopped")
			case <-time.After(-late):
			}
		} else if late > time.Second { // the machine slept or is too busy
			s.log.Warn("channel is behind", "source", s.name, "seconds", late.Seconds())
			began, frames = time.Now(), 0
		}
		s.mu.Lock()
		if s.viewers+s.coming > 0 {
			s.used = time.Now()
		}
		if s.idle > 0 && time.Since(s.used) > s.idle {
			s.want = false
		}
		want, viewers := s.want, s.viewers
		s.mu.Unlock()
		if !want {
			return nil
		}
		next := s.program.Next(tick, viewers)
		if next.Picture != nil {
			picture = next.Picture
		}
		if next.Sound == nil {
			next.Sound = silence
		}
		frames++
		for _, send := range []struct {
			to chan []byte
			b  []byte
		}{{pictures, picture}, {sounds, next.Sound}} {
			select {
			case send.to <- send.b:
			case err := <-failed:
				return err
			case <-ctx.Done():
				return errors.New("the encoder stopped")
			}
		}
	}
}

// Black is a black picture.
func Black() []byte {
	b := make([]byte, pictureSize)
	for i := range b {
		b[i] = 16
		if i >= Width*Height {
			b[i] = 128
		}
	}
	return b
}
