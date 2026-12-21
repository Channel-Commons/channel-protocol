package media

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"math"
	"sync"
	"time"

	"github.com/Channel-Commons/channel-protocol/reference/protocol"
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

// Player shows one video at a time from a folder. Pausing repeats a picture,
// and choosing a video changes only what is decoded.
type Player struct {
	*Stage
	lib *Library

	command sync.Mutex // held while a command prepares a video

	mu    sync.Mutex // never taken while the stage's is held
	now   Position
	dec   *Decoder
	fresh bool // show one picture although paused
	tick  int64
}

func newPlayer(name string, cfg Config, log *slog.Logger) (*Player, error) {
	lib, err := OpenLibrary(cfg.Folder, log)
	if err != nil {
		return nil, err
	}
	if cfg.IdleSeconds == 0 {
		cfg.IdleSeconds = 300
	}
	p := &Player{lib: lib, now: Position{Mode: Stopped}}
	p.Stage = NewStage(name, p, time.Duration(cfg.IdleSeconds)*time.Second, log)
	return p, nil
}

// Restore continues from an earlier run. Call it before Run.
func (p *Player) Restore(memory json.RawMessage) error {
	var at Position
	if err := json.Unmarshal(memory, &at); err != nil {
		return err
	}
	if at.Mode != "" {
		p.now = at
	}
	return nil
}

// Report returns the status and what to remember.
func (p *Player) Report() Report {
	s, at := p.report()
	return Report{Status: s, Memory: at, Timeline: s.Timeline, MediaTime: s.MediaTime}
}

// Now returns the status.
func (p *Player) Now() Status {
	s, _ := p.report()
	return s
}

func (p *Player) report() (Status, Position) {
	p.mu.Lock()
	defer p.mu.Unlock()
	s := Status{State: protocol.Offline, Mode: p.now.Mode, Video: p.now.Video, Position: math.Round(p.now.At*1000) / 1000}
	if t := p.Live(); t != nil {
		at := Seconds(p.tick)
		s.State, s.Timeline, s.MediaTime = protocol.Live, t.ID, &at
	}
	return s, p.now
}

// Videos lists the folder.
func (p *Player) Videos(ctx context.Context) ([]Video, error) { return p.lib.List(ctx) }

// Play starts a video, or continues the current one if want is empty. A nil
// position means the beginning of a new video, or where the current one is.
func (p *Player) Play(ctx context.Context, want string, at *float64) error {
	p.command.Lock()
	defer p.command.Unlock()
	p.mu.Lock()
	video, from := p.now.Video, p.now.At
	p.mu.Unlock()
	if want != "" {
		found, err := p.lib.Find(ctx, want)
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
	var dec *Decoder
	if mode != Stopped {
		var err error
		if dec, err = p.lib.Decode(ctx, video, at); err != nil {
			return err
		}
	}
	p.mu.Lock()
	p.replace(dec)
	p.now = Position{Mode: mode, Video: video, At: at}
	p.mu.Unlock()
	if mode != Stopped {
		p.Start()
	}
	p.Announce()
	return nil
}

// replace swaps the decoder. The lock must be held.
func (p *Player) replace(dec *Decoder) {
	if p.dec != nil {
		p.dec.Close()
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
	p.Announce()
	return nil
}

// Stop takes the channel offline and keeps the position. Viewers do not wake
// it. Only Play does.
func (p *Player) Stop() error {
	p.command.Lock()
	defer p.command.Unlock()
	p.mu.Lock()
	defer p.mu.Unlock()
	p.now.Mode = Stopped
	p.End()
	p.Announce()
	return nil
}

// Wakes is false once someone has stopped the channel.
func (p *Player) Wakes() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.now.Mode != Stopped && p.now.Video != nil
}

// Open continues the current video, unless a command has just prepared one.
func (p *Player) Open(ctx context.Context) error {
	p.mu.Lock()
	p.tick = 0
	ready, at := p.dec != nil, p.now
	p.mu.Unlock()
	if ready {
		return nil
	}
	if at.Video == nil {
		return errors.New("no video has been chosen")
	}
	dec, err := p.lib.Decode(ctx, at.Video, at.At)
	p.mu.Lock()
	defer p.mu.Unlock()
	switch {
	case err != nil && p.now == at: // the file is gone, so wait for someone to choose another
		p.now.Mode = Stopped
	case err == nil && p.dec == nil:
		p.replace(dec)
	case err == nil:
		dec.Close() // a command chose something else meanwhile
	}
	return err
}

// Next is the next picture of the video, or nothing while it is paused.
func (p *Player) Next(tick int64, _ int) (out Frame) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.tick = tick
	if p.dec == nil || p.now.Mode != Playing && !p.fresh {
		return
	}
	select {
	case f, ok := <-p.dec.Frames:
		switch {
		case !ok: // the end. Hold the last picture
			p.now.Mode, p.now.At = Paused, p.now.Video.Seconds
			p.replace(nil)
			p.Announce()
		case p.now.Mode == Playing:
			out = f
			p.now.At = min(p.now.At+1.0/Rate, p.now.Video.Seconds)
		default:
			out.Picture = f.Picture
		}
		p.fresh = false
	default: // not ready, so hold the last picture
	}
	return
}

// Close stops decoding.
func (p *Player) Close() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.replace(nil)
}
