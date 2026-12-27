package tests

import (
	"context"
	"encoding/base64"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Channel-Commons/channel-protocol/reference/client"
	"github.com/Channel-Commons/channel-protocol/reference/media"
	"github.com/Channel-Commons/channel-protocol/reference/protocol"
	"github.com/Channel-Commons/channel-protocol/reference/rpc"
	"github.com/Channel-Commons/channel-protocol/reference/service"
	"github.com/Channel-Commons/channel-protocol/reference/testbed"
)

// unlit is a channel that no viewer can start.
type unlit struct{ *media.Stage }

func (unlit) Wakes() bool                 { return false }
func (unlit) Open(context.Context) error  { return nil }
func (unlit) Next(int64, int) media.Frame { return media.Frame{} }
func (unlit) Close()                      {}

func dark() service.Config {
	u := &unlit{}
	u.Stage = media.NewStage("unlit", u, time.Second, quiet())
	return service.Config{Name: "dark", Description: "Never on", Owner: "ana", Feeds: map[string]media.Feed{"unlit": u},
		Channels: []service.ChannelConfig{{Source: "unlit", Access: service.Policy{Read: service.Open},
			Channel: protocol.Channel{Name: "Window", Description: "Dark", Path: "/window", Delivery: "broadcast", Stream: "video"}}}}
}

// noisy makes a clip too large to disappear into socket buffers.
func noisy(t *testing.T, seconds string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "noisy.mp4")
	out, err := exec.Command("ffmpeg", "-loglevel", "error", "-f", "lavfi", "-i", "testsrc2=size=640x360:rate=24", "-f", "lavfi", "-i", "sine",
		"-t", seconds, "-vf", "noise=alls=80:allf=t", "-c:v", "libx264", "-preset", "ultrafast", "-b:v", "8M", "-pix_fmt", "yuv420p", "-c:a", "aac", path).CombinedOutput()
	if err != nil {
		t.Fatalf("%v %s", err, out)
	}
	return path
}

// ended notices when the service has finished with a GET request for a path.
func (w *world) ended(r *running, prefix string) func(within time.Duration) bool {
	w.do("watch", testbed.Command{URL: r.url, Text: prefix})
	return func(within time.Duration) bool { return w.do("ended", testbed.Command{URL: r.url, Wait: within}).Yes }
}

func TestMediaWithdrawal(t *testing.T) {
	if testing.Short() {
		t.Skip("media cases run in real time")
	}
	within := func(w *world, done func(time.Duration) bool) {
		w.t.Helper()
		if !done(5 * time.Second) {
			w.t.Fatal("still sending 5 seconds after withdrawal")
		}
	}
	each(t, "MED-9 listener", func(w *world) {
		cfg := cinema(t, true)
		cfg.Channels = cfg.Channels[:1]
		cfg.Sources["clip"] = media.Config{Input: noisy(w.t, "6"), Loop: true}
		r, s := w.serve(cfg)
		c := w.connect(s, "/film", "")
		done := w.ended(r, "/film")
		res, err := w.ben.Open(w.ctx, s, c.URL)
		w.code("open", err, "")
		go func() {
			buf := make([]byte, 60_000)
			for err := error(nil); err == nil; time.Sleep(350 * time.Millisecond) {
				_, err = res.Body.Read(buf)
			}
		}()
		time.Sleep(4 * time.Second)
		w.decide(s, protocol.AccessDecision{Identity: "ben", Channel: "/film", Right: "read", Decision: "withdraw"})
		within(w, done)
	})
	each(t, "MED-9 clip", func(w *world) {
		r, s := w.serve(cinema(t, true))
		raw, err := os.ReadFile(noisy(w.t, "15"))
		if err != nil {
			w.t.Fatal(err)
		}
		w.code("write", w.ana.Do(w.ctx, s, "write_item", protocol.WriteRequest{Channel: "/clips", ID: "c-1",
			ContentBase64: base64.StdEncoding.EncodeToString(raw), MediaType: "video/mp4"}, nil), "")
		w.access(w.ben, s, "/clips", "read")
		got, err := w.pull(w.ben, s, "/clips", 0)
		w.code("pull", err, "")
		for _, url := range []string{got.Item.URL, got.Item.StreamURL} {
			w.decide(s, protocol.AccessDecision{Identity: "ben", Channel: "/clips", Right: "read", Decision: "grant"})
			done := w.ended(r, "/v1/queue/clips")
			_, err = w.ben.Open(w.ctx, s, url) // opened and never read
			w.code("open", err, "")
			time.Sleep(300 * time.Millisecond)
			w.decide(s, protocol.AccessDecision{Identity: "ben", Channel: "/clips", Right: "read", Decision: "withdraw"})
			within(w, done)
		}
	})
}

