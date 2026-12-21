package client

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"

	"github.com/Channel-Commons/channel-protocol/reference/protocol"
)

// A service that knows only some revisions is asked again with one it knows.
func TestOlderServices(t *testing.T) {
	for _, c := range []struct {
		name  string
		knows []string
		ask   string // a revision the caller insists on
		want  []string
		code  string
	}{
		{"newest", protocol.Revisions, "", []string{protocol.Revision}, ""},
		{"older", protocol.Revisions[1:], "", protocol.Revisions[:2], ""},
		{"unknown", []string{"draft-2001-01-01"}, "", []string{protocol.Revision}, protocol.UnsupportedRevision},
		{"insisting", protocol.Revisions[1:], protocol.Revision, []string{protocol.Revision}, protocol.UnsupportedRevision},
	} {
		t.Run(c.name, func(t *testing.T) {
			var asked []string
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				revision := r.Header.Get("Channel-Revision")
				asked = append(asked, revision)
				if !slices.Contains(c.knows, revision) {
					w.WriteHeader(http.StatusBadRequest)
					_ = json.NewEncoder(w).Encode(protocol.ErrorBody{Error: &protocol.Error{Code: protocol.UnsupportedRevision, Supported: c.knows}})
					return
				}
				_ = json.NewEncoder(w).Encode(protocol.Description{Role: "service"})
			}))
			defer server.Close()
			ctx := context.Background()
			if c.ask != "" {
				ctx = WithRevision(ctx, c.ask)
			}
			check := func(what string, err error) {
				t.Helper()
				code := ""
				if err != nil {
					code = protocol.AsError(err).Code
				}
				if code != c.code || !slices.Equal(asked, c.want) {
					t.Errorf("%s: code %q after %v, want %q after %v", what, code, asked, c.code, c.want)
				}
				asked = nil
			}
			var d protocol.Description
			check("describe", (&REST{HTTP: server.Client()}).Call(ctx, server.URL, "", "describe", nil, &d, nil))
			res, err := Open(ctx, server.Client(), server.URL+"/film", "")
			if err == nil {
				res.Body.Close()
			}
			check("open", err)
		})
	}
}
