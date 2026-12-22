package service

import (
	_ "embed"
	"fmt"
	"net/http"
	"slices"

	"github.com/Channel-Commons/channel-protocol/reference/protocol"
	"github.com/Channel-Commons/channel-protocol/reference/rpc"
)

// maxView is the largest page that this network implementation passes on.
const maxView = 256 << 10

//go:embed player.html
var playerPage string

// View is a page that AI apps can show beside a result, as MCP Apps describes.
// It reaches the service only by asking the app to call the tools listed in
// Operations. A network puts its tool prefix into the page where it finds
// <meta name="channel-tool-prefix" content="">. Views are not part of the
// draft.
type View struct {
	Name        string
	Description string // completes "An app that shows views adds ..."
	HTML        string
	Operations  []string // operations that the page may call
	PageOnly    []string // those of them that are of no use to a model
	Shows       []string // operations whose result the page shows
}

// views returns the player's view and those of Config.Views.
func (s *Service) views() []View {
	var out []View
	if p, _ := s.player(); p != nil {
		out = append(out, View{Name: "player", Description: "controls for the player", HTML: playerPage,
			Operations: []string{"list_videos", "player_status", "play", "pause", "seek", "stop", nextPart},
			PageOnly:   []string{nextPart},
			Shows:      []string{"player_status"}})
	}
	return append(out, s.cfg.Views...)
}

// checkViews refuses a view that could not be shown as described.
func (s *Service) checkViews(ops []*rpc.Op) error {
	seen, shown := map[string]bool{}, map[string]bool{}
	has := func(name string) bool {
		return slices.ContainsFunc(ops, func(op *rpc.Op) bool { return op.Info.Name == name })
	}
	for _, v := range s.views() {
		if !ownName.MatchString(v.Name) || seen[v.Name] || v.HTML == "" || len(v.HTML) > maxView {
			return fmt.Errorf("view %q needs a name of its own and a page of at most %d bytes", v.Name, maxView)
		}
		seen[v.Name] = true
		for _, name := range slices.Concat(v.Operations, v.Shows) {
			if !has(name) {
				return fmt.Errorf("view %s names an unknown operation %s", v.Name, name)
			}
		}
		for _, name := range v.PageOnly {
			if !slices.Contains(v.Operations, name) || slices.Contains(v.Shows, name) {
				return fmt.Errorf("view %s cannot keep %s for its page", v.Name, name)
			}
		}
		for _, name := range v.Shows {
			if shown[name] {
				return fmt.Errorf("two views show the result of %s", name)
			}
			shown[name] = true
		}
	}
	return nil
}

// serveViews adds the views to the REST and MCP interfaces.
func (s *Service) serveViews(server *rpc.Server) {
	var list protocol.ViewList
	for _, v := range s.views() {
		list.Views = append(list.Views, protocol.View{Name: v.Name, Description: v.Description, Operations: v.Operations, PageOnly: v.PageOnly, Shows: v.Shows})
		server.Views = append(server.Views, &rpc.View{URI: "ui://" + s.cfg.Name + "/" + v.Name, Name: v.Name,
			Description: v.Description, HTML: v.HTML, Shows: v.Shows, Calls: v.Operations, PageOnly: v.PageOnly})
		server.Routes["GET /v1/views/"+v.Name] = func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			// Opened in a browser, the page must not act as this service's own.
			w.Header().Set("Content-Security-Policy", "sandbox")
			w.Header().Set("X-Content-Type-Options", "nosniff")
			w.Header().Set("Cache-Control", "no-store")
			_, _ = w.Write([]byte(v.HTML))
		}
	}
	if len(list.Views) > 0 {
		server.Guarded = true
		server.Routes["GET /v1/views"] = func(w http.ResponseWriter, _ *http.Request) { rpc.WriteJSON(w, http.StatusOK, list) }
	}
}
