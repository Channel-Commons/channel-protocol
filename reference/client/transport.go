package client

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/Channel-Commons/channel-protocol/reference/protocol"
)

// Transport calls an operation at a base URL. Both implementations give the
// same results and errors.
type Transport interface {
	Call(ctx context.Context, base, bearer, op string, in, out any, onItem func(protocol.Item)) error
}

const (
	maxResult      = 64 << 20
	maxDescription = 256 << 10
)

// Direct returns a client that never follows a redirect, because a service
// must answer at its own address.
func Direct(h *http.Client) *http.Client {
	direct := *h
	direct.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return &direct
}

type revisionKey struct{}

// WithRevision asks for a revision in calls made with the context. Without one,
// or with "", a call uses the newest that both sides know.
func WithRevision(ctx context.Context, revision string) context.Context {
	return context.WithValue(ctx, revisionKey{}, revision)
}

func setHeaders(r *http.Request, bearer string) {
	if bearer != "" {
		r.Header.Set("Authorization", "Bearer "+bearer)
	}
	revision := asked(r.Context())
	if revision == "" {
		revision = protocol.Revision
	}
	r.Header.Set("Channel-Revision", revision)
}

func asked(ctx context.Context) string {
	revision, _ := ctx.Value(revisionKey{}).(string)
	return revision
}

// agree repeats a call that an older service refused, with a revision it knows.
// A service refuses a revision before it does anything else.
func agree[T any](ctx context.Context, call func(context.Context) (T, error)) (T, error) {
	out, err := call(ctx)
	var refusal *protocol.Error
	if asked(ctx) != "" || !errors.As(err, &refusal) || refusal.Code != protocol.UnsupportedRevision {
		return out, err
	}
	for _, revision := range protocol.Revisions[1:] {
		if slices.Contains(refusal.Supported, revision) {
			return call(WithRevision(ctx, revision))
		}
	}
	return out, err
}

func unreachable(err error) error {
	var known *protocol.Error
	if errors.As(err, &known) {
		return known
	}
	return protocol.Errorf(protocol.Unavailable, "could not reach the service: %v", err)
}

// REST learns each service's operations from describe.
type REST struct {
	HTTP *http.Client
	Most int64 // largest answer in bytes, default 64 MiB
	mu   sync.Mutex
	ops  map[string]map[string]protocol.Operation
}

func (t *REST) operation(ctx context.Context, base, name string) (protocol.Operation, error) {
	if name == "describe" {
		return protocol.Operation{Method: http.MethodGet, Path: "/.well-known/channel"}, nil
	}
	t.mu.Lock()
	known := t.ops[base]
	t.mu.Unlock()
	if known == nil {
		var d protocol.Description
		// The revision asked for belongs to the caller's operation, not to this lookup.
		if err := t.Call(WithRevision(ctx, ""), base, "", "describe", nil, &d, nil); err != nil {
			return protocol.Operation{}, err
		}
		known = map[string]protocol.Operation{}
		for _, op := range d.Operations {
			known[op.Name] = op
		}
		t.mu.Lock()
		if t.ops == nil {
			t.ops = map[string]map[string]protocol.Operation{}
		}
		t.ops[base] = known
		t.mu.Unlock()
	}
	op, ok := known[name]
	if !ok {
		return op, protocol.Errorf(protocol.NotFound, "the service has no operation %s", name)
	}
	// The table comes from the service. It must not lead anywhere else.
	if name != "listen" && (!strings.HasPrefix(op.Path, "/") || op.Method != http.MethodGet && op.Method != http.MethodPost) {
		return op, protocol.Errorf(protocol.Unavailable, "the service describes %s in a way that cannot be used", name)
	}
	return op, nil
}

func (t *REST) Call(ctx context.Context, base, bearer, name string, in, out any, onItem func(protocol.Item)) error {
	op, err := t.operation(ctx, base, name)
	if err != nil {
		return err
	}
	if name == "listen" {
		return t.listen(ctx, base, bearer, in.(protocol.ListenRequest), out.(*protocol.ItemList), onItem)
	}
	return t.Use(ctx, base, bearer, op, in, out)
}

// Use calls an operation that the caller already knows.
func (t *REST) Use(ctx context.Context, base, bearer string, op protocol.Operation, in, out any) error {
	_, err := agree(ctx, func(ctx context.Context) (any, error) { return nil, t.use(ctx, base, bearer, op, in, out) })
	return err
}

func (t *REST) use(ctx context.Context, base, bearer string, op protocol.Operation, in, out any) error {
	raw, err := json.Marshal(in)
	if err != nil {
		return err
	}
	path := op.Path
	var body io.Reader
	if op.Method == http.MethodGet {
		fields := map[string]any{}
		if in != nil {
			d := json.NewDecoder(bytes.NewReader(raw))
			d.UseNumber()
			if err := d.Decode(&fields); err != nil {
				return err
			}
		}
		query := url.Values{}
		for k, v := range fields {
			if strings.Contains(path, "{"+k+"}") {
				path = strings.ReplaceAll(path, "{"+k+"}", url.PathEscape(fmt.Sprint(v)))
			} else {
				query.Set(k, fmt.Sprint(v))
			}
		}
		if len(query) > 0 {
			path += "?" + query.Encode()
		}
	} else {
		body = bytes.NewReader(raw)
	}
	r, err := http.NewRequestWithContext(ctx, op.Method, base+path, body)
	if err != nil {
		return err
	}
	r.Header.Set("Content-Type", "application/json")
	setHeaders(r, bearer)
	res, err := t.HTTP.Do(r)
	if err != nil {
		return unreachable(err)
	}
	defer res.Body.Close()
	if err := responseError(res); err != nil {
		return err
	}
	if out == nil {
		return nil
	}
	most := t.Most
	if most == 0 {
		most = maxResult
	}
	if _, ok := out.(*protocol.Description); ok {
		most = maxDescription
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, most)).Decode(out); err != nil {
		return protocol.Errorf(protocol.Unavailable, "the answer of the service could not be read: %v", err)
	}
	return nil
}

