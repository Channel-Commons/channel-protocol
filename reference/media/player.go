package media

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"

	"github.com/Channel-Commons/channel-protocol/reference/protocol"
	"github.com/Channel-Commons/channel-protocol/reference/rpc"
)

// Every video is converted to this, so that a change of video never changes
// the format of the stream.
const (
	width, height = 1280, 720
	rate          = 30
	samples       = 48000
	pictureSize   = width * height * 3 / 2
	soundSize     = samples / rate * 2 * 2 // stereo, 16 bits
)

const (
	Playing = "playing"
	Paused  = "paused"
	Stopped = "stopped"
)

// Position is what a player remembers across restarts.
type Position struct {
	Mode  string  `json:"mode"`
	Video *Video  `json:"video,omitempty"`
	At    float64 `json:"at"`
}

// Status is what a player tells its users. While it plays, the position moves
// on from the media time it was read at.
type Status struct {
	State     string   `json:"state"` // live or offline
	Mode      string   `json:"mode"`  // playing, paused or stopped
	Video     *Video   `json:"video,omitempty"`
	Position  float64  `json:"position"`
	Timeline  string   `json:"timeline,omitempty"`
	MediaTime *float64 `json:"media_time,omitempty"`
}

// Player shows one video at a time from a folder. One encoder runs for as long
// as the channel is live. Pausing repeats a picture, and choosing a video
// changes only what is decoded, so viewers stay connected.
type Player struct {
	*output
	idle time.Duration
	lib  *library

	command sync.Mutex // held while a command prepares a video

	mu       sync.Mutex
	now      Position
	want     bool // the channel should be live
	dec      *decoder
	fresh    bool // show one picture although paused
	pumped   int64
	viewers  int
	used     time.Time // when someone last watched or gave a command
	wake     chan struct{}
	changes  chan struct{}
	failedAt time.Time
}

func newPlayer(name string, cfg Config, log *slog.Logger) (*Player, error) {
	lib, err := openLibrary(cfg.Folder)
	if err != nil {
		return nil, err
	}
	if cfg.IdleSeconds == 0 {
		cfg.IdleSeconds = 300
	}
	return &Player{output: newOutput(name, time.Second, log), idle: time.Duration(cfg.IdleSeconds) * time.Second, lib: lib,
		now: Position{Mode: Stopped}, wake: make(chan struct{}, 1), changes: make(chan struct{}, 1)}, nil
}

// Restore continues from an earlier run. Call it before Run.
func (p *Player) Restore(at Position) {
	if at.Mode != "" {
		p.now = at
	}
}

// Changes receives a value after the status changes.
func (p *Player) Changes() <-chan struct{} { return p.changes }

func notify(c chan struct{}) {
	select {
	case c <- struct{}{}:
	default:
	}
}

// Now returns the status and what to remember.
func (p *Player) Now() (Status, Position) {
	p.mu.Lock()
	defer p.mu.Unlock()
	s := Status{State: protocol.Offline, Mode: p.now.Mode, Video: p.now.Video, Position: math.Round(p.now.At*1000) / 1000}
	if t, err := p.Timeline(outputs[0]); err == nil {
		at := math.Round(float64(p.pumped)/rate*1000) / 1000
		s.State, s.Timeline, s.MediaTime = protocol.Live, t.ID, &at
	}
	return s, p.now
}

// Videos lists the folder.
func (p *Player) Videos(ctx context.Context) ([]Video, error) { return p.lib.list(ctx) }

// Play starts a video, or continues the current one if want is empty. A nil
// position means the beginning of a new video, or where the current one is.
func (p *Player) Play(ctx context.Context, want string, at *float64) error {
	p.command.Lock()
	defer p.command.Unlock()
	p.mu.Lock()
	video, from := p.now.Video, p.now.At
	p.mu.Unlock()
	if want != "" {
		found, err := p.lib.find(ctx, want)
		if err != nil {
			return err
		}
		video, from = found, 0
	}
	if video == nil {
		return protocol.Errorf(protocol.InvalidRequest, "choose a video. list_videos shows what there is")
	}
	if at != nil {
		from = *at
	} else if from > video.Seconds-1 { // it had ended
		from = 0
	}
	return p.show(ctx, video, from, Playing)
}

