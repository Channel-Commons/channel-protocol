package tests

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Channel-Commons/channel-protocol/reference/client"
	"github.com/Channel-Commons/channel-protocol/reference/media"
	"github.com/Channel-Commons/channel-protocol/reference/protocol"
	"github.com/Channel-Commons/channel-protocol/reference/service"
)

const prefixTag = `<meta name="channel-tool-prefix" content="">` // as the draft writes it

type uiMeta struct {
	ResourceURI string   `json:"resourceUri"`
	Visibility  []string `json:"visibility"`
}

type mcpAnswer struct {
	Error  *struct{ Message string }
	Result struct {
		Tools []struct {
			Name string
			Meta struct {
				UI *uiMeta `json:"ui"`
			} `json:"_meta"`
		}
		Resources []struct{ URI, MimeType string }
		Contents  []struct {
			URI, MimeType, Text string
			Meta                struct{ UI map[string]any } `json:"_meta"`
		}
		Content []struct{ Text string }
		// StructuredContent is what a tool answered.
		StructuredContent json.RawMessage
	}
}

// ask sends one MCP request, as an app would.
func (w *world) ask(base, token, method string, params any) mcpAnswer {
	w.t.Helper()
	body, err := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": 1, "method": method, "params": params})
	if err != nil {
		w.t.Fatal(err)
	}
	a := w.send("POST", base+"/mcp", map[string]string{"Content-Type": "application/json",
		"Accept": "application/json, text/event-stream", "Authorization": "Bearer " + token}, string(body))
	text := a.body
	if _, data, ok := strings.Cut(text, "data: "); ok {
		text = data
	}
	var out mcpAnswer
	if err := json.NewDecoder(strings.NewReader(text)).Decode(&out); err != nil {
		w.t.Fatalf("%s: %d %s", method, a.status, a.body)
	}
	return out
}

// marked returns what each listed tool says about views.
func (w *world) marked(base, token string) map[string]*uiMeta {
	w.t.Helper()
	out := map[string]*uiMeta{}
	for _, tool := range w.ask(base, token, "tools/list", nil).Result.Tools {
		out[tool.Name] = tool.Meta.UI
	}
	return out
}

func (w *world) token(audience string) string {
	w.t.Helper()
	token, err := w.ana.Token(w.ctx, audience)
	w.code("token", err, "")
	return token
}

// board is a service with an operation and a view of its own.
func board() service.Config {
	cfg := text()
	cfg.Operations = []service.Operation{service.Own("count", "/answers", protocol.Read, true, "Count the answers",
		func(context.Context, protocol.Empty) (map[string]int, error) {
			return map[string]int{"answers": 0}, nil
		})}
	cfg.Views = []service.View{{Name: "board", Description: "a board", HTML: "<!doctype html><title>Board</title>" + prefixTag,
		Operations: []string{"count"}, Shows: []string{"count"}}}
	return cfg
}

var (
	forModel = &uiMeta{Visibility: []string{"model"}}
	forBoth  = &uiMeta{Visibility: []string{"model", "app"}}
	forPage  = &uiMeta{Visibility: []string{"app"}}
)

func shows(uri string) *uiMeta {
	return &uiMeta{ResourceURI: uri, Visibility: []string{"model", "app"}}
}

func (w *world) marks(tools map[string]*uiMeta, want map[string]*uiMeta) {
	w.t.Helper()
	for name, ui := range want {
		got, listed := tools[name]
		if !listed || got == nil || got.ResourceURI != ui.ResourceURI || !slices.Equal(got.Visibility, ui.Visibility) {
			w.t.Errorf("tool %s: listed %v, views %+v, want %+v", name, listed, got, ui)
		}
	}
}

