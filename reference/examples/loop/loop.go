package main

import (
	"context"
	"encoding/json"
	"log/slog"
	"sync"
	"time"

	"github.com/Channel-Commons/channel-protocol/reference/media"
)

// Loop plays one video at a web address, again and again. An operation can
// change the address while people watch.
type Loop struct {
	*media.Stage
	log *slog.Logger

	mu      sync.Mutex
	address string
	title   string
	dec     *media.Decoder  // nil while the next start is on its way
	ctx     context.Context // from Open, ended when the channel goes offline
	turn    int             // counts starts, so an older one cannot replace a newer
}

// Playing is what the status channel announces and what the service remembers.
type Playing struct {
	Address string `json:"address" jsonschema:"the video's address, http or https"`
	Title   string `json:"title,omitempty"`
}

func NewLoop(name, address string, idle time.Duration, log *slog.Logger) *Loop {
	l := &Loop{address: address, log: log}
	l.Stage = media.NewStage(name, l, idle, log)
	return l
}

// Wakes lets any viewer with access start the channel.
func (l *Loop) Wakes() bool { return true }

// Open prepares the first picture. The stage calls it when the channel starts.
func (l *Loop) Open(ctx context.Context) error {
	l.mu.Lock()
	l.ctx = ctx
	l.turn++
	turn, address := l.turn, l.address
	l.mu.Unlock()
	return l.start(ctx, turn, address)
}

// start examines and decodes a video from its beginning, then puts it on.
func (l *Loop) start(ctx context.Context, turn int, address string) error {
	video, err := media.Examine(ctx, address)
	if err != nil {
		return err
	}
	dec, err := media.Decode(ctx, video, 0)
	if err != nil {
		return err
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if turn != l.turn {
		dec.Close() // a newer start has won
		return nil
	}
	if l.dec != nil {
		l.dec.Close()
	}
	l.dec, l.title = dec, video.Title
	l.Announce()
	return nil
}

// again starts in the background. The old picture stays until then.
func (l *Loop) again() {
	l.mu.Lock()
	l.turn++
	turn, address, ctx := l.turn, l.address, l.ctx
	l.mu.Unlock()
	if ctx == nil {
		return // offline: Open will start it
	}
	go func() {
		if err := l.start(ctx, turn, address); err != nil && ctx.Err() == nil {
			l.log.Warn("the video did not start", "address", address, "error", err)
		}
	}()
}

// Next must not wait: without a frame ready, the last picture stays.
func (l *Loop) Next(int64, int) media.Frame {
	l.mu.Lock()
	dec := l.dec
	l.mu.Unlock()
	if dec == nil {
		return media.Frame{}
	}
	select {
	case f, ok := <-dec.Frames:
		if ok {
			return f
		}
		l.mu.Lock()
		if l.dec == dec {
			l.dec = nil
		}
		l.mu.Unlock()
		l.again() // the end: from the beginning
	default:
	}
	return media.Frame{}
}

// Close is called when the channel has gone offline.
func (l *Loop) Close() {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.dec != nil {
		l.dec.Close()
	}
	l.dec, l.ctx = nil, nil
	l.turn++
}

// Play changes the address. It checks the video first, so a bad address is
// refused and the old one keeps playing.
func (l *Loop) Play(ctx context.Context, address string) (Playing, error) {
	video, err := media.Examine(ctx, address)
	if err != nil {
		return Playing{}, err
	}
	l.mu.Lock()
	l.address, l.title = address, video.Title
	l.mu.Unlock()
	l.again()
	l.Announce()
	return l.Now(), nil
}

func (l *Loop) Now() Playing {
	l.mu.Lock()
	defer l.mu.Unlock()
	return Playing{l.address, l.title}
}

// Report and Restore make the loop a media.Reporter: the service sends the
// status on the channel that names this source, and keeps the memory.
func (l *Loop) Report() media.Report { now := l.Now(); return media.Report{Status: now, Memory: now} }

func (l *Loop) Restore(memory json.RawMessage) error {
	var p Playing
	if err := json.Unmarshal(memory, &p); err != nil {
		return err
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if p.Address != "" {
		l.address, l.title = p.Address, p.Title
	}
	return nil
}
