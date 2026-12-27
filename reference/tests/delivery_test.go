package tests

import (
	"context"
	"crypto/tls"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/Channel-Commons/channel-protocol/reference/client"
	"github.com/Channel-Commons/channel-protocol/reference/protocol"
)

func TestQueue(t *testing.T) {
	inspect := func(w *world, c *client.Client, s *protocol.Service) []protocol.Item {
		w.t.Helper()
		var out protocol.ItemList
		w.code("inspect", c.Do(w.ctx, s, "inspect_queue", protocol.InspectRequest{Channel: "/questions"}, &out), "")
		return out.Items
	}
	setup := func(w *world) *protocol.Service {
		_, s := w.serve(text())
		w.decide(s, protocol.AccessDecision{Identity: "ben", Channel: "/questions", Right: "read", Decision: "grant"})
		for _, item := range []string{"A", "B"} {
			w.code("write", w.write(w.ana, s, "/questions", "q-"+item, item), "")
			w.code("write", w.write(w.ana, s, "/archive", "r-"+item, item), "")
		}
		return s
	}
	each(t, "QUE-1", func(w *world) {
		s := setup(w)
		first := inspect(w, w.ben, s)
		same(w, "items", len(first), 2)
		same(w, "content hidden", first[0].Content, "")
		same(w, "second inspection", inspect(w, w.ben, s), first)
		got, err := w.pull(w.ben, s, "/questions", 0)
		w.code("pull", err, "")
		same(w, "pull", content(got), "A")
		same(w, "state", inspect(w, w.ben, s)[0].State, "leased")
	})
	each(t, "QUE-2 QUE-6", func(w *world) {
		s := setup(w)
		one, err := w.pull(w.ana, s, "/questions", 0)
		w.code("pull", err, "")
		two, err := w.pull(w.ben, s, "/questions", 0)
		w.code("pull", err, "")
		same(w, "readers get", []string{content(one), content(two)}, []string{"A", "B"})
		w.code("ack", w.ack(w.ana, s, "/questions", one.Lease), "")
		w.code("ack twice", w.ack(w.ana, s, "/questions", one.Lease), "")
		w.code("ack another's lease", w.ack(w.ana, s, "/questions", two.Lease), protocol.Conflict)
		w.code("ack", w.ack(w.ben, s, "/questions", two.Lease), "")
		none, err := w.pull(w.ben, s, "/questions", 0)
		w.code("pull from empty", err, "")
		same(w, "empty", content(none), "(none)")
	})
	each(t, "QUE-3", func(w *world) {
		s := setup(w)
		same(w, "access", w.access(w.ben, s, "/archive", "read"), "granted")
		for _, c := range []*client.Client{w.ana, w.ben} {
			var read []string
			for range 3 {
				got, err := w.pull(c, s, "/archive", 0)
				w.code("pull", err, "")
				again, err := w.pull(c, s, "/archive", 0)
				w.code("pull again", err, "")
				same(w, "a repeated pull", content(again), content(got))
				read = append(read, content(again))
				if again.Item != nil {
					w.code("ack", w.ack(c, s, "/archive", again.Lease), "")
				}
			}
			same(w, "reader sees", read, []string{"A", "B", "(none)"})
		}
	})
	each(t, "QUE-4 QUE-5", func(w *world) {
		s := setup(w)
		lost, err := w.pull(w.ben, s, "/questions", 1)
		w.code("pull", err, "")
		same(w, "first", content(lost), "A")
		time.Sleep(1200 * time.Millisecond)
		w.code("late ack", w.ack(w.ben, s, "/questions", lost.Lease), protocol.Conflict)
		again, err := w.pull(w.ana, s, "/questions", 0)
		w.code("pull", err, "")
		same(w, "returned before B", content(again), "A")
	})
	each(t, "QUE-7", func(w *world) {
		s := setup(w)
		w.code("retry", w.write(w.ana, s, "/questions", "q-A", "A"), "")
		same(w, "items", len(inspect(w, w.ana, s)), 2)
		w.code("other content", w.write(w.ana, s, "/questions", "q-A", "C"), protocol.Conflict)
	})
}

