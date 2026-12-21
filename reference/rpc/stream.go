package rpc

import (
	"context"
	"net/http"
	"sync"
	"time"
)

// Stream writes a long response that ends as soon as its context does, even
// while a write is waiting for a slow reader.
type Stream struct {
	http.ResponseWriter
	Sent int64

	ctx     context.Context
	control *http.ResponseController
	timeout time.Duration
	stop    func() bool
	stopped chan struct{}
	mu      sync.Mutex
	ended   bool
}

// NewStream allows each write to take up to timeout. Close must be called.
func NewStream(ctx context.Context, w http.ResponseWriter, timeout time.Duration) *Stream {
	s := &Stream{ResponseWriter: w, ctx: ctx, control: http.NewResponseController(w), timeout: timeout, stopped: make(chan struct{})}
	s.stop = context.AfterFunc(ctx, func() {
		s.mu.Lock()
		s.ended = true
		_ = s.control.SetWriteDeadline(time.Now())
		s.mu.Unlock()
		close(s.stopped)
	})
	return s
}

// Start answers before there is anything to send.
func (s *Stream) Start() {
	s.WriteHeader(http.StatusOK)
	_ = s.control.Flush()
}

func (s *Stream) Write(p []byte) (int, error) {
	s.mu.Lock()
	if s.ended || s.ctx.Err() != nil {
		s.mu.Unlock()
		return 0, context.Canceled
	}
	_ = s.control.SetWriteDeadline(time.Now().Add(s.timeout))
	s.mu.Unlock()
	n, err := s.ResponseWriter.Write(p)
	s.Sent += int64(n)
	if err == nil {
		err = s.control.Flush()
	}
	return n, err
}

// Close leaves the connection usable for another request, unless the stream
// was cut off.
func (s *Stream) Close() {
	if s.stop() {
		_ = s.control.SetWriteDeadline(time.Time{})
	} else {
		<-s.stopped
	}
}