func TestViews(t *testing.T) {
	each(t, "VIE-1 VIE-2 a service offers its player", func(w *world) {
		if !w.mcp {
			return
		}
		_, s := w.serve(theater(w.t, 0))
		page := w.send("GET", s.URL+"/v1/views/player", nil, "")
		same(w, "page", []any{page.status, page.header.Get("Content-Type"), page.header.Get("Content-Security-Policy")},
			[]any{200, "text/html; charset=utf-8", "sandbox"})
		same(w, "places for a prefix", strings.Count(page.body, prefixTag), 1)
		var list protocol.ViewList
		if err := json.Unmarshal([]byte(w.send("GET", s.URL+"/v1/views", nil, "").body), &list); err != nil {
			w.t.Fatal(err)
		}
		same(w, "views", list.Views, []protocol.View{{Name: "player", Description: "controls for the player",
			Operations: []string{"list_videos", "player_status", "play", "pause", "seek", "stop", "next_part"},
			PageOnly:   []string{"next_part"}, Shows: []string{"player_status"}}})

		token := w.token(s.Address)
		w.marks(w.marked(s.URL, token), map[string]*uiMeta{"player_status": shows("ui://theater/player"),
			"play": forBoth, "list_videos": forBoth, "next_part": forPage, "decide_access": forModel, "publish": forModel})
		read := w.ask(s.URL, token, "resources/read", map[string]any{"uri": "ui://theater/player"}).Result.Contents
		if len(read) != 1 || read[0].MimeType != "text/html;profile=mcp-app" || read[0].Text != page.body {
			w.t.Errorf("read %d contents", len(read))
		}
	})

	each(t, "VIE-3 a network offers the views that it lists", func(w *world) {
		if !w.mcp {
			return
		}
		w.views = []string{"theater"}
		w.startRoot()
		token := w.token(testNetwork)
		// A page that an app still shows gains nothing while no view is offered.
		w.marks(w.marked(w.rootURL, token), map[string]*uiMeta{"search": forModel, "call_service": forModel})

		_, s := w.serve(theater(w.t, 0))
		w.serve(board())
		w.marks(w.marked(w.rootURL, token), map[string]*uiMeta{
			"theater__player_status": shows("ui://theater/player"), "theater__play": forBoth, "theater__seek": forBoth, "theater__next_part": forPage,
			"helpdesk__count": forModel, "search": forModel, "call_service": forModel, "request_access": forModel,
			"issue_token": forModel, "connect": forModel})
		listed := w.ask(w.rootURL, token, "resources/list", nil).Result.Resources
		if len(listed) != 1 || listed[0].URI != "ui://theater/player" {
			w.t.Errorf("listed %+v", listed)
		}
		read := w.ask(w.rootURL, token, "resources/read", map[string]any{"uri": "ui://theater/player"}).Result.Contents
		page := w.send("GET", s.URL+"/v1/views/player", nil, "").body
		if len(read) != 1 || read[0].Text != strings.Replace(page, prefixTag, `<meta name="channel-tool-prefix" content="theater__">`, 1) {
			w.t.Errorf("read %d contents", len(read))
		}
		for _, name := range []string{"csp", "permissions", "domain"} {
			if got, ok := read[0].Meta.UI[name]; ok {
				w.t.Errorf("the page has %s %v", name, got)
			}
		}
		if a := w.ask(w.rootURL, token, "resources/read", map[string]any{"uri": "ui://helpdesk/board"}); a.Error == nil {
			w.t.Error("an unlisted view was read")
		}
	})

	each(t, "VIE-5 without the list, a network says nothing about views", func(w *world) {
		if !w.mcp {
			return
		}
		w.serve(theater(w.t, 0))
		token := w.token(testNetwork)
		for name, ui := range w.marked(w.rootURL, token) {
			if ui != nil {
				w.t.Errorf("tool %s says %+v", name, ui)
			}
		}
		same(w, "views", len(w.ask(w.rootURL, token, "resources/list", nil).Result.Resources), 0)
	})

	t.Run("a view that could not be shown is refused", func(t *testing.T) {
		for what, view := range map[string]service.View{
			"unknown operation": {Name: "board", HTML: prefixTag, Description: "x", Operations: []string{"missing"}},
			"no page":           {Name: "board", Description: "x"},
			"too large":         {Name: "board", HTML: strings.Repeat("x", 256<<10+1), Description: "x"},
			"a name":            {Name: "Board!", HTML: "x", Description: "x"},
			"no description":    {Name: "board", HTML: "x"},
			"long description":  {Name: "board", HTML: "x", Description: strings.Repeat("x", 201)},
			"standard":          {Name: "board", HTML: prefixTag, Description: "x", Operations: []string{"decide_access"}},
			"no prefix":         {Name: "board", HTML: "x", Description: "x", Operations: []string{"count"}},
			"two prefixes":      {Name: "board", HTML: prefixTag + prefixTag, Description: "x", Operations: []string{"count"}},
			"not its own":       {Name: "board", HTML: "x", Description: "x", PageOnly: []string{"count"}},
			"shown and hidden":  {Name: "board", HTML: prefixTag, Description: "x", Operations: []string{"count"}, Shows: []string{"count"}, PageOnly: []string{"count"}},
		} {
			cfg := board()
			cfg.Views = []service.View{view}
			cfg.Network, cfg.URL, cfg.Dir, cfg.HTTP, cfg.Log = "http://127.0.0.1:1", "http://127.0.0.1:2", t.TempDir(), &http.Client{}, quiet()
			if _, err := service.New(cfg); err == nil {
				t.Errorf("%s was accepted", what)
			}
		}
		shown := service.View{Name: "a", HTML: "x", Description: "x", Shows: []string{"count"}}
		hidden := service.View{Name: "b", HTML: prefixTag, Description: "x", Operations: []string{"count"}, PageOnly: []string{"count"}}
		for _, views := range [][]service.View{{shown, hidden}, {hidden, shown}} {
			cfg := board()
			cfg.Views = views
			cfg.Network, cfg.URL, cfg.Dir, cfg.HTTP, cfg.Log = "http://127.0.0.1:1", "http://127.0.0.1:2", t.TempDir(), &http.Client{}, quiet()
			if _, err := service.New(cfg); err == nil {
				t.Errorf("%s then %s: an operation is both shown and kept for a page", views[0].Name, views[1].Name)
			}
		}
	})
}