// listen gives the REST stream the same result as the MCP tool.
func (t *REST) listen(ctx context.Context, base, bearer string, in protocol.ListenRequest, out *protocol.ItemList, onItem func(protocol.Item)) error {
	most, wait := max(in.MaxItems, 1), time.Duration(in.TimeoutSeconds)*time.Second
	if wait <= 0 {
		wait = 30 * time.Second
	}
	res, err := Open(ctx, t.HTTP, base+in.Channel, bearer)
	if err != nil {
		return err
	}
	timer := time.AfterFunc(wait, func() { res.Body.Close() })
	defer timer.Stop()
	defer res.Body.Close()
	out.Items = []protocol.Item{}
	_ = Events(res.Body, func(item protocol.Item) bool {
		out.Items = append(out.Items, item)
		if onItem != nil {
			onItem(item)
		}
		return len(out.Items) < most
	})
	return ctx.Err()
}

func responseError(res *http.Response) error {
	if res.StatusCode < 300 {
		return nil
	}
	var body protocol.ErrorBody
	if json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(&body) == nil && body.Error != nil {
		return body.Error
	}
	return protocol.Errorf(protocol.Unavailable, "the service answered %s", res.Status)
}

// MCP calls operations as tools. Sessions are reused for each credential.
type MCP struct {
	HTTP     *http.Client
	mu       sync.Mutex
	sessions map[[2]string]*mcpSession
}

type mcpSession struct {
	session *mcp.ClientSession
	mu      sync.Mutex
	onItem  map[string]func(protocol.Item)
	next    int
}

type bearerTransport struct {
	next   http.RoundTripper
	bearer string
}

func (b bearerTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	setHeaders(r, b.bearer)
	return b.next.RoundTrip(r)
}

func (t *MCP) open(ctx context.Context, base, bearer string) (*mcpSession, error) {
	id := [2]string{base, bearer}
	if revision := asked(ctx); revision != "" {
		id[1] += " " + revision
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if s := t.sessions[id]; s != nil {
		return s, nil
	}
	next := t.HTTP.Transport
	if next == nil {
		next = http.DefaultTransport
	}
	s := &mcpSession{onItem: map[string]func(protocol.Item){}}
	c := mcp.NewClient(&mcp.Implementation{Name: "channel", Version: protocol.Revision}, &mcp.ClientOptions{
		ProgressNotificationHandler: func(_ context.Context, r *mcp.ProgressNotificationClientRequest) {
			s.mu.Lock()
			f := s.onItem[fmt.Sprint(r.Params.ProgressToken)]
			s.mu.Unlock()
			var item protocol.Item
			if f != nil && json.Unmarshal([]byte(r.Params.Message), &item) == nil {
				f(item)
			}
		}})
	session, err := c.Connect(ctx, &mcp.StreamableClientTransport{Endpoint: base + "/mcp", DisableStandaloneSSE: true, MaxRetries: -1,
		HTTPClient: Direct(&http.Client{Transport: bearerTransport{next, bearer}})}, nil)
	if err != nil {
		return nil, unreachable(err)
	}
	s.session = session
	if t.sessions == nil {
		t.sessions = map[[2]string]*mcpSession{}
	}
	t.sessions[id] = s
	return s, nil
}

func (t *MCP) Call(ctx context.Context, base, bearer, name string, in, out any, onItem func(protocol.Item)) error {
	_, err := agree(ctx, func(ctx context.Context) (any, error) { return nil, t.call(ctx, base, bearer, name, in, out, onItem) })
	return err
}

func (t *MCP) call(ctx context.Context, base, bearer, name string, in, out any, onItem func(protocol.Item)) error {
	s, err := t.open(ctx, base, bearer)
	if err != nil {
		return err
	}
	if in == nil {
		in = protocol.Empty{}
	}
	params := &mcp.CallToolParams{Name: name, Arguments: in}
	if onItem != nil {
		s.mu.Lock()
		s.next++
		token := fmt.Sprintf("p%d", s.next)
		s.onItem[token] = onItem
		s.mu.Unlock()
		defer func() { s.mu.Lock(); delete(s.onItem, token); s.mu.Unlock() }()
		params.SetProgressToken(token)
	}
	res, err := s.session.CallTool(ctx, params)
	if err != nil {
		return unreachable(err)
	}
	raw, err := json.Marshal(res.StructuredContent)
	if err != nil {
		return err
	}
	if res.IsError {
		var body protocol.ErrorBody
		if json.Unmarshal(raw, &body) == nil && body.Error != nil {
			return body.Error
		}
		return protocol.Errorf(protocol.Unavailable, "the service gave an error without a code")
	}
	if out == nil {
		return nil
	}
	return json.Unmarshal(raw, out)
}
