package service

import (
	"context"
	"time"

	"github.com/Channel-Commons/channel-protocol/reference/protocol"
)

// Policies answer an access request when the owner has not decided.
const (
	Open   = "open"   // granted at once
	Ask    = "ask"    // waits for the owner
	Closed = "closed" // refused
)

// Policy is a channel's answer for each right.
type Policy struct {
	Read  string `json:"read"`
	Write string `json:"write"`
}

func (p Policy) of(right string) string {
	policy := p.Read
	if right == protocol.Write {
		policy = p.Write
	}
	if policy == "" {
		return Closed
	}
	return policy
}

func grantKey(identity, channel, right string) string { return identity + " " + right + " " + channel }

// current returns the stored grant with expiry applied. The lock must be held.
func (s *Service) current(identity, channel, right string) *protocol.Grant {
	g := s.st.Value.Grants[grantKey(identity, channel, right)]
	if g != nil && g.Status == "granted" && g.ExpiresAt != nil && !time.Now().Before(*g.ExpiresAt) {
		g.Status = "expired"
	}
	return g
}

// allowed reports whether an identity holds a right. The lock must be held.
func (s *Service) allowed(identity, channel, right string) error {
	if identity == s.st.Value.Record.Owner {
		return nil
	}
	if g := s.current(identity, channel, right); g != nil && g.Status == "granted" {
		return nil
	}
	return protocol.Errorf(protocol.AccessDenied, "%s has no %s access to %s", identity, right, channel)
}

// hold returns a context that ends when the right does. Checking every second
// covers withdrawal, expiry and changes to either.
func (s *Service) hold(ctx context.Context, identity, channel, right string) (context.Context, context.CancelFunc) {
	ctx, cancel := context.WithCancel(ctx)
	go func() {
		tick := time.NewTicker(time.Second)
		defer tick.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-tick.C:
				s.mu.Lock()
				err := s.allowed(identity, channel, right)
				if !s.st.Value.Registered || s.st.Age() > unread {
					err = context.Canceled
				}
				s.mu.Unlock()
				if err != nil {
					cancel()
					return
				}
			}
		}
	}()
	return ctx, cancel
}

func checkRight(right string) error {
	if right != protocol.Read && right != protocol.Write {
		return protocol.Errorf(protocol.InvalidRequest, "right must be read or write")
	}
	return nil
}
