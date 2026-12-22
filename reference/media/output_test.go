package media

import (
	"context"
	"io"
	"log/slog"
	"slices"
	"testing"
	"time"

	"github.com/Channel-Commons/channel-protocol/reference/protocol"
)

func texts(parts [][]byte) (out []string) {
	for _, p := range parts {
		out = append(out, string(p[:1]))
	}
	return out
}

func TestAfter(t *testing.T) {
	s := newOutput("test", time.Second, slog.New(slog.NewTextHandler(io.Discard, nil)))
	ask := func(timeline string, last int) Recent {
		t.Helper()
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
		defer cancel()
		got, err := s.after(ctx, timeline, last)
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	expect := func(what string, got Recent, start string, last int, parts ...string) {
		t.Helper()
		if string(got.Start) != start || got.Last != last || !slices.Equal(texts(got.Parts), parts) {
			t.Errorf("%s: start %q, last %d, parts %v", what, got.Start, got.Last, texts(got.Parts))
		}
	}
	if _, err := s.after(context.Background(), "", 0); protocol.Code(err) != protocol.Unavailable {
		t.Errorf("before the start: %v", err)
	}

	name := outputs[0]
	s.begin(name, []byte("init"))
	for _, f := range []string{"a", "b", "c", "d"} {
		s.fragment(name, []byte(f))
	}
	first := ask("", 0)
	expect("someone new", first, "init", 4, "b", "c", "d")
	line := first.Timeline
	expect("nothing newer", ask(line, 4), "", 4)
	expect("one behind", ask(line, 3), "", 4, "d")
	expect("ahead of the newest", ask(line, 9), "init", 4, "b", "c", "d")
	expect("another timeline", ask("t-old", 4), "init", 4, "b", "c", "d")

	time.AfterFunc(5*time.Millisecond, func() { s.fragment(name, []byte("e")) })
	expect("the next one", ask(line, 4), "", 5, "e")

	for range kept {
		s.fragment(name, []byte("x"))
	}
	if got := ask(line, 5); got.Start != nil || len(got.Parts) != kept || got.Last != 5+kept {
		t.Errorf("the oldest that is kept: %d parts, last %d", len(got.Parts), got.Last)
	}
	expect("too far behind", ask(line, 4), "init", 5+kept, "x", "x", "x")

	large := make([]byte, mostRaw)
	s.fragment(name, large)
	s.fragment(name, large)
	if got := ask(line, 5+kept); len(got.Parts) != 1 || got.Last != 6+kept {
		t.Errorf("large parts: %d, last %d", len(got.Parts), got.Last)
	}

	ended := make(chan error, 1)
	go func() {
		_, err := s.after(context.Background(), line, 7+kept)
		ended <- err
	}()
	time.Sleep(5 * time.Millisecond)
	s.stop()
	select {
	case err := <-ended:
		if protocol.Code(err) != protocol.Unavailable {
			t.Errorf("when it stops: %v", err)
		}
	case <-time.After(time.Second):
		t.Error("still waiting after the end")
	}
}
