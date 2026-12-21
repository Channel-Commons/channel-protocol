package media

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"os/exec"
	"path"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Channel-Commons/channel-protocol/reference/protocol"
)

const maxVideos = 500

var extensions = []string{".mp4", ".m4v", ".mov", ".mkv", ".webm"}

// Video is a file in a library.
type Video struct {
	Video   string  `json:"video"` // path within the folder
	Title   string  `json:"title"`
	Seconds float64 `json:"seconds"`
	Width   int     `json:"width"`
	Height  int     `json:"height"`
	Sound   bool    `json:"sound"`
}

// Library reads videos from one folder. os.Root keeps every path inside it,
// including through links.
type Library struct {
	root *os.Root
	log  *slog.Logger
	mu   sync.Mutex
	seen map[string]known
}

type known struct {
	size  int64
	at    time.Time
	video *Video // nil if the file cannot be played
}

// OpenLibrary reads the videos in a folder.
func OpenLibrary(folder string, log *slog.Logger) (*Library, error) {
	root, err := os.OpenRoot(folder)
	return &Library{root: root, log: log, seen: map[string]known{}}, err
}

// List examines new and changed files and forgets removed ones.
func (l *Library) List(ctx context.Context) ([]Video, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := map[string]known{}
	out := []Video{}
	err := fs.WalkDir(l.root.FS(), ".", func(name string, e fs.DirEntry, err error) error {
		if err != nil || ctx.Err() != nil {
			return errors.Join(err, ctx.Err())
		}
		if name != "." && strings.HasPrefix(e.Name(), ".") {
			if e.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if !e.Type().IsRegular() || !slices.Contains(extensions, strings.ToLower(path.Ext(name))) {
			return nil
		}
		info, err := e.Info()
		if err != nil {
			return nil // removed meanwhile
		}
		k, ok := l.seen[name]
		if !ok || k.size != info.Size() || !k.at.Equal(info.ModTime()) {
			video, err := l.examine(ctx, name)
			if ctx.Err() != nil {
				return ctx.Err()
			}
			if err != nil {
				video = nil
			}
			k = known{info.Size(), info.ModTime(), video}
		}
		now[name] = k
		if k.video != nil {
			out = append(out, *k.video)
		}
		if len(now) >= maxVideos {
			return fs.SkipAll
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("reading the video folder: %w", err)
	}
	l.seen = now
	return out, nil
}

// Find accepts a path, or a title without regard to case.
func (l *Library) Find(ctx context.Context, want string) (*Video, error) {
	videos, err := l.List(ctx)
	if err != nil {
		return nil, err
	}
	var titled []Video
	for _, v := range videos {
		if v.Video == want {
			return &v, nil
		}
		if strings.EqualFold(v.Title, want) {
			titled = append(titled, v)
		}
	}
	if len(titled) != 1 {
		return nil, protocol.Errorf(protocol.InvalidRequest, "there is no video %q. list_videos shows what there is", want)
	}
	return &titled[0], nil
}

// open returns a regular file. The path cannot lead out of the folder.
func (l *Library) open(name string) (*os.File, error) {
	f, err := l.root.Open(name)
	if err != nil {
		return nil, err
	}
	if info, err := f.Stat(); err != nil || !info.Mode().IsRegular() {
		f.Close()
		return nil, errors.New("not a regular file")
	}
	return f, nil
}

// Files are passed to ffmpeg already open, and it may open nothing else, so
// neither a name nor a file's content can lead it elsewhere.
var openFile = []string{"-protocol_whitelist", "fd", "-fd", "3", "-i", "fd:"}

func (l *Library) examine(ctx context.Context, name string) (*Video, error) {
	f, err := l.open(name)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	return examine(ctx, name, input{openFile, f})
}

// input is where ffmpeg reads a video.
type input struct {
	args []string
	file *os.File // passed on as number 3, or nil
}

func examine(ctx context.Context, name string, in input) (*Video, error) {
	cmd := exec.CommandContext(ctx, "ffprobe", append([]string{"-v", "error", "-of", "json", "-show_entries",
		"stream=codec_type,width,height:stream_disposition=attached_pic:format=duration"}, in.args...)...)
	cmd.ExtraFiles = []*os.File{in.file}
	raw, err := cmd.Output()
	if err != nil {
		return nil, err
	}
	var found struct {
		Streams []struct {
			Type          string `json:"codec_type"`
			Width, Height int
			Disposition   struct {
				Cover int `json:"attached_pic"`
			}
		}
		Format struct{ Duration string }
	}
	if err := json.NewDecoder(bytes.NewReader(raw)).Decode(&found); err != nil {
		return nil, err
	}
	v := &Video{Video: name, Title: strings.TrimSuffix(path.Base(name), path.Ext(name))}
	v.Seconds, _ = strconv.ParseFloat(found.Format.Duration, 64)
	for _, s := range found.Streams {
		switch {
		case s.Type == "video" && s.Disposition.Cover == 0 && v.Width == 0:
			v.Width, v.Height = s.Width, s.Height
		case s.Type == "audio":
			v.Sound = true
		}
	}
	if v.Width == 0 || v.Seconds <= 0 {
		return nil, errors.New("no picture or no length")
	}
	return v, nil
}