func TestBroadcast(t *testing.T) {
	sequences := func(items []protocol.Item) (out []int64) {
		for _, item := range items {
			out = append(out, item.Sequence)
		}
		return out
	}
	// listen starts a listener and returns once it has surely joined.
	listen := func(w *world, c *client.Client, s *protocol.Service, n int) <-chan []protocol.Item {
		done := make(chan []protocol.Item, 1)
		go func() {
			var told []protocol.Item
			items, err := c.Listen(w.ctx, s, protocol.ListenRequest{Channel: "/answers", MaxItems: n, TimeoutSeconds: 20},
				func(item protocol.Item) { told = append(told, item) })
			if err != nil {
				w.t.Errorf("listen: %v", err)
			}
			if len(told) != len(items) {
				w.t.Errorf("told of %d items, received %d", len(told), len(items))
			}
			done <- items
		}()
		time.Sleep(300 * time.Millisecond)
		return done
	}
	each(t, "BRD-1 BRD-2 BRD-3", func(w *world) {
		_, s := w.serve(text())
		w.access(w.ben, s, "/answers", "read")
		for _, id := range []string{"1", "2", "3"} {
			w.publish(s, id)
		}
		same(w, "retry is one item", w.publish(s, "3").Sequence, int64(3))
		got := listen(w, w.ben, s, 1)
		w.publish(s, "4")
		same(w, "late joiner", sequences(<-got), []int64{4})
		w.publish(s, "5")
		got = listen(w, w.ben, s, 2)
		w.publish(s, "6")
		w.publish(s, "7")
		same(w, "after rejoining", sequences(<-got), []int64{6, 7})
	})
	each(t, "BRD-4", func(w *world) {
		_, s := w.serve(text())
		w.access(w.ben, s, "/answers", "read")
		token, err := w.cal.Token(w.ctx, s.Address)
		w.code("token", err, "")
		w.access(w.cal, s, "/answers", "read")
		// cal opens the stream and never reads it.
		u, _ := url.Parse(s.URL)
		at := u.Host
		if u.Port() == "" {
			at += ":https"
		}
		conn, err := net.Dial("tcp", at)
		if err != nil {
			w.t.Fatal(err)
		}
		defer conn.Close()
		_ = conn.(*net.TCPConn).SetReadBuffer(1024)
		if u.Scheme == "https" {
			conn = tls.Client(conn, &tls.Config{ServerName: u.Hostname()})
		}
		r, _ := http.NewRequest("GET", s.URL+"/answers", nil)
		r.Header.Set("Authorization", "Bearer "+token)
		_ = r.Write(conn)
		const n = 120
		got := listen(w, w.ben, s, n)
		start, limit := time.Now(), 15*time.Second
		if os.Getenv("CHANNEL_TESTBED") != "" {
			limit = 30 * time.Second // the way there is slower
		}
		big := strings.Repeat("x", 50_000)
		for i := range n {
			w.code("publish", w.ana.Do(w.ctx, s, "publish", protocol.PublishRequest{Channel: "/answers", ID: client.NewID(), Content: big}, nil), "")
			if took := time.Since(start); took > limit {
				w.t.Fatalf("the sender was held up: %d items in %v", i, took)
			}
		}
		same(w, "the other listener gets everything", len(<-got), n)
	})
}

func TestDemo(t *testing.T) {
	each(t, "DEMO-1", func(w *world) {
		w.serve(text())
		// A client finds the service by searching. Nothing else is known.
		find := func(c *client.Client) *protocol.Service {
			var found protocol.ServiceList
			w.code("search", c.Root(w.ctx, "search", protocol.SearchRequest{Q: "answers"}, &found), "")
			return &found.Services[0]
		}
		s := find(w.ben)
		answers := make(chan string, 2)
		for _, c := range []*client.Client{w.ben, w.cal} {
			same(w, "listen access", w.access(c, find(c), "/answers", "read"), "granted")
			go func() {
				items, err := c.Listen(w.ctx, s, protocol.ListenRequest{Channel: "/answers", TimeoutSeconds: 20}, nil)
				if err != nil || len(items) != 1 {
					w.t.Errorf("listen: %v %v", items, err)
					answers <- ""
					return
				}
				answers <- items[0].Content
			}()
		}
		same(w, "question access", w.access(w.ben, s, "/questions", "write"), "granted")
		time.Sleep(300 * time.Millisecond)
		w.code("ask", w.write(w.ben, s, "/questions", "q-1", "What is a channel?"), "")
		got, err := w.pull(w.ana, s, "/questions", 0)
		w.code("owner pulls", err, "")
		same(w, "question", []string{got.Item.Writer, content(got)}, []string{"ben", "What is a channel?"})
		w.code("answer", w.ana.Do(w.ctx, s, "publish", protocol.PublishRequest{Channel: "/answers", ID: "a-1", Content: "One stream."}, nil), "")
		w.code("ack", w.ack(w.ana, s, "/questions", got.Lease), "")
		same(w, "both hear it", []string{<-answers, <-answers}, []string{"One stream.", "One stream."})
		_, err = w.pull(w.cal, s, "/questions", 0)
		w.code("cal reads questions", err, protocol.AccessDenied)
	})
}

func TestOwnQueues(t *testing.T) {
	t.Parallel()
	each(t, "own queues", func(w *world) {
		r, s := w.serve(text())
		if r.Service == nil {
			w.t.Skip("this uses the program from Go")
		}
		type took struct {
			item protocol.Item
			err  error
		}
		taken := make(chan took, 1)
		go func() {
			item, err := r.Take(w.ctx, "/questions")
			taken <- took{item, err}
		}()
		same(w, "access", w.access(w.ben, s, "/questions", "write"), "granted")
		same(w, "access", w.access(w.ben, s, "/archive", "read"), "granted")
		time.Sleep(50 * time.Millisecond) // Take is waiting
		w.code("write", w.write(w.ben, s, "/questions", "q-1", "Why?"), "")
		select {
		case got := <-taken:
			w.code("take", got.err, "")
			same(w, "taken", []string{got.item.Content, got.item.Writer}, []string{"Why?", "ben"})
		case <-time.After(5 * time.Second):
			t.Fatal("Take did not return")
		}
		left, err := w.pull(w.ana, s, "/questions", 0)
		w.code("pull", err, "")
		same(w, "consumed", content(left), "(none)")

		_, err = r.Put("/archive", "Because.")
		w.code("put", err, "")
		got, err := w.pull(w.ben, s, "/archive", 0)
		w.code("pull", err, "")
		same(w, "put", []string{content(got), got.Item.Writer}, []string{"Because.", "helpdesk"})

		_, err = r.Take(w.ctx, "/answers")
		w.code("take from a broadcast", err, protocol.InvalidRequest)
		_, err = r.Put("/archive", "")
		w.code("put nothing", err, protocol.InvalidRequest)
		ctx, cancel := context.WithTimeout(w.ctx, 100*time.Millisecond)
		defer cancel()
		if _, err := r.Take(ctx, "/questions"); err != context.DeadlineExceeded {
			t.Errorf("take from an empty queue: %v", err)
		}
	})
}
