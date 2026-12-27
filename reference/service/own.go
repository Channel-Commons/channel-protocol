package service

import (
	"context"
	"time"

	"github.com/Channel-Commons/channel-protocol/reference/protocol"
	"github.com/Channel-Commons/channel-protocol/reference/queue"
	"github.com/Channel-Commons/channel-protocol/reference/store"
)

// Take waits for the next item on one of the service's own text queues and
// consumes it, as the owner would. It is for the program that runs the
// service: answering questions from one queue, for example.
func (s *Service) Take(ctx context.Context, path string) (protocol.Item, error) {
	for {
		s.mu.Lock()
		var item *protocol.Item
		err := store.Again(func() error {
			q, err := s.ownQueue(path)
			if err != nil {
				return err
			}
			now := time.Now()
			e, lease, _ := q.Pull(s.cfg.Owner, time.Minute, now)
			if e == nil {
				item = nil
				return nil
			}
			found := e.Item
			item = &found
			if _, err := q.Ack(s.cfg.Owner, lease, now); err != nil {
				return err
			}
			return s.save()
		})
		wait := s.arrival(path)
		s.mu.Unlock()
		if err != nil {
			return protocol.Item{}, err
		}
		if item != nil {
			return *item, nil
		}
		select {
		case <-ctx.Done():
			return protocol.Item{}, ctx.Err()
		case <-wait:
		}
	}
}

// Put adds text to one of the service's own text queues. The service's name is
// its writer.
func (s *Service) Put(path, text string) (protocol.Item, error) {
	if text == "" || len(text) > 1<<20 {
		return protocol.Item{}, protocol.Errorf(protocol.InvalidRequest, "content must be 1 byte to 1 MB")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	var item protocol.Item
	err := store.Again(func() error {
		q, err := s.ownQueue(path)
		if err != nil {
			return err
		}
		item = q.Add(queue.Entry{Item: protocol.Item{Writer: s.cfg.Name, MediaType: "text/plain", Content: text, Size: len(text)}})
		return s.save()
	})
	if err != nil {
		return protocol.Item{}, err
	}
	s.arrived(path)
	return item, nil
}

// ownQueue is a text queue of this service. The lock must be held.
func (s *Service) ownQueue(path string) (*queue.Queue, error) {
	ch, err := s.channel(path)
	if err != nil {
		return nil, err
	}
	if ch.Delivery != protocol.Queue || ch.Stream != protocol.Text {
		return nil, protocol.Errorf(protocol.InvalidRequest, "%s is not a text queue", path)
	}
	return s.st.Value.Queues[path], nil
}

// arrival is closed when an item is next added to the queue. The lock must be
// held.
func (s *Service) arrival(path string) <-chan struct{} {
	if s.waiting == nil {
		s.waiting = map[string]chan struct{}{}
	}
	if s.waiting[path] == nil {
		s.waiting[path] = make(chan struct{})
	}
	return s.waiting[path]
}

// arrived wakes whoever waits for the queue. The lock must be held.
func (s *Service) arrived(path string) {
	if c := s.waiting[path]; c != nil {
		close(c)
		delete(s.waiting, path)
	}
}
