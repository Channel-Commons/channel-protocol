package tests

import (
	"fmt"
	"os"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/Channel-Commons/channel-protocol/reference/client"
	"github.com/Channel-Commons/channel-protocol/reference/protocol"
	"github.com/Channel-Commons/channel-protocol/reference/testbed"
)

// One copy of a service stops while many people use it. CHANNEL_COPIES says
// how many copies the bed runs.
func TestCopies(t *testing.T) {
	t.Parallel()
	if n, _ := strconv.Atoi(os.Getenv("CHANNEL_COPIES")); n < 2 {
		t.Skip("this needs a bed with several copies, and CHANNEL_COPIES")
	}
	const writers, readers, perWriter = 6, 10, 15
	each(t, "QUE-2 while a copy stops", func(w *world) {
		r, s := w.serve(text())
		people := []*client.Client{w.ana, w.ben, w.cal}
		for id, c := range map[string]*client.Client{"ben": w.ben, "cal": w.cal} {
			w.decide(s, protocol.AccessDecision{Identity: id, Channel: "/questions", Right: "read", Decision: "grant"})
			same(w, "access", w.access(c, s, "/questions", "write"), "granted")
		}
		// A request that breaks off is repeated, as a client may.
		again := func(what string, do func() error) {
			err := do()
			for end := time.Now().Add(10 * time.Second); err != nil && protocol.Code(err) != protocol.Conflict && w.ctx.Err() == nil && time.Now().Before(end); err = do() {
				time.Sleep(50 * time.Millisecond)
			}
			if err != nil {
				w.t.Errorf("%s: %v", what, err)
			}
		}
		var mu sync.Mutex
		times := map[string]int{}
		var write, read sync.WaitGroup
		written := make(chan struct{})
		for i := range writers {
			write.Go(func() {
				for n := range perWriter {
					id := fmt.Sprintf("q-%d-%d", i, n)
					again("write", func() error { return w.write(people[i%3], s, "/questions", id, id) })
				}
			})
		}
		for i := range readers {
			read.Go(func() {
				for {
					var got protocol.PullResult
					again("pull", func() (err error) { got, err = w.pull(people[i%3], s, "/questions", 5); return err })
					if got.Item == nil {
						select {
						case <-written:
							return
						case <-time.After(50 * time.Millisecond):
							continue
						}
					}
					mu.Lock()
					times[got.Item.Content]++
					mu.Unlock()
					again("ack", func() error { return w.ack(people[i%3], s, "/questions", got.Lease) })
				}
			})
		}
		began := time.Now()
		time.Sleep(300 * time.Millisecond)
		w.do("stop", testbed.Command{URL: r.url, Copies: 1})
		write.Wait()
		close(written)
		read.Wait()
		w.t.Logf("%d items written, read and acknowledged in %v", len(times), time.Since(began).Round(time.Millisecond))
		same(w, "items read", len(times), writers*perWriter)
		for id, n := range times {
			if n != 1 {
				w.t.Errorf("%s was read %d times", id, n)
			}
		}
	})
	each(t, "BRD-1 while a copy stops", func(w *world) {
		r, s := w.serve(text())
		same(w, "access", w.access(w.ben, s, "/answers", "read"), "granted")
		var hear sync.WaitGroup
		var mu sync.Mutex
		var heard []int // items, for each listener whose stream did not break
		for range 8 {   // on both copies
			hear.Go(func() {
				items, err := w.ben.Listen(w.ctx, s, protocol.ListenRequest{Channel: "/answers", MaxItems: 5, TimeoutSeconds: 10}, nil)
				if err == nil && len(items) == 5 {
					mu.Lock()
					heard = append(heard, len(items))
					mu.Unlock()
				}
			})
		}
		time.Sleep(500 * time.Millisecond)
		for n := range 5 {
			if n == 2 {
				w.do("stop", testbed.Command{URL: r.url, Copies: 1})
			}
			w.publish(s, fmt.Sprint("a-", n))
		}
		hear.Wait()
		if len(heard) == 0 || len(heard) == 8 {
			w.t.Fatalf("%d of 8 listeners heard everything, but one of the two copies stopped", len(heard))
		}
		items := make(chan int, 1)
		go func() { // a listener that connects again
			got, _ := w.ben.Listen(w.ctx, s, protocol.ListenRequest{Channel: "/answers", TimeoutSeconds: 10}, nil)
			items <- len(got)
		}()
		time.Sleep(300 * time.Millisecond)
		w.publish(s, "a-last")
		same(w, "heard after connecting again", <-items, 1)
	})
}