// A network trusts nothing that a service says about its views.
func TestViewRules(t *testing.T) {
	each(t, "VIE-4 a service that goes away", func(w *world) {
		if !w.mcp {
			return
		}
		w.stale, w.views = time.Second, []string{"theater"}
		w.startRoot()
		r, _ := w.serve(theater(w.t, 0))
		token := w.token(testNetwork)
		if w.marked(w.rootURL, token)["theater__play"] == nil {
			w.t.Fatal("the view was not offered")
		}
		r.stop()
		var left map[string]*uiMeta
		w.until("the view is gone", func() bool {
			left = w.marked(w.rootURL, token)
			_, still := left["theater__play"]
			return !still
		})
		for name, ui := range left {
			w.marks(map[string]*uiMeta{name: ui}, map[string]*uiMeta{name: forModel})
		}
		same(w, "views", len(w.ask(w.rootURL, token, "resources/list", nil).Result.Resources), 0)
	})

	each(t, "VIE-6 a page's call has the rights of the person", func(w *world) {
		if !w.mcp {
			return
		}
		w.views = []string{"theater"}
		w.known()
		_, s := w.serve(theater(w.t, 0))
		w.grant(s, "ben", "/film", protocol.Read)
		app := func(who string) string {
			w.device.Store(who)
			defer w.device.Store("ana")
			return w.redeem(w.code1(w.rootURL+"/mcp"), nil).Access
		}
		ana, ben := app("ana"), app("ben")
		w.code("ana plays", w.via(w.rootURL, ana, "theater__play", map[string]any{"video": "Red.mp4"}, nil), "")
		w.code("ben stops", w.via(w.rootURL, ben, "theater__stop", nil, nil), protocol.AccessDenied)
		var now media.Status
		w.code("ben looks", w.via(w.rootURL, ben, "theater__player_status", nil, &now), "")
		same(w, "the film", now.Mode, media.Playing)
	})

	each(t, "VIE-7 VIE-8 mistakes", func(w *world) {
		if !w.mcp {
			return
		}
		w.serve(theater(w.t, 0))
		own := func(name string) string {
			return `{"name":"` + name + `","description":"d","method":"POST","path":"/v1/operations/` + name + `","right":"read","channel":"/answers","input":{"type":"object"}}`
		}
		view := func(name, description, operations, shows, only string) string {
			return fmt.Sprintf(`{"name":%q,"description":%q,"operations":[%s],"shows":[%s],"page_only":[%s]}`, name, description, operations, shows, only)
		}
		good := "<!doctype html>" + prefixTag
		r, bad := w.serve(text())
		r.stop()
		w.play(r.url, http.HandlerFunc(func(rw http.ResponseWriter, q *http.Request) {
			html := func(page string) {
				rw.Header().Set("Content-Type", "text/html; charset=utf-8")
				_, _ = rw.Write([]byte(page))
			}
			switch q.URL.Path {
			case "/.well-known/channel":
				rw.Header().Set("Content-Type", "application/json")
				_, _ = rw.Write([]byte(`{"operations":[` + own("count") + "," + own("clear") + "," + own("part") + `]}`))
			case "/v1/views":
				rw.Header().Set("Content-Type", "application/json")
				_, _ = rw.Write([]byte(`{"views":[` + strings.Join([]string{
					view("Bad!", "d", "", "", ""), view("long", strings.Repeat("d", 201), "", "", ""), view("silent", "", "", "", ""),
					view("moved", "d", "", "", ""), view("plain", "d", "", "", ""), view("huge", "d", "", "", ""), view("gone", "d", "", "", ""),
					view("latin", "d", "", "", ""), view("bare", "d", `"count"`, "", ""), view("twice", "d", `"count"`, "", ""),
					view("good", "a board", `"count","part","decide_access","missing"`, `"count","connect"`, `"part","count","clear"`),
					view("good", "again", `"clear"`, "", ""), view("other", "another board", `"count","part"`, `"count","clear"`, `"count"`),
				}, ",") + `]}`))
			case "/v1/views/moved":
				http.Redirect(rw, q, "/v1/views/good", http.StatusFound)
			case "/v1/views/plain":
				rw.Header().Set("Content-Type", "text/plain")
				_, _ = rw.Write([]byte(good))
			case "/v1/views/huge":
				html(strings.Repeat("x", 5<<20))
			case "/v1/views/gone":
				rw.WriteHeader(http.StatusNotFound)
			case "/v1/views/latin":
				html("<!doctype html>\xe9")
			case "/v1/views/bare":
				html("<!doctype html>")
			case "/v1/views/twice":
				html(prefixTag + prefixTag)
			case "/v1/operations/count":
				rw.Header().Set("Content-Type", "application/json")
				_, _ = rw.Write([]byte(`{"answers":7}`))
			default:
				html(good)
			}
		}))
		w.views = []string{bad.Name, "theater"}
		w.startRoot() // forgets what it heard from the honest one
		token, prefix := w.token(testNetwork), bad.Name+"__"
		var listed []string
		for _, r := range w.ask(w.rootURL, token, "resources/list", nil).Result.Resources {
			listed = append(listed, r.URI)
		}
		slices.Sort(listed)
		same(w, "views", listed, []string{"ui://helpdesk/good", "ui://helpdesk/other", "ui://theater/player"})
		w.marks(w.marked(w.rootURL, token), map[string]*uiMeta{
			prefix + "count": shows("ui://helpdesk/good"), prefix + "part": forPage,
			prefix + "clear": {ResourceURI: "ui://helpdesk/other", Visibility: []string{"model"}},
			"connect":        forModel, "call_service": forModel, "theater__play": forBoth})
		var out map[string]int
		w.code("its operations", w.via(w.rootURL, token, prefix+"count", nil, &out), "")
		same(w, "answers", out["answers"], 7)
	})

	each(t, "VIE-9 as much as every network takes", func(w *world) {
		if !w.mcp {
			return
		}
		cfg := board()
		cfg.Views = nil
		for i := range 4 {
			page := "<!doctype html>" + prefixTag
			cfg.Views = append(cfg.Views, service.View{Name: fmt.Sprintf("board_%d", i), Description: strings.Repeat("é", 200),
				HTML: page + strings.Repeat("x", 262144-len(page)), Operations: []string{"count"}})
		}
		_, s := w.serve(cfg)
		w.views = []string{s.Name}
		w.startRoot()
		token := w.token(testNetwork)
		same(w, "views", len(w.ask(w.rootURL, token, "resources/list", nil).Result.Resources), 4)
		for _, v := range cfg.Views {
			got := w.ask(w.rootURL, token, "resources/read", map[string]any{"uri": "ui://" + s.Name + "/" + v.Name}).Result.Contents
			if len(got) != 1 || got[0].Text != strings.Replace(v.HTML, prefixTag, `<meta name="channel-tool-prefix" content="helpdesk__">`, 1) {
				w.t.Errorf("%s is not whole", v.Name)
			}
		}
	})

	each(t, "VIE-10 an operation for the page is an operation", func(w *world) {
		cfg := theater(w.t, 0)
		cfg.Channels[0].Access.Read = service.Ask
		_, s := w.serve(cfg)
		w.views = []string{s.Name}
		w.startRoot()
		ask := func(through bool) error {
			if through {
				return w.ben.Root(w.ctx, "call_service", protocol.CallRequest{Service: s.Name, Operation: "next_part"}, nil)
			}
			return w.ben.Do(w.ctx, s, "next_part", nil, nil)
		}
		for _, through := range []bool{false, true} {
			w.code("without read", ask(through), protocol.AccessDenied)
		}
		w.grant(s, "ben", "/film", protocol.Read)
		for _, through := range []bool{false, true} {
			w.code("with read", ask(through), "")
		}
	})

	each(t, "a list without names is a list", func(w *world) {
		cfg := board()
		cfg.Views = []service.View{{Name: "still", Description: "a picture", HTML: "<!doctype html>"}}
		_, s := w.serve(cfg)
		same(w, "list", strings.TrimSpace(w.send("GET", s.URL+"/v1/views", nil, "").body),
			`{"views":[{"name":"still","description":"a picture","operations":[],"shows":[]}]}`)
		cfg = text()
		cfg.Name = "plain"
		_, s = w.serve(cfg)
		same(w, "no views", w.send("GET", s.URL+"/v1/views", nil, "").status, http.StatusNotFound)
	})
}

