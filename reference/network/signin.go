package network

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/Channel-Commons/channel-protocol/reference/protocol"
	"github.com/Channel-Commons/channel-protocol/reference/rpc"
)

// Apps sign in with MCP authorization. The person decides on a page that the
// network serves, where they are recognised from the connection.

const (
	askLife   = 10 * time.Minute    // to decide
	codeLife  = time.Minute         // to collect the first token
	appUnused = 30 * 24 * time.Hour // until an app must ask again
	maxAsks   = 20                  // waiting for one person
)

// signIn is an app that a person has allowed.
type signIn struct {
	protocol.App
	Identity string `json:"identity"`
	// Renewals holds the hash of each renewal token and when it was used.
	Renewals map[string]time.Time `json:"renewals"`
}

// ask is an app's request while the person decides, and then its code.
type ask struct {
	Identity  string    `json:"identity"`
	Client    string    `json:"client"`
	Name      string    `json:"name"`
	Redirect  string    `json:"redirect"`
	State     string    `json:"state"`
	Challenge string    `json:"challenge"`
	Audience  string    `json:"audience"`
	Until     time.Time `json:"until"`
	App       string    `json:"app,omitempty"` // set once the code has been used
}

type clientInfo struct {
	ID        string   `json:"client_id"`
	Name      string   `json:"client_name"`
	Redirects []string `json:"redirect_uris"`
	until     time.Time
}

func hashed(secret string) string {
	sum := sha256.Sum256([]byte(secret))
	return hex.EncodeToString(sum[:])
}

func (n *Network) canSignIn() bool { return n.cfg.Identify != nil && len(n.cfg.Apps) > 0 }

// recognise asks the private network whose connection this is.
func (n *Network) recognise(r *http.Request) string {
	if n.cfg.Identify == nil {
		return ""
	}
	id, err := n.cfg.Identify(r.Context(), r.RemoteAddr)
	if err != nil {
		n.cfg.Log.Warn("connection not recognised", "error", err)
		return ""
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	if n.refresh() != nil || n.s.Value.Identities[id] == nil {
		return ""
	}
	return id
}

// ownPage reports whether a browser sent the request from a page of this site,
// or it does not come from a page at all.
func (n *Network) ownPage(r *http.Request) bool {
	origin, site := r.Header.Get("Origin"), r.Header.Get("Sec-Fetch-Site")
	return (origin == "" || origin == n.cfg.URL) && (site == "" || site == "same-origin" || site == "none")
}

const recognisedHeader = "Channel-Recognised"

// recognised passes on whose connection a request came from, for the one
// operation that accepts it. Channel-Revision must be present, because a page
// of another site cannot add it.
func (n *Network) recognised(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.Header.Del(recognisedHeader)
		if (r.URL.Path == "/v1/tokens" || r.URL.Path == "/mcp") && r.Header.Get("Authorization") == "" &&
			r.Header.Get("Channel-Revision") != "" && n.ownPage(r) {
			if id := n.recognise(r); id != "" {
				r.Header.Set(recognisedHeader, id)
			}
		}
		next.ServeHTTP(w, r)
	})
}

func (n *Network) recognisedCaller(h http.Header) (*rpc.Caller, error) {
	id := h.Get(recognisedHeader)
	if id == "" {
		return nil, protocol.Errorf(protocol.Unauthenticated, "a credential is needed, because this network does not recognise the connection")
	}
	return &rpc.Caller{Identity: id, Key: memberKey(id)}, nil
}

func (n *Network) signInRoutes() map[string]http.HandlerFunc {
	if !n.canSignIn() {
		return nil
	}
	resource := func(path string) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			rpc.WriteResource(w, n.cfg.Name, n.cfg.URL+path, n.cfg.URL)
		}
	}
	return map[string]http.HandlerFunc{
		"GET " + rpc.ResourcePath:          resource(""),
		"GET " + rpc.ResourcePath + "/mcp": resource("/mcp"),
		"GET /.well-known/oauth-authorization-server": func(w http.ResponseWriter, r *http.Request) {
			rpc.WriteJSON(w, http.StatusOK, map[string]any{
				"issuer": n.cfg.URL, "authorization_endpoint": n.cfg.URL + "/signin", "token_endpoint": n.cfg.URL + "/signin/token",
				"response_types_supported": []string{"code"}, "grant_types_supported": []string{"authorization_code", "refresh_token"},
				"code_challenge_methods_supported": []string{"S256"}, "token_endpoint_auth_methods_supported": []string{"none"},
				"client_id_metadata_document_supported": true, "authorization_response_iss_parameter_supported": true})
		},
		"GET /signin":        n.askPage,
		"POST /signin":       n.decided,
		"POST /signin/token": n.appToken,
	}
}

