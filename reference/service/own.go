package service

import (
	"context"
	"time"

	"github.com/Channel-Commons/channel-protocol/reference/protocol"
	"github.com/Channel-Commons/channel-protocol/reference/queue"
)

// Take waits for the next item on one of the service's own text queues and
// consumes it, as the owner would. It is for the program that runs the
// service: answering questions from one queue, for example.
func (s *Service) Take(ctx context.Context, path string) (protocol.Item, error) {
	for {
		s.mu.Lock()
		q, err := s.ownQueue(path)
		if err != nil {
			s.mu.Unlock()
			return protocol.Item{}, err
		}
		now := time.Now()
		if e, lease, _ := q.Pull(s.cfg.Owner, time.Minute, now); e != nil {
			item := e.Item
			_, err := q.Ack(s.cfg.Owner, lease, now)
			if err == nil {
				err = s.save()
			}
			s.mu.Unlock()
			return item, err
		}
		wait := s.arrival(path)
		s.mu.Unlock()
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
	q, err := s.ownQueue(path)
	if err != nil {
		return protocol.Item{}, err
	}
	item := q.Add(queue.Entry{Item: protocol.Item{Writer: s.cfg.Name, MediaType: "text/plain", Content: text, Size: len(text)}})
	s.arrived(path)
	return item, s.save()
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
	return s.st.Queues[path], nil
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
