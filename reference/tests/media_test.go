package tests

import (
	"encoding/base64"
	"encoding/json"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/Channel-Commons/channel-protocol/reference/client"
	"github.com/Channel-Commons/channel-protocol/reference/media"
	"github.com/Channel-Commons/channel-protocol/reference/protocol"
	"github.com/Channel-Commons/channel-protocol/reference/service"
)

// clip makes one synthetic 6 second clip with picture and sound.
var clip = sync.OnceValues(func() (string, error) {
	dir, err := os.MkdirTemp("", "channel-clip-")
	if err != nil {
		return "", err
	}
	path := filepath.Join(dir, "clip.mp4")
	return path, exec.Command("ffmpeg", "-loglevel", "error", "-f", "lavfi", "-i", "testsrc2=size=160x90:rate=24", "-f", "lavfi", "-i", "sine=frequency=440",
		"-t", "6", "-c:v", "libx264", "-pix_fmt", "yuv420p", "-c:a", "aac", path).Run()
})

func TestMain(m *testing.M) {
	code := m.Run()
	if path, err := clip(); err == nil {
		os.RemoveAll(filepath.Dir(path))
	}
	if dir, _ := videos(); dir != "" {
		os.RemoveAll(dir)
	}
	if path, err := program(); err == nil {
		os.RemoveAll(filepath.Dir(path))
	}
	if dir := bed().dir; dir != "" { // a bed in this process
		os.RemoveAll(dir)
	}
	os.Exit(code)
}

func cinema(t *testing.T, loop bool) service.Config {
	path, err := clip()
	if err != nil {
		t.Fatalf("ffmpeg is needed for the media cases: %v", err)
	}
	broadcast := func(name, stream string) service.ChannelConfig {
		return service.ChannelConfig{Source: "clip", Access: service.Policy{Read: service.Open}, Channel: protocol.Channel{
			Name: name, Description: "Synthetic " + name, Path: "/" + name, Delivery: "broadcast", Stream: stream}}
	}
	return service.Config{Name: "cinema", Description: "Plays a clip", Owner: "ana",
		Sources: map[string]media.Config{"clip": {Input: path, Loop: loop, Length: 6,
			Captions: []media.Cue{{At: 1, Text: "one"}, {At: 3, Text: "three"}, {At: 5, Text: "five"}}}},
		Channels: []service.ChannelConfig{broadcast("film", "audiovideo"), broadcast("picture", "video"), broadcast("sound", "audio"),
			broadcast("captions", "text"),
			{Access: service.Policy{Read: service.Open}, Channel: protocol.Channel{Name: "clips", Description: "Queued clips", Path: "/clips",
				Delivery: "queue", Stream: "audiovideo", QueueMode: "remove"}}}}
}

func (w *world) connect(s *protocol.Service, channel, parts string) protocol.Connection {
	w.t.Helper()
	w.access(w.ben, s, channel, "read")
	var out protocol.Connection
	w.until(channel+" is playing", func() bool {
		return w.ben.Do(w.ctx, s, "connect", protocol.ConnectRequest{Channel: channel, Parts: parts}, &out) == nil
	})
	return out
}

type probe struct {
	Streams []struct {
		Type string `json:"codec_type"`
	} `json:"streams"`
	Format struct {
		Start string `json:"start_time"`
	} `json:"format"`
}

// record reads a stream for a while and has ffprobe examine it. ffmpeg must
// also decode it without complaint.
func (w *world) record(s *protocol.Service, url string, long time.Duration) (tracks []string, start float64) {
	w.t.Helper()
	res, err := w.ben.Open(w.ctx, s, url)
	w.code("open "+url, err, "")
	time.AfterFunc(long, func() { res.Body.Close() })
	raw, _ := io.ReadAll(res.Body)
	path := filepath.Join(w.t.TempDir(), "recording.mp4")
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		w.t.Fatal(err)
	}
	out, err := exec.Command("ffprobe", "-v", "error", "-of", "json", "-show_entries", "stream=codec_type:format=start_time", path).Output()
	var p probe
	if err != nil || json.Unmarshal(out, &p) != nil {
		w.t.Fatalf("ffprobe: %v on %d bytes", err, len(raw))
	}
	for _, stream := range p.Streams {
		tracks = append(tracks, stream.Type)
	}
	start, _ = strconv.ParseFloat(p.Format.Start, 64)
	if out, err := exec.Command("ffmpeg", "-v", "error", "-i", path, "-f", "null", "-").CombinedOutput(); err != nil || len(out) > 0 {
		w.t.Fatalf("decoding: %v %s", err, out)
	}
	return tracks, start
}