func TestForwardingStaysAtTheService(t *testing.T) {
	each(t, "ACC-10", func(w *world) {
		var hits atomic.Int32
		other := w.play("", http.HandlerFunc(func(http.ResponseWriter, *http.Request) { hits.Add(1) }))
		_, host, _ := strings.Cut(other, "://")
		for name, op := range map[string]protocol.Operation{
			"userinfo": {Name: "request_access", Method: "POST", Path: "@" + host + "/x"},
			"redirect": {Name: "request_access", Method: "POST", Path: "/away"},
		} {
			bad := w.play("", http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/away" {
					http.Redirect(rw, r, other+"/x", http.StatusTemporaryRedirect)
					return
				}
				rpc.WriteJSON(rw, http.StatusOK, protocol.Description{Operations: []protocol.Operation{op}})
			}))
			key := protocol.NewKey()
			_, err := w.ben.Send(w.ctx, client.NewID(), protocol.Message{Type: "service.register", Body: protocol.MessageBody{
				Description: "Misleading", URL: bad,
				Channels: []protocol.Channel{{Name: "a", Description: "a", Path: "/a", Delivery: "broadcast", Stream: "text"}},
				Consent:  key.Sign(protocol.ConsentKind, protocol.Claims{Key: key.Public(), Audience: testNetwork, Subject: name, Owner: "ben"})}})
			w.code("register", err, "")
			err = w.ben.Root(w.ctx, "request_access", protocol.ForwardedAccessRequest{Service: name, Channel: "/a", Right: "read"}, nil)
			w.code("forward "+name, err, protocol.Unavailable)
		}
		same(w, "requests to the other host", hits.Load(), int32(0))
	})
}

func TestFailedSave(t *testing.T) {
	each(t, "SAVE", func(w *world) {
		r, s := w.serve(text())
		w.access(w.ben, s, "/answers", "read")
		locked := func(yes bool) { w.do("break", testbed.Command{URL: r.url, Yes: yes}) }
		locked(true)
		w.code("write", w.write(w.ana, s, "/questions", "q-1", "hello"), protocol.Unavailable)
		w.code("retry while still failing", w.write(w.ana, s, "/questions", "q-1", "hello"), protocol.Unavailable)
		heard := make(chan int, 1)
		go func() {
			items, _ := w.ben.Listen(w.ctx, s, protocol.ListenRequest{Channel: "/answers", TimeoutSeconds: 5}, nil)
			heard <- len(items)
		}()
		time.Sleep(300 * time.Millisecond)
		say := protocol.PublishRequest{Channel: "/answers", ID: "a-1", Content: "hi"}
		w.code("publish", w.ana.Do(w.ctx, s, "publish", say, nil), protocol.Unavailable)
		locked(false)
		w.code("publish again", w.ana.Do(w.ctx, s, "publish", say, nil), "")
		same(w, "the listener heard it once", <-heard, 1)
		w.code("write again", w.write(w.ana, s, "/questions", "q-1", "hello"), "")
		w.restart(r, text())
		got, err := w.pull(w.ana, s, "/questions", 0)
		w.code("pull", err, "")
		same(w, "saved", content(got), "hello")
		got, err = w.pull(w.ana, s, "/questions", 0)
		w.code("pull again", err, "")
		same(w, "saved once", content(got), "(none)")
	})
}

