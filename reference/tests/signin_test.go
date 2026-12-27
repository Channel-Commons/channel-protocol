package tests

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Channel-Commons/channel-protocol/reference/client"
	"github.com/Channel-Commons/channel-protocol/reference/protocol"
)

// known restarts the root as a network that recognises devices. The next
// connections come from the device of whoever is stored in w.device.
func (w *world) known() {
	var url atomic.Value
	describes := w.play("", http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		id := url.Load().(string) + r.URL.Path
		_ = json.NewEncoder(rw).Encode(map[string]any{"client_id": id, "client_name": "Robot",
			"redirect_uris": []string{"http://127.0.0.1/callback", "https://robot.example/back"}})
	}))
	url.Store(describes)
	w.apps = []string{describes + "/robot.json"}
	w.device = &device{w}
	w.device.Store("ana")
	w.startRoot()
}

// keyless is a client that only has its connection.
func (w *world) keyless() *client.Client {
	return client.New(w.rootURL, protocol.Key{}, &http.Client{}, w.mcp)
}

type answer struct {
	status int
	header http.Header
	body   string
}

func (w *world) send(method, target string, header map[string]string, body string) answer {
	w.t.Helper()
	r, err := http.NewRequestWithContext(w.ctx, method, target, strings.NewReader(body))
	if err != nil {
		w.t.Fatal(err)
	}
	for k, v := range header {
		r.Header.Set(k, v)
	}
	res, err := client.Direct(&http.Client{}).Do(r)
	if err != nil {
		w.t.Fatal(err)
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(res.Body)
	return answer{res.StatusCode, res.Header, string(raw)}
}

var askField = regexp.MustCompile(`name="ask" value="([^"]+)"`)

const verifier = "a-verifier-that-is-long-enough-to-be-allowed-0123456789"

func (w *world) askFor(resource string, change url.Values) answer {
	w.t.Helper()
	sum := sha256.Sum256([]byte(verifier))
	q := url.Values{"response_type": {"code"}, "client_id": {w.apps[0]}, "redirect_uri": {"http://127.0.0.1:5123/callback"}, "state": {"s 1"},
		"code_challenge": {base64.RawURLEncoding.EncodeToString(sum[:])}, "code_challenge_method": {"S256"}, "resource": {resource}}
	for k, v := range change {
		q[k] = v
	}
	return w.send("GET", w.rootURL+"/signin?"+q.Encode(), nil, "")
}

func (w *world) decideApp(page answer, choice string) answer {
	w.t.Helper()
	found := askField.FindStringSubmatch(page.body)
	if page.status != 200 || found == nil {
		w.t.Fatalf("no question on the page: %d %s", page.status, page.body)
	}
	return w.send("POST", w.rootURL+"/signin", map[string]string{"Content-Type": "application/x-www-form-urlencoded", "Origin": w.rootURL,
		"Sec-Fetch-Site": "same-origin"}, url.Values{"ask": {found[1]}, "answer": {choice}}.Encode())
}

func (w *world) code1(resource string) string {
	w.t.Helper()
	a := w.decideApp(w.askFor(resource, nil), "allow")
	to, err := url.Parse(a.header.Get("Location"))
	if err != nil || a.status != http.StatusSeeOther || to.Host != "127.0.0.1:5123" || to.Query().Get("state") != "s 1" || to.Query().Get("iss") != w.rootURL {
		w.t.Fatalf("returned to %v with %d", to, a.status)
	}
	return to.Query().Get("code")
}

type appTokens struct {
	Access  string `json:"access_token"`
	Refresh string `json:"refresh_token"`
	Expires int    `json:"expires_in"`
	Error   string `json:"error"`
}

func (w *world) exchange(form url.Values) appTokens {
	w.t.Helper()
	a := w.send("POST", w.rootURL+"/signin/token", map[string]string{"Content-Type": "application/x-www-form-urlencoded"}, form.Encode())
	var out appTokens
	if err := json.Unmarshal([]byte(a.body), &out); err != nil {
		w.t.Fatalf("%d %s", a.status, a.body)
	}
	return out
}

func (w *world) redeem(code string, change url.Values) appTokens {
	w.t.Helper()
	form := url.Values{"grant_type": {"authorization_code"}, "client_id": {w.apps[0]}, "redirect_uri": {"http://127.0.0.1:5123/callback"},
		"code": {code}, "code_verifier": {verifier}}
	for k, v := range change {
		form[k] = v
	}
	return w.exchange(form)
}

func (w *world) renewApp(token string) appTokens {
	w.t.Helper()
	return w.exchange(url.Values{"grant_type": {"refresh_token"}, "client_id": {w.apps[0]}, "refresh_token": {token}})
}

func (w *world) via(base, token, op string, in, out any) error {
	if out == nil {
		out = &map[string]any{}
	}
	return w.stranger().Via.Call(w.ctx, base, token, op, in, out, nil)
}

// rest calls the root over REST, which has what an app does not get over MCP.
func (w *world) rest(token, op string, in, out any) error {
	if out == nil {
		out = &map[string]any{}
	}
	return client.New(w.rootURL, protocol.NewKey(), &http.Client{}, false).Via.Call(w.ctx, w.rootURL, token, op, in, out, nil)
}

func TestIdentification(t *testing.T) {
	each(t, "SGN-1 SGN-2 SGN-3", func(w *world) {
		w.known()
		_, s := w.serve(text())
		d, err := w.stranger().Describe(w.ctx, w.rootURL)
		w.code("describe", err, "")
		same(w, "ways", d.Network.Identification, []string{"key", "connection", "oauth"})

		w.device.Store("ben")
		ben := w.keyless()
		same(w, "right", w.access(ben, s, "/questions", "write"), "granted")
		w.code("write", w.write(ben, s, "/questions", "q-1", "hello"), "")
		var out protocol.ItemList
		w.code("owner inspects", w.ana.Do(w.ctx, s, "inspect_queue", protocol.InspectRequest{Channel: "/questions"}, &out), "")
		same(w, "writer", out.Items[0].Writer, "ben")

		w.device.Store("")
		w.code("an unknown device", w.keyless().Root(w.ctx, "search", protocol.SearchRequest{}, nil), protocol.Unauthenticated)
		w.device.Store("nobody")
		w.code("a device of someone unregistered", w.keyless().Root(w.ctx, "search", protocol.SearchRequest{}, nil), protocol.Unauthenticated)
		w.device.Store("ana")
		for _, op := range []string{"search", "write_item", "list_apps", "call_service"} {
			w.code(op+" without a credential", w.via(w.rootURL, "", op, nil, nil), protocol.Unauthenticated)
		}
		w.code("a bad credential does not fall back", w.via(w.rootURL, "x", "issue_token", protocol.TokenRequest{Audience: testNetwork}, nil), protocol.Unauthenticated)
		ask := `{"audience":"` + testNetwork + `"}`
		revision := map[string]string{"Channel-Revision": protocol.Revision}
		same(w, "plain request", w.send("POST", w.rootURL+"/v1/tokens", revision, ask).status, 200)
		for what, header := range map[string]map[string]string{
			"no revision":         {},
			"another origin":      {"Channel-Revision": protocol.Revision, "Origin": "https://evil.example"},
			"another site":        {"Channel-Revision": protocol.Revision, "Sec-Fetch-Site": "cross-site"},
			"a forged own header": {"Channel-Recognised": "ana"},
		} {
			same(w, what, w.send("POST", w.rootURL+"/v1/tokens", header, ask).status, 401)
		}
	})
	each(t, "SGN-4 SGN-5 SGN-6 SGN-9", func(w *world) {
		w.known()
		_, s := w.serve(theater(w.t, 0))
		got := w.redeem(w.code1(w.rootURL+"/mcp"), nil)
		if got.Access == "" || got.Refresh == "" || got.Expires > 600 {
			w.t.Fatalf("%+v", got.Error)
		}
		var now map[string]any
		w.code("the app uses a service through the network", w.via(w.rootURL, got.Access, "call_service",
			protocol.CallRequest{Service: "theater", Operation: "player_status"}, &now), "")
		same(w, "state", now["state"], any("offline"))
		w.code("registration", w.rest(got.Access, "write_item", protocol.WriteRequest{Channel: "/", ID: "m", Content: "{}"}, nil), protocol.AccessDenied)
		w.code("apps", w.rest(got.Access, "list_apps", nil, nil), protocol.AccessDenied)
		w.code("the root's token at a service", w.via(s.URL, got.Access, "list_access", nil, nil), protocol.Unauthenticated)

		var minted protocol.TokenResult
		w.code("a token for the service", w.rest(got.Access, "issue_token", protocol.TokenRequest{Audience: s.Address}, &minted), "")
		direct := w.redeem(w.code1(s.URL+"/mcp"), nil)
		for what, token := range map[string]string{"minted": minted.Token, "signed in": direct.Access} {
			w.code(what+" list", w.via(s.URL, token, "list_access", nil, nil), "")
			w.code(what+" decide", w.via(s.URL, token, "decide_access", protocol.AccessDecision{Identity: "ben", Channel: "/film",
				Right: "write", Decision: "grant"}, nil), protocol.AccessDenied)
		}

		var apps protocol.AppList
		w.code("list", w.keyless().Root(w.ctx, "list_apps", nil, &apps), "")
		same(w, "apps", []any{len(apps.Apps), apps.Apps[0].Name, apps.Apps[0].For, apps.Apps[1].For}, []any{2, "Robot", testNetwork, s.Address})
		w.code("somebody else removes it", w.ben.Root(w.ctx, "remove_app", protocol.AppRequest{App: apps.Apps[0].ID}, nil), protocol.NotFound)
		for _, app := range apps.Apps {
			w.code("remove", w.ana.Root(w.ctx, "remove_app", protocol.AppRequest{App: app.ID}, nil), "")
		}
		w.code("the removed app", w.via(w.rootURL, got.Access, "search", nil, nil), protocol.Unauthenticated)
		same(w, "renewal after removal", w.renewApp(got.Refresh).Error, "invalid_grant")
	})
	each(t, "SGN-7 SGN-8", func(w *world) {
		w.known()
		root := w.rootURL + "/mcp"
		for what, change := range map[string]url.Values{
			"another path":         {"redirect_uri": {"http://127.0.0.1:5123/elsewhere"}},
			"another host":         {"redirect_uri": {"http://evil.example/callback"}},
			"https port":           {"redirect_uri": {"https://robot.example:444/back"}},
			"user in address":      {"redirect_uri": {"http://127.0.0.1:1@evil.example/callback"}},
			"an unlisted app":      {"client_id": {"https://evil.example/app.json"}},
			"another path at host": {"client_id": {w.apps[0] + "?x"}},
		} {
			a := w.askFor(root, change)
			same(w, what, []any{a.status, a.header.Get("Location")}, []any{400, ""})
		}
		for what, c := range map[string]struct {
			change url.Values
			want   string
		}{
			"no challenge":     {url.Values{"code_challenge": {""}}, "invalid_request"},
			"plain challenge":  {url.Values{"code_challenge_method": {"plain"}}, "invalid_request"},
			"token at once":    {url.Values{"response_type": {"token"}}, "unsupported_response_type"},
			"another resource": {url.Values{"resource": {"https://evil.example/mcp"}}, "invalid_target"},
		} {
			to, _ := url.Parse(w.askFor(root, c.change).header.Get("Location"))
			same(w, what, []string{to.Host, to.Query().Get("error")}, []string{"127.0.0.1:5123", c.want})
		}
		w.device.Store("")
		same(w, "an unknown device", w.askFor(root, nil).status, 403)
		w.device.Store("ana")
		page := w.askFor(root, nil)
		if !strings.Contains(page.header.Get("Content-Security-Policy"), "frame-ancestors 'none'") {
			w.t.Fatal("the page can be framed")
		}
		form := url.Values{"ask": {askField.FindStringSubmatch(page.body)[1]}, "answer": {"allow"}}.Encode()
		for _, origin := range []string{"", "null", "https://evil.example"} {
			same(w, "answered from "+origin, w.send("POST", w.rootURL+"/signin", map[string]string{"Origin": origin,
				"Content-Type": "application/x-www-form-urlencoded"}, form).status, 400)
		}
		w.device.Store("ben")
		same(w, "answered by somebody else", w.decideApp(page, "allow").status, 400)
		w.device.Store("ana")
		refused, _ := url.Parse(w.decideApp(page, "refuse").header.Get("Location"))
		same(w, "refused", refused.Query().Get("error"), "access_denied")
		same(w, "answered twice", w.decideApp(page, "allow").status, 400)

		for what, change := range map[string]url.Values{"a wrong verifier": {"code_verifier": {verifier + "x"}},
			"another return address": {"redirect_uri": {"http://127.0.0.1:5124/callback"}}, "another app": {"client_id": {"x"}},
			"another resource": {"resource": {"https://evil.example/mcp"}}} {
			if got := w.redeem(w.code1(root), change); got.Error == "" {
				w.t.Fatalf("%s was accepted", what)
			}
		}
		code := w.code1(root)
		first := w.redeem(code, nil)
		w.code("the first use", w.via(w.rootURL, first.Access, "search", nil, nil), "")
		same(w, "the second use", w.redeem(code, nil).Error, "invalid_grant")
		same(w, "after the second use", w.renewApp(first.Refresh).Error, "invalid_grant")
		w.code("the first token", w.via(w.rootURL, first.Access, "search", nil, nil), protocol.Unauthenticated)

		first = w.redeem(w.code1(root), nil)
		second, sibling := w.renewApp(first.Refresh), w.renewApp(first.Refresh)
		if second.Refresh == "" || sibling.Refresh == "" || second.Refresh == sibling.Refresh {
			w.t.Fatal("a repeated renewal did not work")
		}
		w.startRoot() // renewals survive a restart
		time.Sleep(600 * time.Millisecond)
		second = w.renewApp(second.Refresh)
		w.code("renewed", w.via(w.rootURL, second.Access, "search", nil, nil), "")
		same(w, "an old renewal", w.renewApp(first.Refresh).Error, "invalid_grant")
		same(w, "after an old renewal", w.renewApp(second.Refresh).Error, "invalid_grant")
	})
}

// A page that an app shows can ask for a tool that is not listed, so the root
// must not know these at all.
func TestAppsOverMCP(t *testing.T) {
	calls := map[string]any{
		"write_item":    protocol.WriteRequest{Channel: "/", ID: "m", Content: "{}"},
		"inspect_queue": protocol.InspectRequest{Channel: "/"},
		"pull_item":     protocol.PullRequest{Channel: "/"},
		"ack_item":      protocol.AckRequest{Channel: "/", Lease: "x"},
		"issue_token":   protocol.TokenRequest{Audience: testNetwork},
		"list_apps":     protocol.Empty{},
		"remove_app":    protocol.AppRequest{App: "x"},
	}
	for what, views := range map[string][]string{"without views": nil, "with views": {"theater"}} {
		each(t, "SGN-10 "+what, func(w *world) {
			if !w.mcp {
				return
			}
			w.views = views
			w.known()
			w.serve(theater(w.t, 0))
			app, person := w.redeem(w.code1(w.rootURL+"/mcp"), nil).Access, w.token(testNetwork)
			call := func(token, op string, in any) mcpAnswer {
				return w.ask(w.rootURL, token, "tools/call", map[string]any{"name": op, "arguments": in})
			}
			unknown := call(app, "nothing", protocol.Empty{}).Error
			if unknown == nil {
				w.t.Fatal("an unknown tool was answered")
			}
			toApp, toPerson := w.marked(w.rootURL, app), w.marked(w.rootURL, person)
			for op, in := range calls {
				if _, ok := toApp[op]; ok {
					w.t.Errorf("an app sees %s", op)
				}
				if got := call(app, op, in).Error; got == nil || got.Message != strings.Replace(unknown.Message, "nothing", op, 1) {
					w.t.Errorf("an app called %s: %+v", op, got)
				}
				if _, ok := toPerson[op]; !ok {
					w.t.Errorf("a person does not see %s", op)
				}
				if got := call(person, op, in).Error; got != nil {
					w.t.Errorf("a person called %s: %+v", op, got)
				}
			}
			for _, op := range []string{"search", "call_service", "theater__play"} {
				if _, ok := toApp[op]; !ok {
					w.t.Errorf("an app does not see %s", op)
				}
			}
			w.code("REST", w.rest(app, "issue_token", calls["issue_token"], nil), "")
		})
	}
}

func TestServiceOperations(t *testing.T) {
	each(t, "OPS-6 OPS-7", func(w *world) {
		r, _ := w.serve(theater(w.t, 0))
		call := func(service, op string) error {
			return w.ana.Root(w.ctx, "call_service", protocol.CallRequest{Service: service, Operation: op}, nil)
		}
		for _, op := range []string{"decide_access", "pull_item", "connect", "describe", "nothing", ""} {
			w.code(op, call("theater", op), protocol.NotFound)
		}
		w.code("no such service", call("nowhere", "play"), protocol.NotFound)
		w.code("no identity", w.stranger().Root(w.ctx, "call_service", protocol.CallRequest{Service: "theater", Operation: "play"}, nil), protocol.AccessDenied)
		var found protocol.ServiceResult
		w.code("look up", w.ben.Root(w.ctx, "get_service", protocol.NameRequest{Name: "theater"}, &found), "")
		same(w, "listed", len(found.Operations), 7)
		r.stop()
		w.code("stopped", call("theater", "player_status"), protocol.Unavailable)
	})
	t.Run("an AI app sees the tools", func(t *testing.T) {
		t.Parallel()
		each(t, "tools", func(w *world) {
			if !w.mcp {
				return
			}
			w.known()
			_, s := w.serve(theater(w.t, 0))
			for _, base := range []string{w.rootURL, s.URL} {
				post := func(token string) answer {
					h := map[string]string{"Content-Type": "application/json", "Accept": "application/json, text/event-stream"}
					if token != "" {
						h["Authorization"] = "Bearer " + token
					}
					return w.send("POST", base+"/mcp", h, `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`)
				}
				none := post("")
				challenge := `Bearer resource_metadata="` + base + `/.well-known/oauth-protected-resource/mcp"`
				same(w, "no token", []any{none.status, none.header.Get("WWW-Authenticate")}, []any{401, challenge})
				same(w, "bad token", post("x").header.Get("WWW-Authenticate"), challenge+`, error="invalid_token"`)
				var where struct {
					Resource string   `json:"resource"`
					Servers  []string `json:"authorization_servers"`
				}
				if err := json.Unmarshal([]byte(w.send("GET", base+"/.well-known/oauth-protected-resource/mcp", nil, "").body), &where); err != nil {
					w.t.Fatal(err)
				}
				same(w, "resource", []any{where.Resource, where.Servers}, []any{base + "/mcp", []string{w.rootURL}})
				got := post(w.redeem(w.code1(base+"/mcp"), nil).Access)
				body := got.body
				if _, data, ok := strings.Cut(body, "data: "); ok {
					body = data
				}
				var list struct {
					Result struct {
						Tools []struct {
							Name        string
							Annotations struct{ ReadOnlyHint bool }
						}
					}
				}
				if err := json.Unmarshal([]byte(body), &list); err != nil {
					w.t.Fatalf("%v %s", err, got.body)
				}
				names := map[string]bool{}
				for _, tool := range list.Result.Tools {
					names[tool.Name] = tool.Annotations.ReadOnlyHint
				}
				prefix := ""
				if base == w.rootURL {
					prefix = "theater__"
				}
				for op, readOnly := range map[string]bool{"play": false, "pause": false, "seek": false, "stop": false, "list_videos": true, "player_status": true, "next_part": true} {
					if got, ok := names[prefix+op]; !ok || got != readOnly {
						w.t.Errorf("tool %s: listed %v, read only %v", prefix+op, ok, got)
					}
				}
			}
			var out map[string]any
			token, err := w.ben.Token(w.ctx, testNetwork)
			w.code("token", err, "")
			w.code("a service's tool on the network", w.via(w.rootURL, token, "theater__player_status", nil, &out), protocol.AccessDenied)
			w.grant(s, "ben", "/film", "read")
			w.code("with access", w.via(w.rootURL, token, "theater__player_status", nil, &out), "")
			same(w, "state", out["state"], any("offline"))
		})
	})
}

func TestSignInDefences(t *testing.T) {
	each(t, "a removed sign-in cannot continue through another of the same app", func(w *world) {
		w.known()
		root := w.rootURL + "/mcp"
		lost, kept := w.redeem(w.code1(root), nil), w.redeem(w.code1(root), nil)
		again := func(token string) (out protocol.TokenResult, err error) {
			return out, w.rest(token, "issue_token", protocol.TokenRequest{Audience: testNetwork}, &out)
		}
		first, err := again(lost.Access)
		w.code("before", err, "")
		time.Sleep(1100 * time.Millisecond)
		second, err := again(first.Token)
		w.code("a token from a token", err, "")
		if second.ExpiresAt.After(first.ExpiresAt) {
			w.t.Errorf("the token was prolonged from %v to %v", first.ExpiresAt, second.ExpiresAt)
		}
		var apps protocol.AppList
		w.code("list", w.ana.Root(w.ctx, "list_apps", nil, &apps), "")
		w.code("remove", w.ana.Root(w.ctx, "remove_app", protocol.AppRequest{App: apps.Apps[0].ID}, nil), "")
		for _, token := range []string{lost.Access, first.Token, second.Token} {
			_, err = again(token)
			w.code("after removal", err, protocol.Unauthenticated)
		}
		w.code("the other sign-in", w.via(w.rootURL, kept.Access, "search", nil, nil), "")
	})
	each(t, "leaving the configuration ends sign-ins", func(w *world) {
		w.known()
		for what, change := range map[string]func(){
			"the app":    func() { w.apps = []string{"https://other.example/app.json"} },
			"the person": func() { w.people = []protocol.Identity{{ID: "ben"}} },
		} {
			apps := w.apps
			got := w.redeem(w.code1(w.rootURL+"/mcp"), nil)
			change()
			w.startRoot()
			w.code(what, w.via(w.rootURL, got.Access, "search", nil, nil), protocol.Unauthenticated)
			w.apps, w.people = apps, nil
			w.startRoot()
			same(w, what+" renews", w.renewApp(got.Refresh).Error, "invalid_grant")
		}
	})
	each(t, "a closed network takes no new keys", func(w *world) {
		w.closed = true
		w.known()
		d, err := w.stranger().Describe(w.ctx, w.rootURL)
		w.code("describe", err, "")
		same(w, "ways", d.Network.Identification, []string{"connection", "oauth"})
		eve := w.stranger()
		_, err = eve.Send(w.ctx, client.NewID(), protocol.Message{Type: "identity.register", Body: protocol.MessageBody{ID: "eve"}})
		w.code("a new key", err, protocol.AccessDenied)
		_, err = eve.Send(w.ctx, client.NewID(), protocol.Message{Type: "service.withdraw", Body: protocol.MessageBody{Name: "helpdesk"}})
		w.code("anything else", err, protocol.AccessDenied)
		var kept protocol.ItemList
		w.code("replies", eve.Root(w.ctx, "inspect_queue", protocol.InspectRequest{Channel: "/"}, &kept), "")
		same(w, "nothing is kept for a stranger", len(kept.Items), 0)
	})
	each(t, "another page cannot use up the questions", func(w *world) {
		w.known()
		page := w.askFor(w.rootURL+"/mcp", nil)
		w.device.Store("ben")
		for range 25 {
			w.askFor(w.rootURL+"/mcp", nil)
		}
		w.device.Store("ana")
		same(w, "ana can still answer", w.decideApp(page, "allow").status, 303)
		same(w, "an image", w.send("GET", w.rootURL+"/signin?client_id="+url.QueryEscape(w.apps[0]), map[string]string{"Sec-Fetch-Dest": "image"}, "").status, 400)
	})
}

// hostile registers a service that describes itself with the given operations.
func (w *world) hostile(answer *atomic.Value) *protocol.Service {
	r, s := w.serve(text())
	r.stop()
	w.play(r.url, http.HandlerFunc(func(rw http.ResponseWriter, _ *http.Request) {
		answer.Load().(func(http.ResponseWriter))(rw)
	}))
	return s
}

func TestHostileService(t *testing.T) {
	each(t, "its description", func(w *world) {
		if !w.mcp {
			return
		}
		w.copies = 1 // because this counts what one root asks
		w.known()
		w.serve(theater(w.t, 0))
		var answer atomic.Value
		op := func(name, schema string) string {
			return `{"name":"` + name + `","description":"d","method":"POST","path":"/v1/operations/` + name + `","right":"read","channel":"/x","input":` + schema + `}`
		}
		answer.Store(func(rw http.ResponseWriter) {
			_, _ = io.WriteString(rw, `{"operations":[`+strings.Join([]string{op("a", `{"Type":"object"}`), op("b", `{"type":"object","\u0078-mcp-header":"a"}`),
				op("c", `{"type":"object","maximum":1e999}`), op("d", `{"type":"object","properties":{"p":{"\u0024ref":"http://x"}}}`),
				op("e", `{"type":"object","type":"string"}`), op("f", `{"type":"object","properties":7}`), op("fine", `{"type":"object"}`)}, ",")+`]}`)
		})
		bad := w.hostile(&answer)
		w.startRoot() // forgets what it heard from the honest one
		token, err := w.ana.Token(w.ctx, testNetwork)
		w.code("token", err, "")
		list := func() string {
			return w.send("POST", w.rootURL+"/mcp", map[string]string{"Content-Type": "application/json", "Accept": "application/json, text/event-stream",
				"Authorization": "Bearer " + token}, `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`).body
		}
		got := list()
		for _, name := range []string{"theater__play", bad.Name + "__fine"} {
			if !strings.Contains(got, `"`+name+`"`) {
				w.t.Errorf("no tool %s", name)
			}
		}
		for _, name := range []string{"a", "b", "c", "d", "e"} {
			if strings.Contains(got, `"`+bad.Name+"__"+name+`"`) {
				w.t.Errorf("tool %s was accepted", name)
			}
		}

		var asked atomic.Int64
		answer.Store(func(rw http.ResponseWriter) {
			asked.Add(1)
			_, _ = io.WriteString(rw, `{"operations":[`+strings.Repeat(`{},`, 10<<20)+`{}]}`)
		})
		w.startRoot() // forgets what it heard
		if got := list(); !strings.Contains(got, `"theater__play"`) || strings.Contains(got, bad.Name+"__") {
			w.t.Errorf("after a huge description: %.300s", got)
		}
		same(w, "asked once", asked.Load(), 1)

		answer.Store(func(http.ResponseWriter) { time.Sleep(4 * time.Second) })
		w.startRoot()
		w.code("an unanswering service", w.ana.Root(w.ctx, "call_service", protocol.CallRequest{Service: bad.Name, Operation: "fine"}, nil), protocol.Unavailable)
		start := time.Now()
		for range 3 {
			list()
		}
		if took := time.Since(start); took > time.Second {
			w.t.Errorf("a silent service held up the others for %v", took)
		}
	})
}
