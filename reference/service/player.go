package service

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/Channel-Commons/channel-protocol/reference/client"
	"github.com/Channel-Commons/channel-protocol/reference/media"
	"github.com/Channel-Commons/channel-protocol/reference/protocol"
	"github.com/Channel-Commons/channel-protocol/reference/rpc"
)

type playInput struct {
	Video    string   `json:"video,omitempty" jsonschema:"path or title from list_videos. Leave out to continue the current video"`
	Position *float64 `json:"position,omitempty" jsonschema:"seconds from the beginning"`
}

type seekInput struct {
	Position float64 `json:"position" jsonschema:"seconds from the beginning"`
}

type videoList struct {
	Videos []media.Video `json:"videos"`
}

// player returns the service's player and the channel it feeds.
func (s *Service) player() (*media.Player, string) {
	for _, c := range s.cfg.Channels {
		if p, ok := s.sources[c.Source].(*media.Player); ok && c.Stream != protocol.Text {
			return p, c.Path
		}
	}
	return nil, ""
}

// checkPlayers allows one player feeding one media channel, because its
// operations do not name a channel.
func (s *Service) checkPlayers() error {
	players, channels := 0, 0
	for _, feed := range s.sources {
		if _, ok := feed.(*media.Player); ok {
			players++
		}
	}
	for _, c := range s.cfg.Channels {
		if _, ok := s.sources[c.Source].(*media.Player); ok && c.Stream != protocol.Text {
			channels++
		}
	}
	if players > 1 || players != channels {
		return fmt.Errorf("a service can have one folder of videos, feeding one media channel")
	}
	return nil
}

// own defines an operation that this draft does not know. It needs a right on
// a channel, checked before anything else happens.
func own[In, Out any](s *Service, name, channel, right string, readOnly bool, description string,
	handle func(context.Context, In) (Out, error)) *rpc.Op {
	op := rpc.Define(name, "POST", "/v1/operations/"+name, description, func(ctx context.Context, c *rpc.Caller, in In) (Out, error) {
		var none Out
		s.mu.Lock()
		err := s.allowed(c.Identity, channel, right)
		s.mu.Unlock()
		if err != nil {
			return none, err
		}
		out, err := handle(ctx, in)
		if !readOnly {
			s.cfg.Log.Info("operation", "name", name, "channel", channel, "identity", c.Identity, "act", c.Act, "app", c.App, "code", protocol.Code(err))
		}
		return out, err
	})
	op.Info.Channel, op.Info.Right, op.Info.ReadOnly = channel, right, &readOnly
	return op
}

func (s *Service) playerOps() []*rpc.Op {
	p, channel := s.player()
	if p == nil {
		return nil
	}
	status := func(err error) (media.Status, error) {
		now, _ := p.Now()
		return now, err
	}
	return []*rpc.Op{
		own(s, "list_videos", channel, protocol.Read, true, "List the videos that can be played",
			func(ctx context.Context, _ protocol.Empty) (videoList, error) {
				videos, err := p.Videos(ctx)
				return videoList{videos}, err
			}),
		own(s, "player_status", channel, protocol.Read, true, "Show what is playing, whether it is paused, and the position in seconds",
			func(context.Context, protocol.Empty) (media.Status, error) { return status(nil) }),
		own(s, "play", channel, protocol.Write, false, "Play a video for everyone watching, or continue the current one",
			func(ctx context.Context, in playInput) (media.Status, error) {
				return status(p.Play(ctx, in.Video, in.Position))
			}),
		own(s, "pause", channel, protocol.Write, false, "Pause for everyone watching. The picture stays",
			func(context.Context, protocol.Empty) (media.Status, error) { return status(p.Pause()) }),
		own(s, "seek", channel, protocol.Write, false, "Move to a time in the current video. It stays playing or paused",
			func(ctx context.Context, in seekInput) (media.Status, error) {
				return status(p.Seek(ctx, in.Position))
			}),
		own(s, "stop", channel, protocol.Write, false, "Take the channel offline. Play continues from the same position",
			func(context.Context, protocol.Empty) (media.Status, error) { return status(p.Stop()) }),
	}
}

// follow announces every change on the player's text channels and remembers
// the position.
func (s *Service) follow(ctx context.Context, name string, p *media.Player) {
	remember := func() {
		_, at := p.Now()
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.st.Positions[name] == at {
			return
		}
		s.st.Positions[name] = at
		if err := s.save(); err != nil {
			s.cfg.Log.Error("state not saved", "error", err)
		}
	}
	defer remember()
	tick := time.NewTicker(10 * time.Second)
	defer tick.Stop()
	last := ""
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			remember()
			continue
		case <-p.Changes():
		}
		remember()
		now, _ := p.Now()
		raw, _ := json.Marshal(now)
		if string(raw) == last {
			continue
		}
		last = string(raw)
		for _, c := range s.cfg.Channels {
			if c.Stream != protocol.Text || c.Delivery != protocol.Broadcast || s.sources[c.Source] != media.Feed(p) {
				continue
			}
			if _, err := s.send(c.Path, protocol.Item{ID: client.NewID(), Writer: s.cfg.Owner, MediaType: "application/json", Content: last,
				Timeline: now.Timeline, MediaTime: now.MediaTime}, false); err != nil {
				s.cfg.Log.Error("status not sent", "error", err)
			}
		}
	}
}