type part struct {
	Status   media.Status
	Timeline string
	Last     int
	Start    []byte
	Parts    [][]byte
}

// A page gets the picture by asking for it, part after part.
func TestNextPart(t *testing.T) {
	each(t, "a page follows the picture", func(w *world) {
		cfg := theater(w.t, 0)
		cfg.Channels[0].Access.Read = service.Ask
		_, s := w.serve(cfg)
		next := func(c *client.Client, in map[string]any) (out part, err error) {
			err = c.Root(w.ctx, "call_service", protocol.CallRequest{Service: s.Name, Operation: "next_part", Input: in}, &out)
			return
		}
		_, err := next(w.ben, map[string]any{})
		w.code("without read", err, protocol.AccessDenied)

		got, err := next(w.ana, map[string]any{})
		w.code("before a video is chosen", err, "")
		if got.Status.Mode != media.Stopped || len(got.Parts) != 0 {
			w.t.Errorf("before a video is chosen: %s, %d parts", got.Status.Mode, len(got.Parts))
		}

		w.must(s, "play", map[string]any{"video": "Red.mp4"})
		got, err = next(w.ana, map[string]any{})
		w.code("the beginning", err, "")
		if got.Status.Mode != media.Playing || len(got.Parts) == 0 || got.Timeline == "" ||
			!bytes.Contains(got.Start, []byte("avcC")) || !bytes.Contains(got.Start, []byte("mp4a")) || !bytes.HasPrefix(got.Parts[0][4:], []byte("moof")) {
			w.t.Fatalf("the beginning: %s, %d parts, %d bytes of start", got.Status.Mode, len(got.Parts), len(got.Start))
		}
		more, err := next(w.ana, map[string]any{"timeline": got.Timeline, "last": got.Last})
		w.code("what follows", err, "")
		if more.Start != nil || more.Timeline != got.Timeline || len(more.Parts) == 0 || more.Last != got.Last+len(more.Parts) {
			w.t.Errorf("what follows: %d parts, from %d to %d", len(more.Parts), got.Last, more.Last)
		}

		if w.mcp { // the picture is there once, and not where a model would read it
			w.views = []string{s.Name}
			w.startRoot()
			w.until("the network offers the page", func() bool {
				return w.marked(w.rootURL, w.token(testNetwork))["theater__next_part"] != nil
			})
			for _, at := range []struct{ base, token, tool string }{
				{w.rootURL, w.token(testNetwork), "theater__next_part"}, {s.URL, w.token(s.Address), "next_part"}} {
				a := w.ask(at.base, at.token, "tools/call", map[string]any{"name": at.tool, "arguments": map[string]any{}})
				var once part
				if err := json.Unmarshal(a.Result.StructuredContent, &once); err != nil || len(once.Parts) == 0 {
					w.t.Errorf("%s: no picture, %v", at.tool, err)
				}
				if len(a.Result.Content) != 1 || len(a.Result.Content[0].Text) > 100 {
					w.t.Errorf("%s repeats the picture as text", at.tool)
				}
			}
		}

		w.must(s, "stop", nil)
		w.until("the picture stops", func() bool {
			got, err := next(w.ana, map[string]any{"timeline": more.Timeline, "last": more.Last})
			return err == nil && got.Status.Mode == media.Stopped && len(got.Parts) == 0
		})
		// Asking does not wake a channel that someone stopped.
		if got, _ := next(w.ana, map[string]any{}); got.Status.State != protocol.Offline {
			w.t.Errorf("after stop: %s", got.Status.State)
		}
	})
}

