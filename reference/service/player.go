package service

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"time"

	"github.com/Channel-Commons/channel-protocol/reference/client"
	"github.com/Channel-Commons/channel-protocol/reference/media"
	"github.com/Channel-Commons/channel-protocol/reference/protocol"
	"github.com/Channel-Commons/channel-protocol/reference/rpc"
	"github.com/Channel-Commons/channel-protocol/reference/store"
)

type playInput struct {
	Video    string   `json:"video,omitempty" jsonschema:"path or title from list_videos. Leave out to continue the current video"`
	Position *float64 `json:"position,omitempty" jsonschema:"seconds from the beginning"`
}

type seekInput struct {
	Position float64 `json:"position" jsonschema:"seconds from the beginning"`
}

type partInput struct {
	Timeline string `json:"timeline,omitempty" jsonschema:"timeline of the last answer"`
	Last     int    `json:"last,omitempty" jsonschema:"last of the last answer"`
}

// partResult is a piece of the channel for a page that cannot open a stream.
type partResult struct {
	Status   media.Status `json:"status"`
	Timeline string       `json:"timeline,omitempty"`
	Last     int          `json:"last,omitempty"`
	Start    []byte       `json:"start,omitempty"` // set when the page has to begin again
	Parts    [][]byte     `json:"parts,omitempty"` // fragmented MP4, about a second each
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

// nextPart is the operation that feeds the page's picture. The page can reach
// only the app that shows it, so the picture passes through the network.
const nextPart = "next_part"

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

// Operation is one that this package does not know. Make it with Own.
type Operation func(*Service) (*rpc.Op, error)

// Own defines an operation for Config.Operations. The service checks that the
// caller has the right on the channel before it calls handle.
func Own[In, Out any](name, channel, right string, readOnly bool, description string, handle func(context.Context, In) (Out, error)) Operation {
	return func(s *Service) (*rpc.Op, error) {
		if _, err := s.channel(channel); err != nil {
			return nil, fmt.Errorf("operation %s: %w", name, err)
		}
		if right != protocol.Read && right != protocol.Write || !ownName.MatchString(name) {
			return nil, fmt.Errorf("operation %q needs a name in lowercase letters, digits and underscores, and the right read or write", name)
		}
		return own(s, name, channel, right, readOnly, description, handle), nil
	}
}

var ownName = regexp.MustCompile(`^[a-z][a-z0-9_]{0,39}$`)

func (s *Service) playerOps() []*rpc.Op {
	p, channel := s.player()
	if p == nil {
		return nil
	}
	status := func(err error) (media.Status, error) {
		return p.Now(), err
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
		own(s, nextPart, channel, protocol.Read, true, "Only for the player's page. Returns the next second or so of picture and sound, encoded. It is of no use as text",
			func(ctx context.Context, in partInput) (partResult, error) {
				got, err := p.After(ctx, in.Timeline, in.Last)
				if protocol.Code(err) == protocol.Unavailable {
					err = nil // stopped or just stopping. The status says so
				}
				return partResult{p.Now(), got.Timeline, got.Last, got.Start, got.Parts}, err
			}),
		own(s, "stop", channel, protocol.Write, false, "Take the channel offline. Play continues from the same position",
			func(context.Context, protocol.Empty) (media.Status, error) { return status(p.Stop()) }),
	}
}

// follow announces every change on the source's text channels and keeps what
// it remembers.
func (s *Service) follow(ctx context.Context, name string, r media.Reporter) {
	remember := func() {
		memory, err := json.Marshal(r.Report().Memory)
		if err != nil {
			s.cfg.Log.Error("source not remembered", "source", name, "error", err)
			return
		}
		s.mu.Lock()
		defer s.mu.Unlock()
		if err := store.Again(func() error {
			if bytes.Equal(s.st.Value.Positions[name], memory) {
				return nil
			}
			s.st.Value.Positions[name] = memory
			return s.save()
		}); err != nil {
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
		case <-r.Changes():
		}
		remember()
		now := r.Report()
		raw, _ := json.Marshal(now.Status)
		if string(raw) == last {
			continue
		}
		last = string(raw)
		for _, c := range s.cfg.Channels {
			if c.Stream != protocol.Text || c.Delivery != protocol.Broadcast || s.sources[c.Source] != media.Feed(r) {
				continue
			}
			item := protocol.Item{ID: client.NewID(), Writer: s.cfg.Owner, MediaType: "application/json", Content: last,
				Timeline: now.Timeline, MediaTime: now.MediaTime}
			if err := store.Again(func() error { _, err := s.send(c.Path, item, false); return err }); err != nil {
				s.cfg.Log.Error("status not sent", "error", err)
			}
		}
	}
}
