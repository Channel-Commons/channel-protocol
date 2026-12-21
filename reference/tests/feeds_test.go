package tests

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Channel-Commons/channel-protocol/reference/media"
	"github.com/Channel-Commons/channel-protocol/reference/protocol"
	"github.com/Channel-Commons/channel-protocol/reference/service"
)

// lamp is a program that another package could write: a grey picture whose
// brightness an operation sets.
type lamp struct {
	*media.Stage
	light atomic.Int64
	opens atomic.Int64
}

func newLamp() *lamp {
	l := &lamp{}
	l.light.Store(60)
	l.Stage = media.NewStage("lamp", l, time.Second, quiet())
	return l
}

func (l *lamp) Wakes() bool                { return true }
func (l *lamp) Open(context.Context) error { l.opens.Add(1); return nil }
func (l *lamp) Close()                     {}

func (l *lamp) Next(int64, int) media.Frame {
	picture := media.Black()
	copy(picture, bytes.Repeat([]byte{byte(l.light.Load())}, media.Width*media.Height))
	return media.Frame{Picture: picture}
}

type glow struct {
	Light int64 `json:"light"`
}

func (l *lamp) Report() media.Report { return media.Report{Status: l.now(), Memory: l.now()} }
func (l *lamp) now() glow            { return glow{l.light.Load()} }
func (l *lamp) Restore(raw json.RawMessage) error {
	var g glow
	err := json.Unmarshal(raw, &g)
	l.light.Store(g.Light)
	return err
}

func shop(l *lamp) service.Config {
	return service.Config{Name: "shop", Description: "A lamp", Owner: "ana", Feeds: map[string]media.Feed{"lamp": l},
		Operations: []service.Operation{
			service.Own("show_light", "/window", protocol.Read, true, "Show the brightness",
				func(context.Context, protocol.Empty) (glow, error) { return l.now(), nil }),
			service.Own("set_light", "/window", protocol.Write, false, "Set the brightness", func(_ context.Context, in glow) (glow, error) {
				if in.Light < 16 || in.Light > 235 {
					return glow{}, protocol.Errorf(protocol.InvalidRequest, "light must be 16 to 235")
				}
				l.light.Store(in.Light)
				l.Announce()
				return l.now(), nil
			}),
		},
		Channels: []service.ChannelConfig{
			{Source: "lamp", Channel: protocol.Channel{Name: "Window", Description: "The lamp", Path: "/window", Delivery: "broadcast", Stream: "video"}},
			{Source: "lamp", Access: service.Policy{Read: service.Open}, Channel: protocol.Channel{Name: "Status", Description: "Changes", Path: "/status", Delivery: "broadcast", Stream: "text"}}}}
}

func TestFeedsFromAnotherPackage(t *testing.T) {
	t.Parallel()
	each(t, "feed", func(w *world) {
		l := newLamp()
		r, s := w.serve(shop(l))
		call := func(c interface {
			Do(context.Context, *protocol.Service, string, any, any) error
		}, op string, in any) (glow, error) {
			var out glow
			return out, c.Do(w.ctx, s, op, in, &out)
		}
		_, err := call(w.ben, "show_light", protocol.Empty{})
		w.code("read without access", err, protocol.AccessDenied)
		w.grant(s, "ben", "/window", protocol.Read)
		_, err = call(w.ben, "show_light", protocol.Empty{})
		w.code("read with access", err, "")
		_, err = call(w.ben, "set_light", glow{200})
		w.code("write with read access", err, protocol.AccessDenied)

		if l.opens.Load() != 0 || l.Live() != nil {
			t.Error("it is live without a viewer")
		}
		var c protocol.Connection
		w.code("connect", w.ben.Do(w.ctx, s, "connect", protocol.ConnectRequest{Channel: "/window"}, &c), "")
		tape := w.tape(w.ben, s, c.URL)
		w.until("the picture", func() bool { return tape.size() > 0 })
		if l.opens.Load() != 1 {
			t.Errorf("opened %d times", l.opens.Load())
		}
		_, err = call(w.ana, "set_light", glow{300})
		w.code("a value out of range", err, protocol.InvalidRequest)
		if got, err := call(w.ana, "set_light", glow{200}); err != nil || got.Light != 200 {
			t.Errorf("set_light: %v %v", got, err)
		}
		tape.cut()
		w.until("going offline", func() bool { return l.Live() == nil })

		again := newLamp()
		w.restart(r, shop(again))
		if got := again.light.Load(); got != 200 {
			t.Errorf("after a restart the light is %d", got)
		}
	})
}

func TestFeedsAreChecked(t *testing.T) {
	for want, change := range map[string]func(*service.Config){
		"no channel /door": func(c *service.Config) {
			c.Operations = []service.Operation{service.Own("open", "/door", protocol.Read, true, "", func(context.Context, protocol.Empty) (glow, error) { return glow{}, nil })}
		},
		"needs a name": func(c *service.Config) {
			c.Operations = []service.Operation{service.Own("Open Door", "/window", protocol.Read, true, "", func(context.Context, protocol.Empty) (glow, error) { return glow{}, nil })}
		},
		"two operations": func(c *service.Config) {
			c.Operations = []service.Operation{service.Own("connect", "/window", protocol.Read, true, "", func(context.Context, protocol.Empty) (glow, error) { return glow{}, nil })}
		},
		"needs a source": func(c *service.Config) { c.Feeds = nil },
	} {
		cfg := shop(newLamp())
		change(&cfg)
		cfg.Dir, cfg.Log, cfg.Network, cfg.URL = t.TempDir(), quiet(), "http://127.0.0.1:1", "http://127.0.0.1:2"
		if _, err := service.New(cfg); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("got %v, want %q", err, want)
		}
	}
}
