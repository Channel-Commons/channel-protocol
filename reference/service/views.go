package service

import (
	_ "embed"
	"fmt"
	"net/http"
	"slices"

	"github.com/Channel-Commons/channel-protocol/reference/protocol"
	"github.com/Channel-Commons/channel-protocol/reference/rpc"
)

//go:embed player.html
var playerPage string

// View is a page that AI apps can show beside a result, as MCP Apps describes.
// It reaches the service only by asking the app to call the tools listed in
// Operations. A network puts its tool prefix into the page where it finds
// protocol.ToolPrefix.
type View struct {
	Name        string
	Description string // completes "An app that shows views adds ..."
	HTML        string
	Operations  []string // operations that the page may call
	PageOnly    []string // those of them that are of no use to a model
	Shows       []string // operations whose result the page shows
}

// record is how the service lists the view. Its lists are never null.
func (v View) record() protocol.View {
	return protocol.View{Name: v.Name, Description: v.Description, Operations: append([]string{}, v.Operations...),
		Shows: append([]string{}, v.Shows...), PageOnly: v.PageOnly}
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
	own := func(name string) bool { // standard operations need no right in the list
		return slices.ContainsFunc(ops, func(op *rpc.Op) bool { return op.Info.Name == name && op.Info.Right != "" })
	}
	for _, v := range s.views() {
		if !ownName.MatchString(v.Name) || seen[v.Name] {
			return fmt.Errorf("view %q needs a name of its own in lowercase letters, digits and underscores", v.Name)
		}
		if err := v.record().Check(v.HTML); err != nil {
			return fmt.Errorf("view %s: %w", v.Name, err)
		}
		seen[v.Name] = true
		for _, name := range slices.Concat(v.Operations, v.Shows) {
			if !own(name) {
				return fmt.Errorf("view %s names %s, which is not an operation that the service adds", v.Name, name)
			}
		}
		for _, name := range v.Shows {
			if shown[name] {
				return fmt.Errorf("two views show the result of %s", name)
			}
			shown[name] = true
		}
	}
	for _, v := range s.views() {
		for _, name := range v.PageOnly {
			if !slices.Contains(v.Operations, name) || shown[name] {
				return fmt.Errorf("view %s cannot keep %s for its page", v.Name, name)
			}
		}
	}
	return nil
}

// serveViews adds the views to the REST and MCP interfaces.
func (s *Service) serveViews(server *rpc.Server) {
	var list protocol.ViewList
	for _, v := range s.views() {
		list.Views = append(list.Views, v.record())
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