// Seek moves within the current video and leaves it playing, paused or
// stopped as it was.
func (p *Player) Seek(ctx context.Context, at float64) error {
	p.command.Lock()
	defer p.command.Unlock()
	p.mu.Lock()
	video, mode := p.now.Video, p.now.Mode
	p.mu.Unlock()
	if video == nil {
		return protocol.Errorf(protocol.InvalidRequest, "no video has been chosen")
	}
	return p.show(ctx, video, at, mode)
}

// show changes the picture only once the new one is ready, so a video that
// cannot be read leaves the old one alone.
func (p *Player) show(ctx context.Context, video *Video, at float64, mode string) error {
	if math.IsNaN(at) || at < 0 || at > video.Seconds {
		return protocol.Errorf(protocol.InvalidRequest, "%s is %.0f seconds long", video.Title, video.Seconds)
	}
	var dec *decoder
	if mode != Stopped {
		var err error
		if dec, err = p.decode(ctx, video, at); err != nil {
			return err
		}
	}
	p.mu.Lock()
	p.replace(dec)
	p.now = Position{Mode: mode, Video: video, At: at}
	p.used = time.Now()
	p.want = mode != Stopped
	p.mu.Unlock()
	notify(p.wake)
	notify(p.changes)
	return nil
}

func (p *Player) decode(ctx context.Context, video *Video, at float64) (*decoder, error) {
	f, err := p.lib.open(video.Video)
	if err != nil {
		p.log.Warn("video not opened", "source", p.name, "video", video.Video, "error", err)
		return nil, protocol.Errorf(protocol.InvalidRequest, "%s is no longer there", video.Video)
	}
	defer f.Close()
	dec, err := decode(f, video.Sound, min(at, max(0, video.Seconds-0.2)))
	if err == nil {
		err = dec.ready(ctx)
	}
	if err != nil {
		p.log.Warn("video not decoded", "source", p.name, "video", video.Video, "error", err)
		return nil, protocol.Errorf(protocol.Unavailable, "%s cannot be played", video.Video)
	}
	return dec, nil
}

// replace swaps the decoder. The lock must be held.
func (p *Player) replace(dec *decoder) {
	if p.dec != nil {
		p.dec.close()
	}
	p.dec, p.fresh = dec, dec != nil
}

// Pause holds the current picture.
func (p *Player) Pause() error {
	p.command.Lock()
	defer p.command.Unlock()
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.now.Mode == Playing {
		p.now.Mode = Paused
	}
	p.used = time.Now()
	notify(p.changes)
	return nil
}

// Stop takes the channel offline and keeps the position. Viewers do not wake
// it. Only Play does.
func (p *Player) Stop() error {
	p.command.Lock()
	defer p.command.Unlock()
	p.mu.Lock()
	defer p.mu.Unlock()
	p.now.Mode, p.want = Stopped, false
	notify(p.changes)
	return nil
}

// rouse makes an idle channel live again for a viewer.
func (p *Player) rouse() (coming, failed bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.used = time.Now()
	if p.now.Mode == Stopped || p.now.Video == nil {
		return false, false
	}
	p.want = true
	notify(p.wake)
	return true, time.Since(p.failedAt) < 5*time.Second
}

// Connect wakes an idle channel and gives it a moment to start.
func (p *Player) Connect(ctx context.Context, parts []string) (*protocol.Timeline, error) {
	if coming, failed := p.rouse(); coming {
		ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
		defer cancel()
		if failed || p.await(ctx, parts) != nil {
			return nil, protocol.Errorf(protocol.Unavailable, "the video did not start")
		}
	}
	if t, err := p.Timeline(parts...); err == nil {
		return &t, nil
	}
	return nil, nil
}

// Serve answers at once and sends when the channel is live.
func (p *Player) Serve(ctx context.Context, w *rpc.Stream, parts []string) error {
	p.mu.Lock()
	p.viewers++
	p.mu.Unlock()
	defer func() {
		p.mu.Lock()
		p.viewers--
		p.used = time.Now()
		p.mu.Unlock()
	}()
	p.rouse()
	setType(w, parts)
	w.Start()
	for p.await(ctx, parts) == nil {
		if p.send(ctx, w, parts) == nil {
			break
		}
	}
	return nil
}