// client reads an app's own description. Only apps that the network's operator
// has listed are asked, so nobody can make the network fetch another URL.
func (n *Network) client(ctx context.Context, id string) (*clientInfo, error) {
	if !slices.Contains(n.cfg.Apps, id) {
		return nil, fmt.Errorf("the app %q is not on this network's list", id)
	}
	n.mu.Lock()
	known := n.clients[id]
	n.mu.Unlock()
	if known != nil && time.Now().Before(known.until) {
		return known, nil
	}
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	r, err := http.NewRequestWithContext(ctx, http.MethodGet, id, nil)
	if err != nil {
		return nil, err
	}
	res, err := n.web.Do(r)
	if err != nil {
		return nil, errors.New("the app's description could not be read")
	}
	defer res.Body.Close()
	var c clientInfo
	if res.StatusCode != http.StatusOK || json.NewDecoder(io.LimitReader(res.Body, 64<<10)).Decode(&c) != nil || c.ID != id ||
		protocol.CheckText("client_name", c.Name, 100, true) != nil {
		return nil, errors.New("the app's description is not valid")
	}
	c.until = time.Now().Add(time.Hour)
	n.mu.Lock()
	n.clients[id] = &c
	n.mu.Unlock()
	return &c, nil
}

// allows compares a return address with the app's own list. Only the port of
// an address on the person's own computer may differ (RFC 8252).
func (c *clientInfo) allows(redirect string) bool {
	if slices.Contains(c.Redirects, redirect) {
		return true
	}
	got, err := url.Parse(redirect)
	if err != nil || got.Scheme != "http" || got.User != nil || !slices.Contains([]string{"localhost", "127.0.0.1", "::1"}, got.Hostname()) {
		return false
	}
	return slices.ContainsFunc(c.Redirects, func(listed string) bool {
		want, err := url.Parse(listed)
		return err == nil && want.Scheme == got.Scheme && want.Hostname() == got.Hostname() && want.Path == got.Path &&
			want.RawQuery == got.RawQuery && got.Fragment == ""
	})
}

