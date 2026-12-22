package tests

// Views are not part of the draft, so these cases are not in spec/conformance.

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"testing"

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
			Operations: []string{"list_videos", "player_status", "play", "pause", "seek", "stop"}, Shows: []string{"player_status"}}})

		token := w.token(s.Address)
		w.marks(w.marked(s.URL, token), map[string]*uiMeta{"player_status": shows("ui://theater/player"),
			"play": forBoth, "list_videos": forBoth, "decide_access": forModel, "publish": forModel})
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
			"theater__player_status": shows("ui://theater/player"), "theater__play": forBoth, "theater__seek": forBoth,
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