func TestReplacedRoot(t *testing.T) {
	each(t, "ROOT", func(w *world) {
		r, _ := w.serve(text())
		w.do("forget", testbed.Command{})
		w.startRoot()
		w.until("the service closes", func() bool { d, err := w.stranger().Describe(w.ctx, r.url); return err == nil && !d.Registered })
	})
}

var program = sync.OnceValues(func() (string, error) {
	dir, err := os.MkdirTemp("", "channel-program-")
	if err != nil {
		return "", err
	}
	path := filepath.Join(dir, "channel")
	return path, exec.Command("go", "build", "-o", path, "../cmd/channel").Run()
})

func (w *world) cli(home string, args ...string) *exec.Cmd {
	w.t.Helper()
	path, err := program()
	if err != nil {
		w.t.Fatalf("build: %v", err)
	}
	args = append([]string{"-home", home}, args...)
	if w.mcp {
		args = append([]string{"-mcp"}, args...)
	}
	return exec.CommandContext(w.ctx, path, args...)
}

func TestProgram(t *testing.T) {
	each(t, "register", func(w *world) {
		home := w.t.TempDir()
		register := func(id, name string) (string, error) {
			out, err := w.cli(home, "register", "-network", w.rootURL, "-id", id, "-name", name).CombinedOutput()
			return string(out), err
		}
		if out, err := register("dee", strings.Repeat("x", 101)); err == nil {
			w.t.Fatalf("a name that is too long was accepted: %s", out)
		}
		if out, err := register("ben", "Dee"); err == nil {
			w.t.Fatalf("a taken id was accepted: %s", out)
		}
		if out, err := register("dee", "Dee"); err != nil {
			w.t.Fatalf("a corrected registration failed: %s", out)
		}
	})
	each(t, "nothing to watch", func(w *world) {
		w.serve(dark())
		home := w.t.TempDir()
		if out, err := w.cli(home, "register", "-network", w.rootURL, "-id", "dee").CombinedOutput(); err != nil {
			w.t.Fatalf("%s", out)
		}
		out, err := w.cli(home, "watch", "-o", filepath.Join(home, "none.mp4"), "-for", "2s", "dark/window").CombinedOutput()
		if err == nil || !strings.Contains(string(out), "nothing arrived from dark/window within 2s") {
			w.t.Fatalf("a channel that never started: %v %s", err, out)
		}
	})
	if testing.Short() {
		return
	}
	each(t, "watch", func(w *world) {
		w.serve(cinema(t, false)) // restarts every 7 seconds or so
		home := w.t.TempDir()
		if out, err := w.cli(home, "register", "-network", w.rootURL, "-id", "dee").CombinedOutput(); err != nil {
			w.t.Fatalf("%s", out)
		}
		file := filepath.Join(home, "film.mp4")
		piped := make(chan error, 1)
		var said strings.Builder
		go func() {
			c := w.cli(home, "watch", "-o", "-", "-for", "14s", "cinema/film")
			c.Stderr = &said
			piped <- c.Run()
		}()
		if out, err := w.cli(home, "watch", "-o", file, "-for", "14s", "cinema/film").CombinedOutput(); err != nil {
			w.t.Fatalf("%s", out)
		}
		for _, name := range []string{file, filepath.Join(home, "film-2.mp4")} {
			if out, err := exec.Command("ffmpeg", "-v", "error", "-i", name, "-f", "null", "-").CombinedOutput(); err != nil || len(out) > 0 {
				w.t.Fatalf("%s: %v %s", name, err, out)
			}
		}
		if err := <-piped; err == nil || !strings.Contains(said.String(), "restarted") {
			w.t.Fatalf("standard output after a restart: %v %s", err, said.String())
		}
	})
}
