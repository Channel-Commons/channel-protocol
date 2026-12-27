package service

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/Channel-Commons/channel-protocol/reference/client"
	"github.com/Channel-Commons/channel-protocol/reference/media"
	"github.com/Channel-Commons/channel-protocol/reference/protocol"
	"github.com/Channel-Commons/channel-protocol/reference/queue"
	"github.com/Channel-Commons/channel-protocol/reference/rpc"
)

const (
	backlog      = 64               // text items a listener may fall behind
	writeTimeout = 15 * time.Second // for one write to a listener
	keepAlive    = 15 * time.Second
	shortItem    = 4 << 10 // bytes of a broadcast item to keep with the state
	publishedCap = 10000   // after this many, forget the ids of old items
	remember     = 24 * time.Hour
)

func (s *Service) publish(_ context.Context, c *rpc.Caller, in protocol.PublishRequest) (protocol.ItemResult, error) {
	ch, err := s.channel(in.Channel)
	if err != nil {
		return protocol.ItemResult{}, err
	}
	s.mu.Lock()
	err = s.allowed(c.Identity, in.Channel, protocol.Write)
	s.mu.Unlock()
	if err != nil {
		return protocol.ItemResult{}, err
	}
	if ch.Delivery != protocol.Broadcast || ch.Stream != protocol.Text || ch.Source != "" {
		return protocol.ItemResult{}, protocol.Errorf(protocol.InvalidRequest, "%s does not take published text", in.Channel)
	}
	if in.Content == "" || len(in.Content) > 1<<20 {
		return protocol.ItemResult{}, protocol.Errorf(protocol.InvalidRequest, "content must be 1 byte to 1 MB")
	}
	item, err := s.send(in.Channel, protocol.Item{ID: in.ID, Writer: c.Identity, MediaType: "text/plain", Content: in.Content}, true)
	return protocol.ItemResult{Item: item}, err
}

// send numbers an item, saves that, and offers it to every listener without
// waiting. The ids of items that a sender may retry are remembered.
func (s *Service) send(path string, item protocol.Item, retried bool) (protocol.Item, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	digest := queue.Digest(item.Content)
	seen := s.st.Value.Published
	if retried {
		item.Writer += " " + path // ids are per channel
		old, err := queue.Retry(seen, item.Writer, item.ID, digest)
		if err != nil {
			return protocol.Item{}, err
		}
		if old != nil {
			found := *old
			found.Writer, _, _ = strings.Cut(found.Writer, " ")
			return found, s.save() // the first attempt may have failed here
		}
	}
	s.st.Value.Sequences[path]++
	item.Sequence = s.st.Value.Sequences[path]
	item.Size = len(item.Content)
	item.WrittenAt = time.Now().UTC()
	if retried {
		if len(seen) >= publishedCap {
			for id, old := range seen {
				if time.Since(old.Item.WrittenAt) > remember {
					delete(seen, id)
				}
			}
		}
		queue.Remember(seen, digest, item)
		item.Writer, _, _ = strings.Cut(item.Writer, " ")
	}
	var old []recent
	if s.st.Shared() {
		kept := recent{Item: item}
		if len(item.Content) > shortItem {
			kept.Content, kept.Long = "", "item-"+client.NewID()
			if err := s.cfg.Store.Put(kept.Long, []byte(item.Content)); err != nil {
				return protocol.Item{}, err
			}
		}
		old = s.trim(path, backlog-1)
		s.st.Value.Recent[path] = append(s.st.Value.Recent[path], kept)
		if err := s.save(); err != nil {
			s.discard([]recent{kept})
			return protocol.Item{}, err
		}
	} else if err := s.save(); err != nil {
		return protocol.Item{}, err
	}
	s.discard(old)
	s.offer(path, item)
	item.Content = ""
	return item, nil
}

// recent is a broadcast item that other copies of the service may still have
// to pass on.
type recent struct {
	protocol.Item
	Long string `json:"long,omitempty"` // where its content is, if it is long
}

// trim forgets the items on a channel that every copy has seen or is too late
// for, and returns them. The lock must be held.
func (s *Service) trim(path string, most int) []recent {
	items := s.st.Value.Recent[path]
	n := max(0, len(items)-most)
	for n < len(items) && time.Since(items[n].WrittenAt) > 3*unread {
		n++
	}
	if n == len(items) {
		delete(s.st.Value.Recent, path)
	} else {
		s.st.Value.Recent[path] = slices.Clone(items[n:])
	}
	return items[:n]
}

