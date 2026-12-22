package tests

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"io"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Channel-Commons/channel-protocol/reference/client"
	"github.com/Channel-Commons/channel-protocol/reference/media"
	"github.com/Channel-Commons/channel-protocol/reference/protocol"
	"github.com/Channel-Commons/channel-protocol/reference/service"
)

// videos makes two clips that a test can recognise. Brightness rises by 7 a
// second from 90, so it tells the position. The left half is grey, because
// converting a colour can change its brightness. The right half of the first
// clip is red, and it has a tone. The second is blue, has another shape and
// frame rate, and is silent.
var videos = sync.OnceValues(func() (string, error) {
	dir, err := os.MkdirTemp("", "channel-videos-")
	if err != nil {
		return "", err
	}
	clip := func(name, size, rate string, cb, cr int, sound ...string) error {
		args := append([]string{"-loglevel", "error", "-f", "lavfi", "-i", "color=size=" + size + ":rate=" + rate}, sound...)
		args = append(args, "-vf", fmt.Sprintf("format=yuv420p,geq=lum='90+7*T':cb='if(lt(X,W/2),128,%d)':cr='if(lt(X,W/2),128,%d)',setparams=colorspace=bt709:range=tv", cb, cr),
			"-t", "20", "-c:v", "libx264", "-pix_fmt", "yuv420p", "-color_range", "tv", "-colorspace", "bt709", "-c:a", "aac", filepath.Join(dir, name))
		out, err := exec.Command("ffmpeg", args...).CombinedOutput()
		if err != nil {
			return fmt.Errorf("%w: %s", err, out)
		}
		return nil
	}
	if err := clip("Red.mp4", "320x180", "25", 108, 160, "-f", "lavfi", "-i", "sine=frequency=440"); err != nil {
		return dir, err
	}
	if err := os.Mkdir(filepath.Join(dir, "more"), 0o700); err != nil {
		return dir, err
	}
	return dir, clip("more/Blue.mkv", "160x200", "30000/1001", 160, 108)
})

func theater(t *testing.T, idle int) service.Config {
	dir, err := videos()
	if err != nil {
		t.Fatalf("ffmpeg is needed for the media cases: %v", err)
	}
	return service.Config{Name: "theater", Description: "Plays what it is asked to", Owner: "ana",
		Sources: map[string]media.Config{"screen": {Folder: dir, IdleSeconds: idle}},
		Channels: []service.ChannelConfig{
			{Source: "screen", Channel: protocol.Channel{Name: "Film", Description: "The film", Path: "/film", Delivery: "broadcast", Stream: "audiovideo", OnWake: "resume"}},
			{Source: "screen", Access: service.Policy{Read: service.Open}, Channel: protocol.Channel{Name: "Status", Description: "What is playing",
				Path: "/status", Delivery: "broadcast", Stream: "text"}}}}
}

func (w *world) control(c *client.Client, s *protocol.Service, op string, in map[string]any) (media.Status, error) {
	var out media.Status
	if in == nil {
		in = map[string]any{}
	}
	if w.through {
		return out, c.Root(w.ctx, "call_service", protocol.CallRequest{Service: s.Name, Operation: op, Input: in}, &out)
	}
	return out, c.Do(w.ctx, s, op, in, &out)
}

// must alternates between asking the service and asking the network.
func (w *world) must(s *protocol.Service, op string, in map[string]any) media.Status {
	w.t.Helper()
	w.through = !w.through
	out, err := w.control(w.ana, s, op, in)
	w.code(op, err, "")
	return out
}

func (w *world) grant(s *protocol.Service, identity, channel, right string) {
	w.t.Helper()
	w.decide(s, protocol.AccessDecision{Identity: identity, Channel: channel, Right: right, Decision: "grant"})
}

func (w *world) film(c *client.Client, s *protocol.Service) (protocol.Connection, error) {
	var out protocol.Connection
	return out, c.Do(w.ctx, s, "connect", protocol.ConnectRequest{Channel: "/film"}, &out)
}

// taping records a stream in the background until it ends or cut is called.
type taping struct {
	res   io.Closer
	done  chan struct{}
	mu    sync.Mutex
	raw   bytes.Buffer
	first time.Time
}