// Run encodes whenever the channel should be live, until ctx ends.
func (p *Player) Run(ctx context.Context) {
	for {
		p.mu.Lock()
		want := p.want
		p.mu.Unlock()
		if !want {
			select {
			case <-ctx.Done():
				return
			case <-p.wake:
				continue
			}
		}
		err := p.encode(ctx)
		p.stop()
		p.mu.Lock()
		p.replace(nil)
		if ctx.Err() == nil && err != nil {
			p.failedAt = time.Now()
		}
		p.mu.Unlock()
		notify(p.changes)
		if ctx.Err() != nil {
			return
		}
		if err != nil {
			p.log.Error("player stopped, restarting", "source", p.name, "error", err)
			select {
			case <-ctx.Done():
				return
			case <-time.After(2 * time.Second):
			}
		} else {
			p.log.Info("channel offline", "source", p.name)
		}
	}
}

// encode keeps one ffmpeg fed until the channel should go offline.
func (p *Player) encode(ctx context.Context) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	size := fmt.Sprintf("%dx%d", width, height)
	// The inputs describe themselves completely. Examining one would stop
	// ffmpeg from reading the other.
	cmd := exec.CommandContext(ctx, "ffmpeg", "-nostdin", "-hide_banner", "-loglevel", "error",
		"-probesize", "32", "-analyzeduration", "0", "-thread_queue_size", "4", "-f", "rawvideo", "-pix_fmt", "yuv420p", "-s", size, "-r", fmt.Sprint(rate), "-i", "pipe:3",
		"-probesize", "32", "-analyzeduration", "0", "-thread_queue_size", "64", "-f", "s16le", "-ar", fmt.Sprint(samples), "-ac", "2", "-i", "pipe:4",
		"-map", "0:v", "-map", "1:a", "-c:v", "libx264", "-preset", "veryfast", "-tune", "zerolatency", "-crf", "21",
		"-maxrate", "5M", "-bufsize", "5M", "-pix_fmt", "yuv420p", "-g", fmt.Sprint(rate), "-keyint_min", fmt.Sprint(rate), "-sc_threshold", "0",
		"-color_range", "tv", "-colorspace", "bt709", "-color_primaries", "bt709", "-color_trc", "bt709",
		"-c:a", "aac", "-b:a", "160k", "-flags", "+global_header", "-f", "tee", tee(5, p.segment))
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
	go func() { p.read(ctx, cancel, out); close(finished) }()
	go func() {
		if p.await(ctx, protocol.Parts(protocol.AudioVideo)) == nil {
			notify(p.changes) // live
		}
	}()
	pumpErr := p.pump(ctx, feed)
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
func (p *Player) pump(ctx context.Context, feed []*os.File) error {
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
	silence, picture := make([]byte, soundSize), black()
	p.mu.Lock()
	p.pumped = 0
	reopen := p.dec == nil
	at := p.now
	p.mu.Unlock()
	if reopen { // woken by a viewer
		dec, err := p.decode(ctx, at.Video, at.At)
		p.mu.Lock()
		if p.dec == nil && err == nil {
			p.replace(dec)
		} else if err == nil {
			dec.close() // a command chose something else meanwhile
		}
		p.mu.Unlock()
		if err != nil { // the file is gone, so wait for someone to choose another
			p.mu.Lock()
			defer p.mu.Unlock()
			if p.now == at {
				p.now.Mode, p.want = Stopped, false
			}
			return err
		}
	}
	began, frames := time.Now(), 0
	for {
		if late := time.Since(began) - time.Duration(frames)*time.Second/rate; late < 0 {
			select {
			case <-ctx.Done():
				return errors.New("the encoder stopped")
			case <-time.After(-late):
			}
		} else if late > time.Second { // the machine slept or is too busy
			p.log.Warn("player is behind", "source", p.name, "seconds", late.Seconds())
			began, frames = time.Now(), 0
		}
		sound := silence
		p.mu.Lock()
		if p.viewers > 0 {
			p.used = time.Now()
		}
		if p.want && time.Since(p.used) > p.idle {
			p.want = false
		}
		if !p.want {
			p.mu.Unlock()
			return nil
		}
		if p.dec != nil && (p.now.Mode == Playing || p.fresh) {
			select {
			case f, ok := <-p.dec.frames:
				switch {
				case !ok: // the end. Hold the last picture
					p.now.Mode, p.now.At = Paused, p.now.Video.Seconds
					p.replace(nil)
					notify(p.changes)
				case p.now.Mode == Playing:
					picture, sound = f.picture, f.sound
					p.now.At = min(p.now.At+1.0/rate, p.now.Video.Seconds)
				default:
					picture = f.picture
				}
				p.fresh = false
			default: // not ready, so hold the last picture
			}
		}
		p.pumped++
		p.mu.Unlock()
		frames++
		for _, send := range []struct {
			to chan []byte
			b  []byte
		}{{pictures, picture}, {sounds, sound}} {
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

func black() []byte {
	b := make([]byte, pictureSize)
	for i := range b {
		b[i] = 16
		if i >= width*height {
			b[i] = 128
		}
	}
	return b
}

type frame struct{ picture, sound []byte }

// decoder turns a file into pictures and sound of the fixed format.
type decoder struct {
	frames chan frame // closed at the end of the file
	first  chan struct{}
	done   chan struct{}
	cancel context.CancelFunc
	err    error // valid once done is closed
}

func decode(f *os.File, sound bool, at float64) (*decoder, error) {
	ctx, cancel := context.WithCancel(context.Background())
	args := append([]string{"-nostdin", "-hide_banner", "-loglevel", "error", "-threads", "2", "-ss", fmt.Sprintf("%.3f", at)}, openFile...)
	args = append(args, "-map", "0:V:0", "-vf", fmt.Sprintf("scale=%[1]d:%[2]d:force_original_aspect_ratio=decrease:out_color_matrix=bt709:out_range=tv,"+
		"pad=%[1]d:%[2]d:(ow-iw)/2:(oh-ih)/2,setsar=1,fps=%[3]d:start_time=0,format=yuv420p", width, height, rate), "-f", "rawvideo", "pipe:4")
	n := 1
	if sound {
		n = 2
		args = append(args, "-map", "0:a:0", "-af", fmt.Sprintf("aresample=%d:async=1:first_pts=0", samples), "-ac", "2", "-f", "s16le", "pipe:5")
	}
	readers, writers, err := pipes(n)
	if err != nil {
		cancel()
		return nil, err
	}
	cmd := exec.CommandContext(ctx, "ffmpeg", args...)
	var stderr tail
	cmd.Stderr = &stderr
	cmd.ExtraFiles = append([]*os.File{f}, writers...)
	err = cmd.Start()
	closeAll(writers)
	if err != nil {
		cancel()
		closeAll(readers)
		return nil, err
	}
	d := &decoder{frames: make(chan frame, 2), first: make(chan struct{}), done: make(chan struct{}), cancel: cancel}
	// Files can keep sound and picture about a second apart, and ffmpeg stops
	// reading while either output is full.
	sounds, pictures := make(chan []byte, 10*rate), make(chan []byte, rate)
	var reading sync.WaitGroup
	reading.Go(func() {
		defer close(sounds)
		for n == 2 {
			b := make([]byte, soundSize)
			if got, err := io.ReadFull(readers[1], b); got == 0 && err != nil {
				return
			}
			select {
			case sounds <- b:
			case <-ctx.Done():
				return
			}
		}
	})
	reading.Go(func() {
		defer close(pictures)
		for {
			b := make([]byte, pictureSize)
			if _, err := io.ReadFull(readers[0], b); err != nil {
				return
			}
			select {
			case pictures <- b:
			case <-ctx.Done():
				return
			}
		}
	})
	reading.Go(func() {
		defer close(d.frames)
		silence := make([]byte, soundSize)
		started := false
		for b := range pictures {
			heard, ok := <-sounds
			if !ok {
				heard = silence
			}
			select {
			case d.frames <- frame{b, heard}:
			case <-ctx.Done():
				return
			}
			if !started {
				close(d.first)
				started = true
			}
		}
	})
	go func() {
		reading.Wait()
		closeAll(readers)
		err := cmd.Wait()
		cancel()
		if err == nil {
			err = errors.New("no picture")
		}
		d.err = fmt.Errorf("%w: %s", err, strings.TrimSpace(string(stderr)))
		close(d.done)
	}()
	return d, nil
}

// ready waits for the first picture.
func (d *decoder) ready(ctx context.Context) error {
	select {
	case <-d.first:
		return nil
	case <-d.done:
		select {
		case <-d.first:
			return nil
		default:
			return d.err
		}
	case <-ctx.Done():
		d.close()
		return ctx.Err()
	case <-time.After(10 * time.Second):
		d.close()
		return errors.New("no picture after 10 seconds")
	}
}

func (d *decoder) close() { d.cancel() }