// discard removes the content of items that nobody needs any more.
func (s *Service) discard(items []recent) {
	for _, item := range items {
		if item.Long == "" {
			continue
		}
		if err := s.cfg.Store.Remove(item.Long); err != nil {
			s.cfg.Log.Warn("old item not removed", "error", err)
		}
	}
}

// offer gives the listeners on this copy an item that they do not have yet.
// One that is too far behind, or has missed an item, must join again. The lock
// must be held.
func (s *Service) offer(path string, item protocol.Item) {
	for l := range s.listeners[path] {
		if item.Sequence <= l.after {
			continue
		}
		if item.Sequence == l.after+1 {
			l.after++
			select {
			case l.items <- item:
				continue
			default:
			}
		}
		delete(s.listeners[path], l)
		close(l.items)
	}
}

// deliver offers what other copies of the service have sent, and wakes those
// who wait for a queue.
func (s *Service) deliver() {
	for path, items := range s.st.Value.Recent {
		for _, r := range items {
			wanted := false
			for l := range s.listeners[path] {
				wanted = wanted || l.after < r.Sequence
			}
			if !wanted {
				continue
			}
			if r.Long != "" {
				raw, err := s.cfg.Store.Get(r.Long)
				if err != nil {
					s.cfg.Log.Warn("item not passed on", "error", err)
					continue // the next one ends the listeners that missed it
				}
				r.Content = string(raw)
			}
			s.offer(path, r.Item)
		}
	}
	for path := range s.st.Value.Queues {
		s.arrived(path)
	}
}

// watch looks every second for what other copies have saved.
func (s *Service) watch(ctx context.Context) {
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			s.mu.Lock()
			_ = s.refresh()
			s.mu.Unlock()
		}
	}
}

func (s *Service) join(path string) *listener {
	s.mu.Lock()
	defer s.mu.Unlock()
	l := &listener{items: make(chan protocol.Item, backlog), after: s.st.Value.Sequences[path]}
	if s.listeners[path] == nil {
		s.listeners[path] = map[*listener]bool{}
	}
	s.listeners[path][l] = true
	return l
}

func (s *Service) leave(path string, l *listener) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.listeners[path], l)
}

// broadcast checks that the caller can receive a broadcast.
func (s *Service) broadcast(c *rpc.Caller, path string) (*ChannelConfig, error) {
	ch, err := s.channel(path)
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.allowed(c.Identity, path, protocol.Read); err != nil {
		return nil, err
	}
	if ch.Delivery != protocol.Broadcast {
		return nil, protocol.Errorf(protocol.InvalidRequest, "%s is a queue, not a broadcast", path)
	}
	return ch, nil
}

func (s *Service) listen(ctx context.Context, c *rpc.Caller, in protocol.ListenRequest) (protocol.ItemList, error) {
	out := protocol.ItemList{Items: []protocol.Item{}}
	ch, err := s.broadcast(c, in.Channel)
	if err != nil {
		return out, err
	}
	if ch.Stream != protocol.Text {
		return out, protocol.Errorf(protocol.InvalidRequest, "%s carries media. Call connect and open its url", in.Channel)
	}
	if in.MaxItems < 0 || in.MaxItems > 1000 || in.TimeoutSeconds < 0 || in.TimeoutSeconds > 300 {
		return out, protocol.Errorf(protocol.InvalidRequest, "max_items or timeout_seconds is out of range")
	}
	most, wait := max(in.MaxItems, 1), time.Duration(in.TimeoutSeconds)*time.Second
	if wait == 0 {
		wait = 30 * time.Second
	}
	ctx, cancel := s.hold(ctx, c.Identity, in.Channel, protocol.Read)
	defer cancel()
	l := s.join(in.Channel)
	defer s.leave(in.Channel, l)
	timeout := time.After(wait)
	for len(out.Items) < most {
		select {
		case <-ctx.Done():
			return out, nil
		case <-timeout:
			return out, nil
		case item, ok := <-l.items:
			if !ok {
				return out, nil
			}
			out.Items = append(out.Items, item)
			rpc.Emit(ctx, item)
		}
	}
	return out, nil
}

func (s *Service) connect(ctx context.Context, c *rpc.Caller, in protocol.ConnectRequest) (protocol.Connection, error) {
	ch, err := s.broadcast(c, in.Channel)
	if err != nil {
		return protocol.Connection{}, err
	}
	url := s.recordURL() + in.Channel
	parts, err := media.Select(ch.Stream, in.Parts)
	if err != nil {
		return protocol.Connection{}, err
	}
	if ch.Stream == protocol.Text {
		return protocol.Connection{URL: url, Transport: "sse", MediaType: "text/event-stream", State: protocol.Live}, nil
	}
	timeline, err := s.sources[ch.Source].Connect(ctx, parts)
	if err != nil {
		return protocol.Connection{}, err
	}
	if in.Parts != "" {
		url += "?parts=" + strings.Join(parts, ",")
	}
	state := protocol.Live
	if timeline == nil {
		state = protocol.Offline
	}
	return protocol.Connection{URL: url, Transport: "http-fmp4", MediaType: media.Type(parts), Parts: parts, State: state, Timeline: timeline}, nil
}

