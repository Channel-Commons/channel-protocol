// Package queue implements the queue rules in spec/draft/delivery.md.
// Callers hold their own lock around a Queue.
package queue

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"time"

	"github.com/Channel-Commons/channel-protocol/reference/protocol"
)

// Entry is an item and what the queue needs to know about it.
type Entry struct {
	Item protocol.Item `json:"item"`
	To   string        `json:"to,omitempty"`   // only this reader may see it
	Blob string        `json:"blob,omitempty"` // file holding its bytes
}

type lease struct {
	Sequence int64     `json:"sequence"`
	Reader   string    `json:"reader"`
	Expires  time.Time `json:"expires"`
	Acked    bool      `json:"acked,omitempty"`
}

// Seen remembers a write so that a retry does not repeat it.
type Seen struct {
	Digest string        `json:"digest"`
	Item   protocol.Item `json:"item"`
}

type Queue struct {
	Mode    string            `json:"mode"`
	Next    int64             `json:"next"`
	Entries Entries           `json:"entries"`
	Leases  map[string]*lease `json:"leases"`
	Cursors map[string]int64  `json:"cursors"`
	Seen    map[string]Seen   `json:"seen"`
}

// Entries are in the order of their sequence. They are saved by sequence, so a
// store that saves only what changed need not write the rest when one goes.
type Entries []*Entry

func (all Entries) MarshalJSON() ([]byte, error) {
	by := make(map[string]*Entry, len(all))
	for _, e := range all {
		by[fmt.Sprintf("%020d", e.Item.Sequence)] = e
	}
	return json.Marshal(by)
}

// UnmarshalJSON also reads the list that earlier versions saved.
func (all *Entries) UnmarshalJSON(raw []byte) error {
	if len(raw) > 0 && raw[0] != '{' {
		return json.Unmarshal(raw, (*[]*Entry)(all))
	}
	var by map[string]*Entry
	if err := json.Unmarshal(raw, &by); err != nil {
		return err
	}
	*all = nil
	for _, name := range slices.Sorted(maps.Keys(by)) {
		*all = append(*all, by[name])
	}
	return nil
}

func New(mode string) *Queue {
	return &Queue{Mode: mode, Leases: map[string]*lease{}, Cursors: map[string]int64{}, Seen: map[string]Seen{}}
}

// Digest identifies content for retry checks.
func Digest(parts ...string) string {
	h := sha256.New()
	for _, p := range parts {
		sum := sha256.Sum256([]byte(p))
		h.Write(sum[:])
	}
	return hex.EncodeToString(h.Sum(nil))
}

// Retry reports an earlier write with the same sender and id.
func Retry(seen map[string]Seen, writer, id, digest string) (*protocol.Item, error) {
	if id == "" || len(id) > 200 {
		return nil, protocol.Errorf(protocol.InvalidRequest, "id must be 1 to 200 characters")
	}
	old, ok := seen[writer+" "+id]
	if !ok {
		return nil, nil
	}
	if old.Digest != digest {
		return nil, protocol.Errorf(protocol.Conflict, "id %s was already used with other content", id)
	}
	return &old.Item, nil
}

// Remember records a write for Retry.
func Remember(seen map[string]Seen, digest string, item protocol.Item) {
	item.Content = ""
	seen[item.Writer+" "+item.ID] = Seen{digest, item}
}

// Add appends an entry and returns the item without its content.
func (q *Queue) Add(e Entry) protocol.Item {
	q.Next++
	e.Item.Sequence = q.Next
	if e.Item.WrittenAt.IsZero() {
		e.Item.WrittenAt = time.Now().UTC()
	}
	q.Entries = append(q.Entries, &e)
	item := e.Item
	item.Content = ""
	return item
}

func (e *Entry) visible(reader string) bool { return e.To == "" || e.To == reader }

// leased reports whether another pull must skip the entry.
func (q *Queue) leased(e *Entry, reader string, now time.Time) bool {
	for _, l := range q.Leases {
		if l.Sequence == e.Item.Sequence && !l.Acked && now.Before(l.Expires) &&
			(q.Mode == protocol.Remove || l.Reader == reader) {
			return true
		}
	}
	return false
}

// Inspect lists the items the reader may see, without content.
func (q *Queue) Inspect(reader string, limit int, now time.Time) []protocol.Item {
	items := []protocol.Item{}
	for _, e := range q.Entries {
		if len(items) == limit {
			break
		}
		if !e.visible(reader) {
			continue
		}
		item := e.Item
		item.Content = ""
		item.State = "available"
		if q.leased(e, reader, now) {
			item.State = "leased"
		}
		items = append(items, item)
	}
	return items
}

// Pull leases the reader's next entry, or returns nil.
func (q *Queue) Pull(reader string, life time.Duration, now time.Time) (*Entry, string, time.Time) {
	for id, l := range q.Leases { // forget leases nobody can still ask about
		if now.Sub(l.Expires) > time.Hour {
			delete(q.Leases, id)
		}
	}
	for _, e := range q.Entries {
		if !e.visible(reader) {
			continue
		}
		if q.Mode == protocol.Retain {
			if e.Item.Sequence <= q.Cursors[reader] {
				continue
			}
			for id, l := range q.Leases { // a repeated pull replaces the lease
				if l.Reader == reader && !l.Acked {
					delete(q.Leases, id)
				}
			}
		} else if q.leased(e, reader, now) {
			continue
		}
		id := "l-" + rand.Text()
		expires := now.Add(life).UTC()
		q.Leases[id] = &lease{Sequence: e.Item.Sequence, Reader: reader, Expires: expires}
		return e, id, expires
	}
	return nil, "", time.Time{}
}

// Leased returns the entry held by a lease that is still in force.
func (q *Queue) Leased(reader, id string, now time.Time) (*Entry, error) {
	l := q.Leases[id]
	if l == nil || l.Reader != reader || l.Acked || !now.Before(l.Expires) {
		return nil, protocol.Errorf(protocol.Conflict, "the lease has ended")
	}
	for _, e := range q.Entries {
		if e.Item.Sequence == l.Sequence {
			return e, nil
		}
	}
	return nil, protocol.Errorf(protocol.Conflict, "the item is no longer in the queue")
}

// Ack consumes the leased entry. It returns the entry if it left the queue.
func (q *Queue) Ack(reader, id string, now time.Time) (*Entry, error) {
	if l := q.Leases[id]; l != nil && l.Reader == reader && l.Acked {
		return nil, nil
	}
	e, err := q.Leased(reader, id, now)
	if err != nil {
		return nil, err
	}
	q.Leases[id].Acked = true
	if q.Mode == protocol.Retain {
		q.Cursors[reader] = e.Item.Sequence
		return nil, nil
	}
	for i, other := range q.Entries {
		if other == e {
			q.Entries = append(q.Entries[:i], q.Entries[i+1:]...)
			break
		}
	}
	return e, nil
}

// Limit checks how many items a reader asked to inspect.
func Limit(n int) (int, error) {
	if n == 0 {
		return 100, nil
	}
	if n < 1 || n > 1000 {
		return 0, protocol.Errorf(protocol.InvalidRequest, "limit must be 1 to 1000")
	}
	return n, nil
}

// Life checks how long a reader asked to hold a lease.
func Life(seconds int) (time.Duration, error) {
	if seconds == 0 {
		return 30 * time.Second, nil
	}
	if seconds < 1 || seconds > 300 {
		return 0, protocol.Errorf(protocol.InvalidRequest, "lease_seconds must be 1 to 300")
	}
	return time.Duration(seconds) * time.Second, nil
}