func (w *world) tape(c *client.Client, s *protocol.Service, url string) *taping {
	w.t.Helper()
	res, err := c.Open(w.ctx, s, url)
	w.code("open", err, "")
	t := &taping{res: res.Body, done: make(chan struct{})}
	go func() {
		defer close(t.done)
		b := make([]byte, 1<<16)
		for {
			n, err := res.Body.Read(b)
			t.mu.Lock()
			if n > 0 && t.raw.Len() == 0 {
				t.first = time.Now()
			}
			t.raw.Write(b[:n])
			t.mu.Unlock()
			if err != nil {
				return
			}
		}
	}()
	return t
}

func (t *taping) size() int {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.raw.Len()
}

func (t *taping) cut() { t.res.Close(); <-t.done }

// scene is a stretch in which the same video plays or stands still.
type scene struct {
	video    string
	moving   bool
	from, to float64 // position in the video
	seconds  float64
	loud     bool
}

func (s scene) String() string {
	return fmt.Sprintf("%s moving=%v %.1f-%.1f %.1fs loud=%v", s.video, s.moving, s.from, s.to, s.seconds, s.loud)
}

// scenes decodes a recording and describes what a viewer saw and heard.
func (w *world) scenes(t *taping) []scene {
	w.t.Helper()
	path := filepath.Join(w.t.TempDir(), "tape.mp4")
	if err := os.WriteFile(path, t.raw.Bytes(), 0o600); err != nil {
		w.t.Fatal(err)
	}
	// Frames must follow each other without a gap or a step back.
	out, err := exec.Command("ffprobe", "-v", "error", "-select_streams", "v", "-show_entries", "packet=pts_time", "-of", "csv=p=0", path).Output()
	if err != nil {
		w.t.Fatal(err)
	}
	last := math.NaN()
	for line := range strings.Lines(string(out)) {
		var at float64
		if _, err := fmt.Sscan(strings.Trim(line, ",\n "), &at); err != nil {
			w.t.Fatal(err)
		}
		if step := at - last; step < 0.02 || step > 0.05 && at > 0.06 { // sound starts a little after the first picture
			w.t.Fatalf("a step of %v seconds at %v", step, at)
		}
		last = at
	}
	decode := func(args ...string) []byte {
		cmd := exec.Command("ffmpeg", append(append([]string{"-v", "error", "-i", path}, args...), "pipe:1")...)
		var complaints bytes.Buffer
		cmd.Stderr = &complaints
		raw, err := cmd.Output()
		if err != nil || complaints.Len() > 0 {
			w.t.Fatalf("decoding: %v %s", err, &complaints)
		}
		return raw
	}
	pictures := decode("-map", "0:v", "-vf", "crop=160:32,scale=4:2:flags=area", "-pix_fmt", "yuv420p", "-f", "rawvideo")
	sound := decode("-map", "0:a", "-ac", "1", "-ar", "24000", "-f", "s16le")
	const size = 4*2 + 2 + 2 // brightness, then two samples of each colour
	n := len(pictures) / size
	at := func(i int) (string, float64) {
		p := pictures[i*size:]
		video := "none"
		switch cb, cr := p[9], p[11]; {
		case cr > 136 && cb < 124:
			video = "red"
		case cb > 136 && cr < 124:
			video = "blue"
		}
		return video, (float64(p[0]) - 90) / 7
	}
	loud := func(i int) bool {
		sum, count := 0.0, 0
		for j := i * 1600; j+1 < min(len(sound), (i+1)*1600); j += 2 {
			v := float64(int16(binary.LittleEndian.Uint16(sound[j:])))
			sum += v * v
			count++
		}
		return count > 0 && math.Sqrt(sum/float64(count)) > 300
	}
	const step = 15 // compare pictures half a second apart
	var all []scene
	for i := 0; i+step < n; i += step {
		v0, p0 := at(i)
		v1, p1 := at(i + step)
		if v0 != v1 || p1 < p0-0.2 || p1 > p0+1 {
			continue // a change happened within this half second
		}
		s := scene{video: v0, moving: p1-p0 > 0.25, from: p0, to: p1, seconds: 0.5, loud: loud(i + step/2)}
		if k := len(all) - 1; k >= 0 && all[k].video == s.video && all[k].moving == s.moving && all[k].loud == s.loud && math.Abs(all[k].to-s.from) < 0.3 {
			all[k].to, all[k].seconds = s.to, all[k].seconds+0.5
		} else {
			all = append(all, s)
		}
	}
	return all
}

func near(a, b, off float64) bool { return math.Abs(a-b) <= off }

