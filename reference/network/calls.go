package network

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/Channel-Commons/channel-protocol/reference/protocol"
	"github.com/Channel-Commons/channel-protocol/reference/rpc"
)

const (
	offersLife = 10 * time.Second // how long a service's list of operations is reused
	retryAfter = 2 * time.Second  // after it did not answer
	maxOffers  = 40               // operations of one service
	maxAnswer  = 4 << 20          // bytes of one answer that the network passes on
	maxSchema  = 16 << 10
	maxViews   = 4         // views of one service
	maxView    = 256 << 10 // bytes of one view's page
)

// toolPrefix is where a view expects the prefix of its service's tools.
const toolPrefix = `<meta name="channel-tool-prefix" content="">`

// view is a page of a listed service, as the network last read it.
type view struct {
	protocol.View
	html string
}

var (
	operationName = regexp.MustCompile(`^[a-z][a-z0-9_]{0,39}$`)
	toolName      = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,64}$`)
)

// offers is what a service adds, as it last described it.
type offers struct {
	ops    []protocol.Operation
	views  []view
	err    error
	until  time.Time
	asking chan struct{} // closed when a request for the description ends
}

// added returns the operations that a service adds. Unless fresh is set, it
// waits for the service only the first time, and uses what it last heard after
// that. One slow service must not hold up the others.
func (n *Network) added(ctx context.Context, name string, fresh bool) ([]protocol.Operation, error) {
	n.mu.Lock()
	defer n.mu.Unlock()
	l := n.s.Services[name]
	if l == nil || l.Withdrawn {
		return nil, protocol.Errorf(protocol.NotFound, "no service %s", name)
	}
	o := n.offers[l.URL]
	if o == nil {
		o = &offers{}
		n.offers[l.URL] = o
	}
	if o.asking == nil && time.Now().After(o.until) {
		o.asking = make(chan struct{})
		go n.ask(name, l.URL, o)
	}
	if asking := o.asking; asking != nil && (fresh || o.ops == nil && o.err == nil) {
		n.mu.Unlock()
		select {
		case <-asking:
		case <-ctx.Done():
		}
		n.mu.Lock()
		if ctx.Err() != nil {
			return nil, protocol.Errorf(protocol.Unavailable, "%s has not answered yet", name)
		}
	}
	return o.ops, o.err
}

// ask reads a service's description. It does not end with the request that
// needed it, because others may wait for the same answer.
func (n *Network) ask(name, url string, o *offers) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	var d protocol.Description
	err := n.via.Call(ctx, url, "", "describe", nil, &d, nil)
	var ops []protocol.Operation
	var views []view
	if err == nil {
		ops = usable(d.Operations)
		if slices.Contains(n.cfg.Views, name) {
			views = n.readViews(ctx, name, url, ops)
		}
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	if err == nil {
		o.ops, o.views, o.err, o.until = ops, views, nil, time.Now().Add(offersLife)
	} else {
		n.cfg.Log.Warn("operations not read", "service", name, "error", err)
		o.until = time.Now().Add(retryAfter)
		if o.ops == nil {
			o.err = protocol.Errorf(protocol.Unavailable, "%s cannot be used now", name)
		}
	}
	close(o.asking)
	o.asking = nil
}

// readViews reads the pages of a service whose views the operator listed. Like
// its operations, what the service says about them is not trusted.
func (n *Network) readViews(ctx context.Context, service, url string, ops []protocol.Operation) []view {
	unknown := func(name string) bool {
		return !slices.ContainsFunc(ops, func(op protocol.Operation) bool { return op.Name == name })
	}
	raw, err := n.read(ctx, url+"/v1/views", "application/json")
	var list protocol.ViewList
	if err == nil {
		err = json.Unmarshal(raw, &list)
	}
	if err != nil {
		n.cfg.Log.Warn("views not read", "service", service, "error", err)
		return nil
	}
	var out []view
	for _, v := range list.Views {
		if len(out) == maxViews {
			break
		}
		if !operationName.MatchString(v.Name) || protocol.CheckText("description", v.Description, 200, true) != nil ||
			slices.ContainsFunc(out, func(other view) bool { return other.Name == v.Name }) {
			continue
		}
		v.Operations, v.Shows = slices.DeleteFunc(v.Operations, unknown), slices.DeleteFunc(v.Shows, unknown)
		v.PageOnly = slices.DeleteFunc(v.PageOnly, func(name string) bool {
			return !slices.Contains(v.Operations, name) || slices.Contains(v.Shows, name)
		})
		page, err := n.read(ctx, url+"/v1/views/"+v.Name, "text/html")
		if err != nil {
			n.cfg.Log.Warn("view not read", "service", service, "view", v.Name, "error", err)
			continue
		}
		out = append(out, view{v, string(page)})
	}
	return out
}

// read gets a small document of one kind from a service.
func (n *Network) read(ctx context.Context, url, kind string) ([]byte, error) {
	r, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	got, err := n.via.HTTP.Do(r)
	if err != nil {
		return nil, err
	}
	defer got.Body.Close()
	if is, _, _ := mime.ParseMediaType(got.Header.Get("Content-Type")); got.StatusCode != http.StatusOK || is != kind {
		return nil, fmt.Errorf("the service answered %d with %q", got.StatusCode, is)
	}
	raw, err := io.ReadAll(io.LimitReader(got.Body, maxView+1))
	if err == nil && (len(raw) > maxView || !utf8.Valid(raw)) {
		err = errors.New("the document is too large or is not text")
	}
	return raw, err
}

// shown returns the views read with a service's operations.
func (n *Network) shown(service string) []view {
	n.mu.Lock()
	defer n.mu.Unlock()
	if l := n.s.Services[service]; l != nil && !l.Withdrawn && n.offers[l.URL] != nil {
		return n.offers[l.URL].views
	}
	return nil
}

// usable keeps the operations that follow the draft. The list comes from the
// service, so nothing in it is trusted.
func usable(all []protocol.Operation) []protocol.Operation {
	out := []protocol.Operation{}
	for _, op := range all {
		if op.Right == "" || !operationName.MatchString(op.Name) || op.Method != http.MethodPost || op.Path != "/v1/operations/"+op.Name ||
			protocol.CheckText("description", op.Description, 500, true) != nil || len(op.Input) > maxSchema {
			continue
		}
		// Check and pass on the decoded schema. The text can be read in more than one way.
		var schema map[string]any
		if json.Unmarshal(op.Input, &schema) != nil || schema["type"] != "object" || !plain(schema) {
			continue
		}
		var err error
		if op.Input, err = json.Marshal(schema); err != nil {
			continue
		}
		if out = append(out, op); len(out) == maxOffers {
			break
		}
	}
	return out
}

// plain reports whether a schema refers to nothing and sets no MCP extension.
func plain(value any) bool {
	switch v := value.(type) {
	case map[string]any:
		for key, inner := range v {
			if key == "$ref" || key == "$dynamicRef" || strings.HasPrefix(strings.ToLower(key), "x-mcp") || !plain(inner) {
				return false
			}
		}
	case []any:
		return !slices.ContainsFunc(v, func(inner any) bool { return !plain(inner) })
	}
	return true
}

func (n *Network) callService(ctx context.Context, c *rpc.Caller, in protocol.CallRequest) (json.RawMessage, error) {
	if err := needIdentity(c); err != nil {
		return nil, err
	}
	if in.Input == nil {
		in.Input = map[string]any{}
	}
	raw, err := json.Marshal(in.Input)
	if err != nil {
		return nil, err
	}
	return n.pass(ctx, c, in.Service, in.Operation, raw)
}

// pass hands one of a service's own operations on for the caller.
func (n *Network) pass(ctx context.Context, c *rpc.Caller, service, operation string, in json.RawMessage) (json.RawMessage, error) {
	var ops []protocol.Operation
	i := -1
	for _, fresh := range []bool{false, true} { // the service may have changed or come back
		var err error
		ops, err = n.added(ctx, service, fresh)
		if err != nil && fresh {
			return nil, err
		}
		if i = slices.IndexFunc(ops, func(op protocol.Operation) bool { return op.Name == operation }); i >= 0 {
			break
		}
	}
	if i < 0 {
		return nil, protocol.Errorf(protocol.NotFound, "%s does not add an operation %s", service, operation)
	}
	if len(bytes.TrimSpace(in)) == 0 {
		in = json.RawMessage("{}")
	}
	var out json.RawMessage
	err := n.forward(ctx, c, service, func(ctx context.Context, url, token string) error {
		return n.via.Use(ctx, url, token, ops[i], in, &out)
	})
	if err == nil && !bytes.HasPrefix(bytes.TrimSpace(out), []byte("{")) {
		err = protocol.Errorf(protocol.Unavailable, "%s gave a result that is not an object", service)
	}
	return out, err
}

// notForApps are operations of the root that an app is not shown.
var notForApps = []string{"write_item", "inspect_queue", "pull_item", "ack_item", "issue_token", "list_apps", "remove_app"}

// tools shows an MCP client the operations of every service that is online,
// and the views of those that the operator listed. An app does not see what it
// may not use.
func (n *Network) tools(ctx context.Context, h http.Header, all []*rpc.Op) ([]*rpc.Op, []*rpc.View) {
	bearer, _ := strings.CutPrefix(h.Get("Authorization"), "Bearer ")
	c, err := n.authenticate(bearer)
	if err != nil || c.Identity == "" {
		return all, nil
	}
	out := slices.Clone(all)
	switch {
	case c.App == "":
	case len(n.cfg.Views) > 0:
		// A page may ask for a tool by name, listed or not. With views on, an
		// app's MCP connection has none of these at all.
		out = slices.DeleteFunc(out, func(op *rpc.Op) bool { return slices.Contains(notForApps, op.Info.Name) })
	default:
		for i, op := range out {
			if slices.Contains(notForApps, op.Info.Name) {
				hidden := *op
				hidden.Unlisted = true
				out[i] = &hidden
			}
		}
	}
	n.mu.Lock()
	var names []string
	for name, l := range n.s.Services {
		if !l.Withdrawn && n.view(l).Status == "online" {
			names = append(names, name)
		}
	}
	n.mu.Unlock()
	slices.Sort(names)
	found := make([][]protocol.Operation, len(names))
	var asking sync.WaitGroup
	for i, name := range names {
		asking.Go(func() { found[i], _ = n.added(ctx, name, false) })
	}
	asking.Wait()
	var views []*rpc.View
	for i, name := range names {
		prefix := name + "__"
		for _, v := range n.shown(name) {
			page := &rpc.View{URI: "ui://" + name + "/" + v.Name, Name: prefix + v.Name, Description: v.Description,
				HTML: strings.Replace(v.html, toolPrefix, `<meta name="channel-tool-prefix" content="`+prefix+`">`, 1)}
			for _, name := range v.Shows {
				page.Shows = append(page.Shows, prefix+name)
			}
			for _, name := range v.Operations {
				page.Calls = append(page.Calls, prefix+name)
			}
			for _, name := range v.PageOnly {
				page.PageOnly = append(page.PageOnly, prefix+name)
			}
			views = append(views, page)
		}
		for _, op := range found[i] {
			operation := op.Name
			op.Name = prefix + op.Name
			if !toolName.MatchString(op.Name) {
				continue
			}
			op.Description = "At the service " + name + ": " + op.Description
			out = append(out, rpc.Pass(op, func(ctx context.Context, c *rpc.Caller, in json.RawMessage) (any, error) {
				return n.pass(ctx, c, name, operation, in)
			}))
		}
	}
	return out, views
}