func TestMedia(t *testing.T) {
	if testing.Short() {
		t.Skip("media cases run in real time")
	}
	each(t, "MED-1 MED-2 MED-3", func(w *world) {
		_, s := w.serve(cinema(t, true))
		all := w.connect(s, "/film", "")
		same(w, "connection", []string{all.Transport, all.MediaType}, []string{"http-fmp4", "video/mp4"})
		tracks, early := w.record(s, all.URL, 3*time.Second)
		same(w, "everything", tracks, []string{"video", "audio"})
		for _, part := range []string{"video", "audio"} {
			c := w.connect(s, "/film", part)
			same(w, "parts", c.Parts, []string{part})
			tracks, _ := w.record(s, c.URL, 3*time.Second)
			same(w, "only "+part, tracks, []string{part})
		}
		w.code("a part it does not carry", w.ben.Do(w.ctx, s, "connect", protocol.ConnectRequest{Channel: "/film", Parts: "text"}, nil), protocol.InvalidRequest)
		if _, late := w.record(s, all.URL, 3*time.Second); late < early+6 {
			w.t.Fatalf("joined at %v, then at %v", early, late)
		}
	})
	each(t, "MED-4", func(w *world) {
		_, s := w.serve(cinema(t, true))
		picture, sound := w.connect(s, "/picture", ""), w.connect(s, "/sound", "")
		same(w, "timeline", sound.Timeline, picture.Timeline)
		w.access(w.ben, s, "/captions", "read")
		items, err := w.ben.Listen(w.ctx, s, protocol.ListenRequest{Channel: "/captions", MaxItems: 3, TimeoutSeconds: 20}, nil)
		w.code("captions", err, "")
		same(w, "captions", len(items), 3)
		for _, item := range items {
			same(w, "caption timeline", item.Timeline, picture.Timeline.ID)
			// The first two seconds of a source go out together, and their captions with them.
			due := picture.Timeline.Epoch.Add(max(2*time.Second, time.Duration(*item.MediaTime*float64(time.Second))))
			if off := item.WrittenAt.Sub(due); off < -50*time.Millisecond || off > 500*time.Millisecond {
				w.t.Fatalf("caption %q was sent %v from its time", item.Content, off)
			}
		}
		tracks, _ := w.record(s, picture.URL, 2*time.Second)
		same(w, "picture only", tracks, []string{"video"})
		tracks, _ = w.record(s, sound.URL, 2*time.Second)
		same(w, "sound only", tracks, []string{"audio"})
	})
	each(t, "MED-5", func(w *world) {
		_, s := w.serve(cinema(t, true))
		c := w.connect(s, "/film", "")
		res, err := w.ben.Open(w.ctx, s, c.URL)
		w.code("open", err, "")
		done := make(chan time.Time, 1)
		go func() { _, _ = io.Copy(io.Discard, res.Body); done <- time.Now() }()
		time.Sleep(2500 * time.Millisecond)
		w.decide(s, protocol.AccessDecision{Identity: "ben", Channel: "/film", Right: "read", Decision: "withdraw"})
		start := time.Now()
		if took := (<-done).Sub(start); took > 5*time.Second {
			w.t.Fatalf("the stream ended after %v", took)
		}
		_, err = w.ben.Open(w.ctx, s, c.URL)
		w.code("open again", err, protocol.AccessDenied)
	})
	each(t, "MED-6", func(w *world) {
		_, s := w.serve(cinema(t, false)) // the input ends after 6 seconds
		first := w.connect(s, "/film", "")
		connect := func() error {
			return w.ben.Do(w.ctx, s, "connect", protocol.ConnectRequest{Channel: "/film"}, nil)
		}
		w.until("the source has stopped", func() bool { return protocol.Code(connect()) == protocol.Unavailable })
		if again := w.connect(s, "/film", ""); again.Timeline.ID == first.Timeline.ID {
			w.t.Fatal("the timeline did not change")
		}
	})
	each(t, "MED-7 MED-8", func(w *world) {
		_, s := w.serve(cinema(t, true))
		path, _ := clip()
		raw, err := os.ReadFile(path)
		if err != nil {
			w.t.Fatal(err)
		}
		w.code("write", w.ana.Do(w.ctx, s, "write_item", protocol.WriteRequest{Channel: "/clips", ID: "c-1",
			ContentBase64: base64.StdEncoding.EncodeToString(raw), MediaType: "video/mp4"}, nil), "")
		w.access(w.ben, s, "/clips", "read")
		got, err := w.pull(w.ben, s, "/clips", 1)
		w.code("pull", err, "")
		res, err := w.ben.Open(w.ctx, s, got.Item.URL)
		w.code("download", err, "")
		_, _ = io.CopyN(io.Discard, res.Body, 1000)
		res.Body.Close() // broken off
		w.until("the lease ends", func() bool {
			got, err = w.pull(w.ben, s, "/clips", 30)
			return err == nil && got.Item != nil
		})
		same(w, "delivered again", got.Item.ID, "c-1")
		token, err := w.cal.Token(w.ctx, s.Address)
		w.code("token", err, "")
		_, err = client.Open(w.ctx, w.cal.HTTP, got.Item.URL, token)
		w.code("another identity uses the url", err, protocol.NotFound)

		res, err = w.ben.Open(w.ctx, s, got.Item.URL)
		w.code("download", err, "")
		whole, _ := io.ReadAll(res.Body)
		same(w, "downloaded bytes", len(whole), len(raw))
		began := time.Now()
		tracks, _ := w.record(s, got.Item.StreamURL, 20*time.Second)
		same(w, "streamed", tracks, []string{"video", "audio"})
		if took := time.Since(began); took < 4*time.Second {
			w.t.Fatalf("the stream was not paced: %v", took)
		}
		var left protocol.ItemList
		inspect := func() int {
			w.code("inspect", w.ben.Do(w.ctx, s, "inspect_queue", protocol.InspectRequest{Channel: "/clips"}, &left), "")
			return len(left.Items)
		}
		same(w, "still queued after both", inspect(), 1)
		w.code("ack", w.ack(w.ben, s, "/clips", got.Lease), "")
		same(w, "consumed", inspect(), 0)
	})
}
