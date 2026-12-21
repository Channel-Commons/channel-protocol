package media

import (
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"sync/atomic"
	"testing"
)

func TestVideoAtAnAddress(t *testing.T) {
	dir := t.TempDir()
	if out, err := exec.Command("ffmpeg", "-loglevel", "error", "-f", "lavfi", "-i", "testsrc2=size=64x64:rate=10", "-f", "lavfi", "-i", "sine",
		"-t", "3", "-pix_fmt", "yuv420p", filepath.Join(dir, "a.mp4")).CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	var reached atomic.Bool
	other := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { reached.Store(true) }))
	defer other.Close()
	for name, text := range map[string]string{
		"list.m3u8": "#EXTM3U\n#EXT-X-TARGETDURATION:1\n#EXTINF:1,\n" + other.URL + "/a.ts\n#EXT-X-ENDLIST\n",
		"list.mp4":  "ffconcat version 1.0\nfile " + other.URL + "/a.mp4\n",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	server := httptest.NewServer(http.FileServer(http.Dir(dir)))
	defer server.Close()

	v, err := Examine(t.Context(), server.URL+"/a.mp4")
	if err != nil || v.Seconds < 2.9 || v.Width != 64 || !v.Sound {
		t.Fatalf("%+v %v", v, err)
	}
	dec, err := Decode(t.Context(), v, 2)
	if err != nil {
		t.Fatal(err)
	}
	defer dec.Close()
	n := 0
	for f := range dec.Frames {
		if n++; len(f.Picture) != pictureSize || len(f.Sound) != soundSize {
			t.Fatal("a frame has the wrong size")
		}
	}
	if n < Rate-3 || n > Rate+3 {
		t.Errorf("the last second has %d pictures", n)
	}
	for _, name := range []string{"/list.m3u8", "/list.mp4", "/missing.mp4"} {
		if v, err := Examine(t.Context(), server.URL+name); err == nil {
			t.Errorf("%s: %+v", name, v)
		}
	}
	if _, err := Examine(t.Context(), filepath.Join(dir, "a.mp4")); err == nil {
		t.Error("a file on this machine was read")
	}
	if reached.Load() {
		t.Error("a list made ffmpeg open another address")
	}
}