func (s *Service) recordURL() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.st.Value.Record.URL
}

// openStream serves a channel's own address.
func (s *Service) openStream(server *rpc.Server, w http.ResponseWriter, r *http.Request) {
	c, err := server.Check(r.Header, false)
	if err != nil {
		rpc.WriteError(w, err)
		return
	}
	ch, err := s.broadcast(c, r.URL.Path)
	if err != nil {
		rpc.WriteError(w, err)
		return
	}
	for name := range r.URL.Query() {
		if name != "parts" {
			rpc.WriteError(w, protocol.Errorf(protocol.InvalidRequest, "unknown field %q", name))
			return
		}
	}
	parts, err := media.Select(ch.Stream, r.URL.Query().Get("parts"))
	if err != nil {
		rpc.WriteError(w, err)
		return
	}
	ctx, cancel := s.hold(r.Context(), c.Identity, ch.Path, protocol.Read)
	defer cancel()
	start := time.Now()
	stream := rpc.NewStream(ctx, w, writeTimeout)
	defer stream.Close()
	if ch.Stream == protocol.Text {
		s.sendText(ctx, stream, ch.Path)
	} else if err := s.sources[ch.Source].Serve(ctx, stream, parts); err != nil {
		rpc.WriteError(w, err)
		return
	}
	s.cfg.Log.Info("stream ended", "identity", c.Identity, "channel", ch.Path, "parts", strings.Join(parts, ","),
		"bytes", stream.Sent, "seconds", int(time.Since(start).Seconds()))
}

func (s *Service) sendText(ctx context.Context, w *rpc.Stream, path string) {
	l := s.join(path)
	defer s.leave(path, l)
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-store")
	write := func(text string) bool {
		_, err := io.WriteString(w, text)
		return err == nil
	}
	if !write(": joined\n\n") {
		return
	}
	tick := time.NewTicker(keepAlive)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			if !write(": waiting\n\n") {
				return
			}
		case item, ok := <-l.items:
			if !ok {
				return
			}
			raw, err := json.Marshal(item)
			if err != nil || !write(fmt.Sprintf("id: %d\ndata: %s\n\n", item.Sequence, raw)) {
				return
			}
		}
	}
}

// clip serves the bytes of a leased item. It never consumes the item.
func (s *Service) clip(server *rpc.Server, w http.ResponseWriter, r *http.Request, paced bool) {
	c, err := server.Check(r.Header, false)
	if err != nil {
		rpc.WriteError(w, err)
		return
	}
	entry, channel, err := s.leasedClip(c.Identity, r.PathValue("lease"))
	if err != nil {
		rpc.WriteError(w, err)
		return
	}
	ctx, cancel := s.hold(r.Context(), c.Identity, channel, protocol.Read)
	defer cancel()
	stream := rpc.NewStream(ctx, w, writeTimeout)
	defer stream.Close()
	path := filepath.Join(s.cfg.Dir, entry.Blob)
	if paced {
		if !media.Streamable(entry.Item.MediaType) {
			rpc.WriteError(w, protocol.Errorf(protocol.InvalidRequest, "this clip can only be downloaded"))
			return
		}
		if err := media.ServeFile(ctx, stream, path); err != nil {
			s.cfg.Log.Warn("clip stream ended early", "error", err)
		}
		return
	}
	f, err := os.Open(path)
	if err != nil {
		s.cfg.Log.Error("clip missing", "error", err)
		rpc.WriteError(w, err)
		return
	}
	defer f.Close()
	w.Header().Set("Content-Type", entry.Item.MediaType)
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	http.ServeContent(stream, r, "", entry.Item.WrittenAt, f)
}

func (s *Service) leasedClip(identity, lease string) (*queue.Entry, string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for path, q := range s.st.Value.Queues {
		if s.allowed(identity, path, protocol.Read) != nil {
			continue
		}
		if e, err := q.Leased(identity, lease, time.Now()); err == nil && e.Blob != "" {
			return e, path, nil
		}
	}
	return nil, "", protocol.Errorf(protocol.NotFound, "no clip is leased to you there")
}