// audience turns the URL that an app uses into the address in its token.
func (n *Network) audience(resource string) (string, bool) {
	resource = strings.TrimSuffix(strings.TrimSuffix(resource, "/"), "/mcp")
	if resource == "" || resource == n.cfg.URL {
		return n.cfg.Address, true
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	for _, l := range n.s.Value.Services {
		if !l.Withdrawn && l.URL == resource {
			return l.Address, true
		}
	}
	return "", false
}

// back returns the person to the app.
func (n *Network) back(redirect, state string, add url.Values) string {
	u, _ := url.Parse(redirect)
	q := u.Query()
	for k, v := range add {
		q[k] = v
	}
	q.Set("iss", n.cfg.URL)
	if state != "" {
		q.Set("state", state)
	}
	u.RawQuery = q.Encode()
	return u.String()
}

func (n *Network) askPage(w http.ResponseWriter, r *http.Request) {
	if dest := r.Header.Get("Sec-Fetch-Dest"); dest != "" && dest != "document" { // an image or frame on another page
		n.page(w, http.StatusBadRequest, page{Title: "This page cannot be embedded"})
		return
	}
	q := r.URL.Query()
	c, err := n.client(r.Context(), q.Get("client_id"))
	if err == nil && !c.allows(q.Get("redirect_uri")) {
		err = errors.New("the app asked to return to an address that it has not listed")
	}
	if err != nil {
		n.page(w, http.StatusBadRequest, page{Title: "This app cannot sign in", Text: err.Error()})
		return
	}
	a := &ask{Client: c.ID, Name: c.Name, Redirect: q.Get("redirect_uri"), State: q.Get("state"), Challenge: q.Get("code_challenge")}
	refuse := func(code string) {
		http.Redirect(w, r, n.back(a.Redirect, a.State, url.Values{"error": {code}}), http.StatusFound)
	}
	switch {
	case q.Get("response_type") != "code":
		refuse("unsupported_response_type")
		return
	case q.Get("code_challenge_method") != "S256" || len(a.Challenge) != 43:
		refuse("invalid_request")
		return
	}
	var ok bool
	if a.Audience, ok = n.audience(q.Get("resource")); !ok {
		refuse("invalid_target")
		return
	}
	if a.Identity = n.recognise(r); a.Identity == "" {
		n.page(w, http.StatusForbidden, page{Title: "This device is not recognised",
			Text: "Open this page on a device that the network knows, or ask its operator to add this one."})
		return
	}
	a.Until = time.Now().Add(askLife)
	id := rand.Text()
	name := a.Identity
	if err := n.change(func() error {
		asks, waiting, oldest := n.s.Value.Asks, 0, ""
		for k, old := range asks {
			if time.Now().After(old.Until) {
				delete(asks, k)
			} else if old.Identity == a.Identity {
				waiting++
				if oldest == "" || old.Until.Before(asks[oldest].Until) {
					oldest = k
				}
			}
		}
		if waiting >= maxAsks {
			delete(asks, oldest)
		}
		asks[hashed(id)] = a
		if m := n.s.Value.Identities[a.Identity]; m != nil && m.DisplayName != "" {
			name = m.DisplayName
		}
		return n.save()
	}); err != nil {
		n.page(w, http.StatusServiceUnavailable, page{Title: "The network cannot do this now", Text: "Try again in a moment."})
		return
	}
	to, _ := url.Parse(a.Redirect)
	from, _ := url.Parse(a.Client)
	n.page(w, http.StatusOK, page{Title: "Allow " + a.Name + " to use this network as " + name + "?", Ask: id, App: a.Name, Network: n.cfg.Name,
		For: a.Audience, From: from.Host, To: to.Host, Return: to.Scheme + "://" + to.Host})
}

// decided handles the person's answer.
func (n *Network) decided(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 4096)
	id := r.PostFormValue("ask")
	identity := n.recognise(r)
	allowed, code := r.PostFormValue("answer") == "allow", rand.Text()
	var a *ask
	if err := n.change(func() error {
		found := n.s.Value.Asks[hashed(id)]
		if found == nil || found.Identity != identity || time.Now().After(found.Until) || r.Header.Get("Origin") != n.cfg.URL || !n.ownPage(r) {
			a = nil
			return nil
		}
		a = found
		delete(n.s.Value.Asks, hashed(id))
		if allowed {
			a.Until = time.Now().Add(codeLife)
			n.s.Value.Codes[hashed(code)] = a
		}
		return n.save()
	}); err != nil {
		n.page(w, http.StatusServiceUnavailable, page{Title: "The network cannot do this now", Text: "Try again in a moment."})
		return
	}
	if a == nil {
		n.page(w, http.StatusBadRequest, page{Title: "This request is no longer valid", Text: "Start again from the app."})
		return
	}
	if !allowed {
		http.Redirect(w, r, n.back(a.Redirect, a.State, url.Values{"error": {"access_denied"}}), http.StatusSeeOther)
		return
	}
	n.cfg.Log.Info("app allowed", "app", a.Name, "identity", a.Identity, "for", a.Audience)
	http.Redirect(w, r, n.back(a.Redirect, a.State, url.Values{"code": {code}}), http.StatusSeeOther)
}