func TestMediaPlayer(t *testing.T) {
	if testing.Short() {
		t.Skip("media cases run in real time")
	}
	each(t, "OPS-1 OPS-3 OPS-4 OPS-5", func(w *world) {
		_, s := w.serve(theater(w.t, 0))
		d, err := w.stranger().Describe(w.ctx, s.URL)
		w.code("describe", err, "")
		added := map[string]string{}
		for _, op := range d.Operations {
			if op.Right != "" {
				added[op.Name] = fmt.Sprint(op.Channel, " ", op.Right, " ", *op.ReadOnly, " ", op.Method, " ", op.Path, " ", len(op.Input) > 0)
			}
		}
		same(w, "operations", added, map[string]string{
			"list_videos":   "/film read true POST /v1/operations/list_videos true",
			"player_status": "/film read true POST /v1/operations/player_status true",
			"play":          "/film write false POST /v1/operations/play true",
			"pause":         "/film write false POST /v1/operations/pause true",
			"seek":          "/film write false POST /v1/operations/seek true",
			"stop":          "/film write false POST /v1/operations/stop true",
			"next_part":     "/film read true POST /v1/operations/next_part true"})

		_, err = w.control(w.ben, s, "player_status", nil)
		w.code("status without access", err, protocol.AccessDenied)
		w.through = true
		_, err = w.control(w.ben, s, "player_status", nil)
		w.code("status without access, through the network", err, protocol.AccessDenied)
		w.grant(s, "ben", "/film", "read")
		now, err := w.control(w.ben, s, "player_status", nil)
		w.code("status", err, "")
		same(w, "status", now, media.Status{State: "offline", Mode: "stopped"})
		var list struct{ Videos []media.Video }
		w.code("list", w.ben.Do(w.ctx, s, "list_videos", nil, &list), "")
		same(w, "videos", len(list.Videos), 2)
		same(w, "red", list.Videos[0].Title+" "+list.Videos[0].Video, "Red Red.mp4")
		same(w, "blue", list.Videos[1].Title+" "+list.Videos[1].Video, "Blue more/Blue.mkv")
		same(w, "sound", []bool{list.Videos[0].Sound, list.Videos[1].Sound}, []bool{true, false})
		for _, w.through = range []bool{false, true} {
			for _, op := range []string{"play", "pause", "stop"} {
				_, err = w.control(w.ben, s, op, nil)
				w.code(op+" with read only", err, protocol.AccessDenied)
			}
			for what, in := range map[string]map[string]any{"nothing chosen": {}, "no such video": {"video": "Green"}, "a path out": {"video": "../Red.mp4"},
				"unknown field": {"video": "Red", "speed": 2}, "past the end": {"video": "Red", "position": 99}, "before the start": {"video": "Red", "position": -1}} {
				_, err = w.control(w.ana, s, "play", in)
				w.code(what, err, protocol.InvalidRequest)
			}
			_, err = w.control(w.ana, s, "seek", map[string]any{"position": 3})
			w.code("seek without a video", err, protocol.InvalidRequest)
		}
		now, _ = w.control(w.ben, s, "player_status", nil)
		same(w, "nothing changed", now, media.Status{State: "offline", Mode: "stopped"})
	})
	each(t, "OPS-2 STA-1 STA-2 STA-3 STA-4", func(w *world) {
		_, s := w.serve(theater(w.t, 0))
		w.grant(s, "ben", "/film", "read")
		c, err := w.film(w.ben, s)
		w.code("connect while stopped", err, "")
		same(w, "offline", []any{c.State, c.Timeline}, []any{"offline", nil})
		tape := w.tape(w.ben, s, c.URL)
		time.Sleep(500 * time.Millisecond)
		same(w, "bytes while offline", tape.size(), 0)

		pause := func(seconds float64) { time.Sleep(time.Duration(seconds * float64(time.Second))) }
		w.must(s, "play", map[string]any{"video": "red"})
		w.until("the picture arrives", func() bool { return tape.size() > 0 })
		c, err = w.film(w.ben, s)
		w.code("connect while playing", err, "")
		same(w, "live", c.State, "live")
		if c.Timeline == nil {
			w.t.Fatal("a live channel has no timeline")
		}
		pause(2)
		held := w.must(s, "pause", nil)
		same(w, "paused", []string{held.State, held.Mode, held.Video.Title}, []string{"live", "paused", "Red"})
		pause(2.5)
		w.must(s, "play", nil)
		pause(1.5)
		w.must(s, "seek", map[string]any{"position": 12})
		pause(2.5)
		w.must(s, "play", map[string]any{"video": "more/Blue.mkv", "position": 5})
		pause(2.5)
		w.must(s, "pause", nil)
		w.must(s, "seek", map[string]any{"position": 15}) // moves, but stays paused
		pause(2.5)
		w.must(s, "stop", nil)
		select {
		case <-tape.done:
		case <-time.After(5 * time.Second):
			w.t.Fatal("the stream did not end when the channel went offline")
		}
		got := w.scenes(tape)
		w.t.Log(got)
		want := []scene{{video: "red", moving: true, loud: true}, {video: "red", from: held.Position},
			{video: "red", moving: true, from: held.Position, loud: true}, {video: "red", moving: true, from: 12, loud: true},
			{video: "blue", moving: true, from: 5}, {video: "blue", from: 15}}
		i := 0
		for _, g := range got {
			if g.seconds < 1 {
				continue // around a change
			}
			if i == len(want) || g.video != want[i].video || g.moving != want[i].moving || g.loud != want[i].loud || !near(g.from, want[i].from, 0.8) {
				w.t.Fatalf("scene %d is %v, want %v", i, g, want[min(i, len(want)-1)])
			}
			i++
		}
		same(w, "scenes", i, len(want))
		c, err = w.film(w.ben, s)
		w.code("connect after stop", err, "")
		same(w, "offline again", c.State, "offline")
		again := w.tape(w.ben, s, c.URL)
		pause(0.5)
		same(w, "a viewer does not undo a stop", again.size(), 0)
		w.must(s, "play", nil)
		w.until("the waiting viewer sees it", func() bool { return again.size() > 0 })
		w.decide(s, protocol.AccessDecision{Identity: "ben", Channel: "/film", Right: "read", Decision: "withdraw"})
		<-again.done
	})
	each(t, "STA-5 STA-6", func(w *world) {
		r, s := w.serve(theater(w.t, 2))
		w.grant(s, "ben", "/film", "read")
		w.must(s, "play", map[string]any{"video": "Red", "position": 8})
		state := func() string { return w.must(s, "player_status", nil).State }
		w.until("it is live", func() bool { return state() == "live" })
		w.until("it goes offline without viewers", func() bool { return state() == "offline" })
		left := w.must(s, "player_status", nil)
		same(w, "mode while idle", left.Mode, "playing")
		_, err := w.film(w.cal, s)
		w.code("connect without access", err, protocol.AccessDenied)
		_, err = client.Open(w.ctx, w.cal.HTTP, s.URL+"/film", "")
		w.code("open without a credential", err, protocol.Unauthenticated)
		time.Sleep(300 * time.Millisecond)
		same(w, "still offline", state(), "offline")

		w.restart(r, theater(w.t, 2))
		after := w.must(s, "player_status", nil)
		same(w, "remembered", []any{after.State, after.Mode, after.Video.Title}, []any{"offline", "playing", "Red"})
		if !near(after.Position, left.Position, 0.2) {
			w.t.Fatalf("position %v became %v", left.Position, after.Position)
		}
		c, err := w.film(w.ben, s)
		w.code("connect with access", err, "")
		same(w, "woken", c.State, "live")
		tape := w.tape(w.ben, s, c.URL)
		time.Sleep(3500 * time.Millisecond) // longer than the idle time
		same(w, "live while watched", state(), "live")
		tape.cut()
		if got := w.scenes(tape); len(got) != 1 || !got[0].moving || !near(got[0].from, left.Position, 1) {
			w.t.Fatalf("woke with %v, left at %v", got, left.Position)
		}
	})
	each(t, "status is announced", func(w *world) {
		_, s := w.serve(theater(w.t, 0))
		w.access(w.ben, s, "/status", "read")
		heard := make(chan []protocol.Item)
		go func() {
			items, _ := w.ben.Listen(w.ctx, s, protocol.ListenRequest{Channel: "/status", MaxItems: 3, TimeoutSeconds: 20}, nil)
			heard <- items
		}()
		time.Sleep(300 * time.Millisecond)
		w.must(s, "play", map[string]any{"video": "Red", "position": 19})
		items := <-heard // playing, live, and held at the end
		same(w, "items", len(items), 3)
		last := items[2]
		same(w, "type", last.MediaType, "application/json")
		if !strings.Contains(last.Content, `"mode":"paused"`) || last.Timeline == "" || last.MediaTime == nil {
			w.t.Fatalf("at the end: %+v", last)
		}
		w.code("publish", w.ana.Do(w.ctx, s, "publish", protocol.PublishRequest{Channel: "/status", ID: "x", Content: "x"}, nil), protocol.InvalidRequest)
	})
}
