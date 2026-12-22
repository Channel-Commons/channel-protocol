package tests

// Views are not part of the draft, so their cases are not in spec/conformance.

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/Channel-Commons/channel-protocol/reference/client"
	"github.com/Channel-Commons/channel-protocol/reference/media"
	"github.com/Channel-Commons/channel-protocol/reference/protocol"
	"github.com/Channel-Commons/channel-protocol/reference/service"
)

const prefixTag = `<meta name="channel-tool-prefix" content="">`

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
		Contents  []struct{ URI, MimeType, Text string }
		Content   []struct{ Text string }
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
	cfg.Views = []service.View{{Name: "board", Description: "a board", HTML: "<!doctype html><title>Board</title>",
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
	each(t, "a service offers its player", func(w *world) {
		if !w.mcp {
			return
		}
		_, s := w.serve(theater(w.t, 0))
		page := w.send("GET", s.URL+"/v1/views/player", nil, "")
		same(w, "page", []any{page.status, page.header.Get("Content-Type"), page.header.Get("Content-Security-Policy")},
			[]any{200, "text/html; charset=utf-8", "sandbox"})
		if !strings.Contains(page.body, prefixTag) {
			w.t.Error("the page has no place for a prefix")
		}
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

	each(t, "a network offers the views that it lists", func(w *world) {
		if !w.mcp {
			return
		}
		w.views = []string{"theater"}
		w.startRoot()
		token := w.token(testNetwork)
		// A page that an app still shows gains nothing while no view is offered.
		w.marks(w.marked(w.rootURL, token), map[string]*uiMeta{"search": forModel, "call_service": forModel})

		w.serve(theater(w.t, 0))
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
		if len(read) != 1 || !strings.Contains(read[0].Text, `<meta name="channel-tool-prefix" content="theater__">`) {
			w.t.Errorf("read %d contents", len(read))
		}
		if a := w.ask(w.rootURL, token, "resources/read", map[string]any{"uri": "ui://helpdesk/board"}); a.Error == nil {
			w.t.Error("an unlisted view was read")
		}
	})

	each(t, "without the list, a network says nothing about views", func(w *world) {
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

	each(t, "with views on, an app is refused what it is not shown", func(w *world) {
		if !w.mcp {
			return
		}
		w.views = []string{"theater"}
		w.known()
		app := w.redeem(w.code1(w.rootURL+"/mcp"), nil).Access
		params := map[string]any{"name": "issue_token", "arguments": map[string]any{"audience": testNetwork}}
		if a := w.ask(w.rootURL, app, "tools/call", params); a.Error == nil || !strings.Contains(a.Error.Message, "issue_token") {
			w.t.Errorf("an app called issue_token: %+v", a.Error)
		}
		// REST is as it was. A page cannot reach it.
		rest := w.send("POST", w.rootURL+"/v1/tokens", map[string]string{"Authorization": "Bearer " + app,
			"Content-Type": "application/json"}, `{"audience":"`+testNetwork+`"}`)
		same(w, "REST", rest.status, http.StatusOK)
		// Someone who is not an app keeps every tool.
		if a := w.ask(w.rootURL, w.token(testNetwork), "tools/call", params); a.Error != nil {
			w.t.Error(a.Error.Message)
		}
	})

	t.Run("a view that could not be shown is refused", func(t *testing.T) {
		for what, view := range map[string]service.View{
			"unknown operation": {Name: "board", HTML: "x", Operations: []string{"missing"}},
			"no page":           {Name: "board"},
			"too large":         {Name: "board", HTML: strings.Repeat("x", 256<<10+1)},
			"a name":            {Name: "Board!", HTML: "x"},
			"not its own":       {Name: "board", HTML: "x", PageOnly: []string{"count"}},
			"shown and hidden":  {Name: "board", HTML: "x", Operations: []string{"count"}, Shows: []string{"count"}, PageOnly: []string{"count"}},
		} {
			cfg := board()
			cfg.Views = []service.View{view}
			cfg.Network, cfg.URL, cfg.Dir, cfg.HTTP, cfg.Log = "http://127.0.0.1:1", "http://127.0.0.1:2", t.TempDir(), &http.Client{}, quiet()
			if _, err := service.New(cfg); err == nil {
				t.Errorf("%s was accepted", what)
			}
		}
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
