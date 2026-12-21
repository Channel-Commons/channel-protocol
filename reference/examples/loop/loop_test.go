package main

import (
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Channel-Commons/channel-protocol/reference/media"
)

func TestLoopStartsAgainAndChanges(t *testing.T) {
	if testing.Short() {
		t.Skip("plays in real time")
	}
	dir := t.TempDir()
	for name, size := range map[string]string{"a.mp4": "64x64", "b.mp4": "96x64"} {
		if out, err := exec.Command("ffmpeg", "-loglevel", "error", "-f", "lavfi", "-i", "testsrc2=size="+size+":rate=10", "-f", "lavfi", "-i", "sine",
			"-t", "1", "-pix_fmt", "yuv420p", filepath.Join(dir, name)).CombinedOutput(); err != nil {
			t.Fatalf("%v %s", err, out)
		}
	}
	web := httptest.NewServer(http.FileServer(http.Dir(dir)))
	defer web.Close()

	l := NewLoop("loop", web.URL+"/a.mp4", 0, quiet())
	if err := l.Open(t.Context()); err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	// One second of video gives about 30 pictures. Count them over three
	// seconds: more than one round means it started again by itself.
	pictures := 0
	for end := time.Now().Add(3 * time.Second); time.Now().Before(end); time.Sleep(time.Second / media.Rate) {
		if f := l.Next(0, 1); f.Picture != nil {
			pictures++
		}
	}
	if pictures < 45 {
		t.Errorf("%d pictures in three seconds of a one-second video", pictures)
	}

	if _, err := l.Play(t.Context(), web.URL+"/missing.mp4"); err == nil {
		t.Error("a missing video was accepted")
	}
	if got := l.Now(); !strings.HasSuffix(got.Address, "/a.mp4") {
		t.Errorf("a refused address replaced the video: %+v", got)
	}
	if got, err := l.Play(t.Context(), web.URL+"/b.mp4"); err != nil || !strings.HasSuffix(got.Address, "/b.mp4") {
		t.Fatalf("%+v %v", got, err)
	}
	memory := l.Report().Memory.(Playing)
	again := NewLoop("loop", web.URL+"/a.mp4", 0, quiet())
	raw := []byte(`{"address":"` + memory.Address + `"}`)
	if err := again.Restore(raw); err != nil || again.Now().Address != memory.Address {
		t.Errorf("after a restart it plays %+v (%v)", again.Now(), err)
	}
}

func TestDescription(t *testing.T) {
	cfg, err := load("loop.json", quiet())
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.Operations) != 2 || cfg.Feeds[source] == nil {
		t.Errorf("%d operations, feed %v", len(cfg.Operations), cfg.Feeds[source])
	}
	bad := filepath.Join(t.TempDir(), "bad.json")
	raw, _ := os.ReadFile("loop.json")
	if err := os.WriteFile(bad, []byte(strings.Replace(string(raw), `"idle_seconds"`, `"idle_secs"`, 1)), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := load(bad, quiet()); err == nil || !strings.Contains(err.Error(), "idle_secs") {
		t.Errorf("a misspelt field gave %v", err)
	}
}

func quiet() *slog.Logger { return slog.New(slog.DiscardHandler) }