// appToken exchanges a code or a renewal token for a token.
func (n *Network) appToken(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 16<<10)
	refuse := func(code string) { rpc.WriteJSON(w, http.StatusBadRequest, map[string]string{"error": code}) }
	if err := r.ParseForm(); err != nil {
		refuse("invalid_request")
		return
	}
	f := r.PostForm
	var asked string
	if f.Get("resource") != "" {
		var ok bool
		if asked, ok = n.audience(f.Get("resource")); !ok {
			refuse("invalid_target")
			return
		}
	}
	use := map[string]func(url.Values, string) *signIn{"authorization_code": n.redeem, "refresh_token": n.renew}[f.Get("grant_type")]
	if use == nil {
		refuse("unsupported_grant_type")
		return
	}
	next := rand.Text() + rand.Text()
	var t protocol.TokenResult
	var s *signIn
	if err := n.change(func() (err error) {
		if err := n.refresh(); err != nil {
			return err
		}
		apps, codes := len(n.s.Value.Apps), len(n.s.Value.Codes)
		if s = use(f, asked); s == nil {
			if len(n.s.Value.Apps) != apps || len(n.s.Value.Codes) != codes { // the refusal ended something
				return n.save()
			}
			return nil
		}
		s.Used = time.Now().UTC()
		s.Renewals[hashed(next)] = time.Time{}
		if err := n.save(); err != nil {
			return err
		}
		t, err = n.mint(&rpc.Caller{Identity: s.Identity, App: s.Name, SignIn: s.ID}, s.For, "")
		return err
	}); err != nil {
		rpc.WriteError(w, err)
		return
	}
	if s == nil {
		refuse("invalid_grant")
		return
	}
	rpc.WriteJSON(w, http.StatusOK, map[string]any{"access_token": t.Token, "token_type": "Bearer",
		"expires_in": int(time.Until(t.ExpiresAt).Seconds()), "refresh_token": next})
}

// redeem uses a code. Using it again also ends what it gave the first time.
// The lock must be held.
func (n *Network) redeem(f url.Values, asked string) *signIn {
	key := hashed(f.Get("code"))
	a := n.s.Value.Codes[key]
	if a == nil {
		return nil
	}
	if a.App != "" {
		n.cfg.Log.Warn("a code was used again, so the app's sign-in ended", "app", a.Name)
		delete(n.s.Value.Apps, a.App)
		delete(n.s.Value.Codes, key)
		return nil
	}
	sum := sha256.Sum256([]byte(f.Get("code_verifier")))
	proof := base64.RawURLEncoding.EncodeToString(sum[:])
	if time.Now().After(a.Until) || f.Get("client_id") != a.Client || f.Get("redirect_uri") != a.Redirect ||
		asked != "" && asked != a.Audience || subtle.ConstantTimeCompare([]byte(proof), []byte(a.Challenge)) != 1 {
		delete(n.s.Value.Codes, key)
		return nil
	}
	now := time.Now().UTC()
	for k, old := range n.s.Value.Codes {
		if now.After(old.Until.Add(time.Hour)) {
			delete(n.s.Value.Codes, k)
		}
	}
	for id, old := range n.s.Value.Apps {
		if now.Sub(old.Used) > appUnused {
			delete(n.s.Value.Apps, id)
		}
	}
	s := &signIn{Identity: a.Identity, Renewals: map[string]time.Time{},
		App: protocol.App{ID: strings.ToLower(rand.Text()[:12]), Name: a.Name, Client: a.Client, For: a.Audience, Allowed: now, Used: now}}
	a.App = s.ID
	n.s.Value.Apps[s.ID] = s
	return s
}

// renew replaces a renewal token. An app may repeat a request whose answer was
// lost, or renew from two processes at once. Later use of an old token means
// that someone copied it. The lock must be held.
func (n *Network) renew(f url.Values, asked string) *signIn {
	key := hashed(f.Get("refresh_token"))
	for id, s := range n.s.Value.Apps {
		used, ok := s.Renewals[key]
		if !ok {
			continue
		}
		now := time.Now().UTC()
		switch {
		case f.Get("client_id") != s.Client || asked != "" && asked != s.For:
			return nil
		case n.s.Value.Identities[s.Identity] == nil || now.Sub(s.Used) > appUnused:
			delete(n.s.Value.Apps, id)
			return nil
		case !used.IsZero() && now.Sub(used) > n.cfg.RenewAgain:
			n.cfg.Log.Warn("an old renewal token was used, so the app's sign-in ended", "app", s.Name, "identity", s.Identity)
			delete(n.s.Value.Apps, id)
			return nil
		}
		if used.IsZero() {
			s.Renewals[key] = now
		}
		for old, at := range s.Renewals {
			if !at.IsZero() && now.Sub(at) > appUnused {
				delete(s.Renewals, old)
			}
		}
		return s
	}
	return nil
}