// OPS-8 and OPS-9. The network passes a channel's content on, to those that the
// service gives it to, up to its own limit.
func TestContentThroughTheNetwork(t *testing.T) {
	each(t, "an operation answers with content", func(w *world) {
		type size struct {
			Size int `json:"size"`
		}
		cfg := text()
		cfg.Channels[1].Access.Read = service.Ask
		cfg.Operations = []service.Operation{service.Own("latest", "/answers", protocol.Read, true, "The latest answer",
			func(_ context.Context, in size) (map[string]string, error) {
				return map[string]string{"content": strings.Repeat("x", in.Size)}, nil
			})}
		_, s := w.serve(cfg)
		latest := func(c *client.Client, through bool, n int) (int, error) {
			var out struct{ Content string }
			in := map[string]any{"size": n}
			err := c.Do(w.ctx, s, "latest", in, &out)
			if through {
				out.Content = ""
				err = c.Root(w.ctx, "call_service", protocol.CallRequest{Service: s.Name, Operation: "latest", Input: in}, &out)
			}
			return len(out.Content), err
		}
		for _, through := range []bool{false, true} {
			_, err := latest(w.ben, through, 1000)
			w.code("before a grant", err, protocol.AccessDenied)
		}
		w.grant(s, "ben", "/answers", protocol.Read)
		for _, through := range []bool{false, true} {
			got, err := latest(w.ben, through, 1000)
			w.code("after a grant", err, "")
			same(w, "content", got, 1000)
		}
		got, err := latest(w.ben, false, 5<<20)
		w.code("a large answer, directly", err, "")
		same(w, "content", got, 5<<20)
		_, err = latest(w.ben, true, 5<<20)
		w.code("a large answer, through the network", err, protocol.Unavailable)
		got, err = latest(w.ben, true, 1000)
		w.code("the next one", err, "")
		same(w, "content", got, 1000)
	})
}
