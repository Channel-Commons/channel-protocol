package media

import (
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestLibraryStaysInItsFolder(t *testing.T) {
	outside, inside := t.TempDir(), t.TempDir()
	secret := filepath.Join(outside, "secret.mp4")
	if out, err := exec.Command("ffmpeg", "-loglevel", "error", "-f", "lavfi", "-i", "testsrc2=size=64x64:rate=10", "-t", "1",
		"-pix_fmt", "yuv420p", secret).CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	copied := func(name string) {
		t.Helper()
		raw, err := os.ReadFile(secret)
		check(err)
		check(os.WriteFile(filepath.Join(inside, name), raw, 0o600))
	}
	check(os.Mkdir(filepath.Join(inside, ".hidden"), 0o700))
	check(os.Mkdir(filepath.Join(inside, "sub"), 0o700))
	copied("good.mp4")
	copied("sub/good.mp4")
	copied(".hidden/a.mp4")
	copied(".b.mp4")
	copied("notes.txt")
	check(os.Symlink(secret, filepath.Join(inside, "link.mp4")))
	check(os.Symlink(outside, filepath.Join(inside, "folder")))
	check(os.WriteFile(filepath.Join(inside, "broken.mp4"), []byte("not a video"), 0o600))
	// A playlist would make ffmpeg open other files.
	check(os.WriteFile(filepath.Join(inside, "list.mp4"), []byte("ffconcat version 1.0\nfile "+secret+"\n"), 0o600))
	check(os.WriteFile(filepath.Join(inside, "hls.mp4"), []byte("#EXTM3U\n#EXT-X-TARGETDURATION:1\n#EXTINF:1,\nfile://"+secret+"\n#EXT-X-ENDLIST\n"), 0o600))

	l, err := OpenLibrary(inside, slog.New(slog.DiscardHandler))
	check(err)
	got, err := l.List(t.Context())
	check(err)
	if len(got) != 2 || got[0].Video != "good.mp4" || got[1].Video != "sub/good.mp4" {
		t.Fatalf("listed %+v", got)
	}
	for _, name := range []string{"../secret.mp4", secret, "link.mp4", "folder/secret.mp4", "sub", "sub/../../secret.mp4"} {
		if f, err := l.open(name); err == nil {
			f.Close()
			t.Errorf("opened %s", name)
		}
		if _, err := l.Find(t.Context(), name); err == nil {
			t.Errorf("found %s", name)
		}
	}
	if _, err := l.Find(t.Context(), "good"); err == nil {
		t.Error("a title that two videos share was accepted")
	}
	check(os.Remove(filepath.Join(inside, "good.mp4")))
	if v, err := l.Find(t.Context(), "Good"); err != nil || v.Video != "sub/good.mp4" {
		t.Errorf("found %v %v", v, err)
	}
}