func (n *Network) listApps(_ context.Context, c *rpc.Caller, _ protocol.Empty) (protocol.AppList, error) {
	out := protocol.AppList{Apps: []protocol.App{}}
	if err := needPerson(c); err != nil {
		return out, err
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	for _, s := range n.s.Value.Apps {
		if s.Identity == c.Identity {
			out.Apps = append(out.Apps, s.App)
		}
	}
	slices.SortFunc(out.Apps, func(a, b protocol.App) int { return a.Allowed.Compare(b.Allowed) })
	return out, nil
}

func (n *Network) removeApp(_ context.Context, c *rpc.Caller, in protocol.AppRequest) (protocol.AppList, error) {
	if err := needPerson(c); err != nil {
		return protocol.AppList{}, err
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	s := n.s.Value.Apps[in.App]
	if s == nil || s.Identity != c.Identity {
		return protocol.AppList{}, protocol.Errorf(protocol.NotFound, "you have not allowed an app %s", in.App)
	}
	delete(n.s.Value.Apps, in.App)
	n.cfg.Log.Info("app removed", "app", s.Name, "identity", s.Identity)
	return protocol.AppList{Apps: []protocol.App{s.App}}, n.save()
}

// needPerson refuses apps what only the person may do.
func needPerson(c *rpc.Caller) error {
	if c.App != "" {
		return protocol.Errorf(protocol.AccessDenied, "an app cannot do this. The person must")
	}
	return needIdentity(c)
}

type page struct {
	Title, Text, Ask, App, Network, For, From, To, Return string
}

var pages = template.Must(template.New("").Parse(`<!doctype html>
<html lang="en"><meta charset="utf-8"><meta name="viewport" content="width=device-width"><title>{{.Title}}</title>
<style>
:root{color-scheme:light dark}
body{font:16px/1.5 system-ui,sans-serif;max-width:34rem;margin:12vh auto;padding:0 1.25rem}
h1{font-size:1.4rem;line-height:1.3}
dl{display:grid;grid-template-columns:max-content 1fr;gap:.25rem 1rem}dt{opacity:.7}dd{margin:0;overflow-wrap:anywhere}
button{font:inherit;padding:.5rem 1.25rem;margin-right:.5rem;border-radius:.5rem;border:1px solid;cursor:pointer}
.yes{background:#1f5fd0;border-color:#1f5fd0;color:#fff}
</style>
<h1>{{.Title}}</h1>
{{if .Ask}}<p>It can find channels, watch and listen, and control what you can control. It cannot give other people access, register services or allow other apps.</p>
<dl><dt>Described at</dt><dd>{{.From}}</dd><dt>Returns to</dt><dd>{{.To}}</dd><dt>Can use</dt><dd>{{.For}}</dd></dl>
<form method="post" action="/signin"><input type="hidden" name="ask" value="{{.Ask}}">
<button class="yes" name="answer" value="allow">Allow</button><button name="answer" value="refuse">Refuse</button></form>
<p>Only allow this if you have just started it from {{.App}}.</p>{{else}}<p>{{.Text}}</p>{{end}}
</html>`))

func (n *Network) page(w http.ResponseWriter, status int, p page) {
	h := w.Header()
	h.Set("Content-Type", "text/html; charset=utf-8")
	h.Set("Cache-Control", "no-store")
	h.Set("Referrer-Policy", "same-origin") // no-referrer would hide the Origin of the answer
	h.Set("X-Frame-Options", "DENY")
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Content-Security-Policy", strings.TrimSpace("default-src 'none'; style-src 'unsafe-inline'; frame-ancestors 'none'; base-uri 'none'; form-action 'self' "+p.Return))
	w.WriteHeader(status)
	if err := pages.Execute(w, p); err != nil {
		n.cfg.Log.Warn("page not sent", "error", err)
	}
}
