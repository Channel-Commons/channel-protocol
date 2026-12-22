// Package rpc offers one table of operations through REST and MCP, so that both
// interfaces share input checks, results and errors.
package rpc

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/google/jsonschema-go/jsonschema"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/Channel-Commons/channel-protocol/reference/protocol"
)

const maxBody = 32 << 20

// Caller is who a request comes from, once its credential has been checked.
type Caller struct {
	Key      string // set when a proof was used
	Identity string // set when the caller has an identity
	Service  string // set when the key belongs to a registered service
	Act      string // set when someone forwarded the request
	App      string // set when an app acts for the identity
	SignIn   string // which sign-in of the app
	Until    int64  // when the caller's token ends, or 0
}

// Op is one operation.
type Op struct {
	Info   protocol.Operation
	Public bool
	// Recognised lets the operation be used without a credential from a
	// connection that the server recognises.
	Recognised bool
	// Unlisted leaves the operation out of the list of MCP tools.
	Unlisted bool

	run   func(context.Context, *Caller, json.RawMessage) (any, error)
	input reflect.Type
}

// Define describes an operation. The handler receives checked input.
func Define[In, Out any](name, method, path, description string, handle func(context.Context, *Caller, In) (Out, error)) *Op {
	schema, err := jsonschema.For[In](nil)
	if err != nil {
		panic(err)
	}
	raw, err := json.Marshal(schema)
	if err != nil {
		panic(err)
	}
	return &Op{
		Info:  protocol.Operation{Name: name, Description: description, Method: method, Path: path, Input: raw},
		input: reflect.TypeFor[In](),
		run: func(ctx context.Context, c *Caller, raw json.RawMessage) (any, error) {
			var in In
			if len(bytes.TrimSpace(raw)) == 0 {
				raw = json.RawMessage("{}")
			}
			d := json.NewDecoder(bytes.NewReader(raw))
			d.DisallowUnknownFields()
			if err := d.Decode(&in); err != nil {
				return nil, protocol.Errorf(protocol.InvalidRequest, "input is not valid: %s", strings.TrimPrefix(err.Error(), "json: "))
			}
			if _, err := d.Token(); !errors.Is(err, io.EOF) {
				return nil, protocol.Errorf(protocol.InvalidRequest, "input has extra data")
			}
			return handle(ctx, c, in)
		},
	}
}

// Pass defines an operation whose input is checked elsewhere.
func Pass(info protocol.Operation, handle func(context.Context, *Caller, json.RawMessage) (any, error)) *Op {
	return &Op{Info: info, run: handle}
}

// View is a page that an AI app can show beside a tool's result, as MCP Apps
// describes. Views are not part of the draft.
type View struct {
	URI, Name, Description, HTML string
	Shows                        []string // tools whose results the page shows
	Calls                        []string // tools the page may call
	PageOnly                     []string // those of them to keep from the model
}

const viewType = "text/html;profile=mcp-app"

// Server serves a table of operations.
type Server struct {
	// Instructions tell an AI app what the MCP server is for.
	Instructions string
	// Tools adds MCP tools and views for one request, and may leave some
	// tools unlisted or out.
	Tools func(ctx context.Context, h http.Header, all []*Op) ([]*Op, []*View)
	// Views are offered to MCP clients when Tools is nil.
	Views []*View
	// Guarded keeps every tool that no view asked for to the model, even while
	// no view is offered. A page that an app still shows must not gain tools
	// when the service that offered it goes away.
	Guarded bool
	// Recognise identifies a caller from the connection.
	Recognise func(h http.Header) (*Caller, error)
	// SignIn returns the URL of the document that tells apps where to sign
	// in, or "" if they cannot.
	SignIn func() string

	Name         string
	Ops          []*Op
	Authenticate func(bearer string) (*Caller, error)
	// Ready refuses non-public operations until the service can be used.
	Ready func() error
	// Channel handles GET requests for channel paths.
	Channel func(w http.ResponseWriter, r *http.Request)
	// Routes adds other REST paths.
	Routes map[string]http.HandlerFunc
	Log    *slog.Logger
}

type emitKey struct{}

// Emit sends an item to an MCP caller while its call is still running.
func Emit(ctx context.Context, item protocol.Item) {
	if emit, ok := ctx.Value(emitKey{}).(func(protocol.Item)); ok {
		emit(item)
	}
}

// Check applies the revision, readiness and credential rules.
func (s *Server) Check(h http.Header, public bool) (*Caller, error) {
	if want := h.Get("Channel-Revision"); want != "" && !slices.Contains(protocol.Revisions, want) {
		return nil, &protocol.Error{Code: protocol.UnsupportedRevision,
			Message: "this service does not support that revision", Supported: protocol.Revisions}
	}
	if public {
		return &Caller{}, nil
	}
	if err := s.Ready(); err != nil {
		return nil, err
	}
	bearer, _ := strings.CutPrefix(h.Get("Authorization"), "Bearer ")
	return s.Authenticate(bearer)
}

func (s *Server) call(ctx context.Context, op *Op, h http.Header, raw json.RawMessage) (any, error) {
	recognise := op.Recognised && s.Recognise != nil && h.Get("Authorization") == ""
	caller, err := s.Check(h, op.Public || recognise)
	if err == nil && recognise {
		caller, err = s.Recognise(h)
	}
	if err != nil {
		return nil, err
	}
	out, err := op.run(ctx, caller, raw)
	if err != nil {
		var known *protocol.Error
		if !errors.As(err, &known) {
			s.Log.Error("operation failed", "operation", op.Info.Name, "error", err)
		}
		return nil, err
	}
	return out, nil
}

// Handler returns the REST and MCP interfaces.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	for _, op := range s.Ops {
		if op.Info.Path != "" {
			mux.HandleFunc(op.Info.Method+" "+op.Info.Path, func(w http.ResponseWriter, r *http.Request) { s.rest(w, r, op) })
			if op.Info.Name == "describe" {
				mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) { s.rest(w, r, op) })
			}
		}
	}
	tools := s.tools(s.Ops, s.Views)
	for pattern, h := range s.Routes {
		mux.HandleFunc(pattern, h)
	}
	mux.Handle("/mcp", s.signIn(mcp.NewStreamableHTTPHandler(func(r *http.Request) *mcp.Server {
		if s.Tools == nil {
			return tools
		}
		return s.tools(s.Tools(r.Context(), r.Header, s.Ops))
	}, &mcp.StreamableHTTPOptions{Stateless: true, MaxRequestBodyBytes: maxBody, PropagateRequestCancellation: true})))
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet && s.Channel != nil && !strings.HasPrefix(r.URL.Path, "/v1/") {
			s.Channel(w, r)
			return
		}
		WriteError(w, protocol.Errorf(protocol.NotFound, "no operation at %s %s", r.Method, r.URL.Path))
	})
	return s.logged(mux)
}

func (s *Server) tools(ops []*Op, views []*View) *mcp.Server {
	server := mcp.NewServer(&mcp.Implementation{Name: s.Name, Version: protocol.Revision}, &mcp.ServerOptions{Instructions: s.Instructions})
	for _, op := range ops {
		s.add(server, op, views)
	}
	for _, v := range views {
		server.AddResource(&mcp.Resource{URI: v.URI, Name: v.Name, Description: v.Description, MIMEType: viewType},
			func(context.Context, *mcp.ReadResourceRequest) (*mcp.ReadResourceResult, error) {
				// No origins are declared, so the page can reach nothing but
				// the app that shows it.
				return &mcp.ReadResourceResult{Contents: []*mcp.ResourceContents{{URI: v.URI, MIMEType: viewType, Text: v.HTML,
					Meta: mcp.Meta{"ui": map[string]any{"prefersBorder": true}}}}}, nil
			})
	}
	server.AddReceivingMiddleware(func(next mcp.MethodHandler) mcp.MethodHandler {
		return func(ctx context.Context, method string, r mcp.Request) (mcp.Result, error) {
			result, err := next(ctx, method, r)
			if list, ok := result.(*mcp.ListToolsResult); ok && err == nil {
				list.Tools = slices.DeleteFunc(slices.Clone(list.Tools), func(t *mcp.Tool) bool {
					return slices.ContainsFunc(ops, func(op *Op) bool { return op.Unlisted && op.Info.Name == t.Name })
				})
			}
			return result, err
		}
	})
	return server
}

// add leaves out an operation whose description the MCP library refuses with a
// panic. Descriptions of other services' operations are not under our control.
func (s *Server) add(server *mcp.Server, op *Op, views []*View) {
	defer func() {
		if why := recover(); why != nil {
			s.Log.Warn("operation cannot be a tool", "operation", op.Info.Name, "error", why)
		}
	}()
	t := tool(op.Info)
	if s.Guarded || len(views) > 0 {
		forViews(t, views)
	}
	server.AddTool(t, func(ctx context.Context, r *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		result, err := s.tool(ctx, r, op)
		if err == nil && !result.IsError && forPage(op.Info.Name, views) {
			// Such a result can be a second of video. MCP asks for the same
			// data again as text, for a model that will not see it.
			result.Content = []mcp.Content{&mcp.TextContent{Text: "Only for the page."}}
		}
		return result, err
	})
}

// forPage says whether a tool is only for a page, and kept from the model.
func forPage(name string, views []*View) bool {
	return slices.ContainsFunc(views, func(v *View) bool { return slices.Contains(v.PageOnly, name) })
}

// forViews says which page shows a tool's result, and keeps every tool that no
// page asked for to the model. Apps refuse a page's call to such a tool.
func forViews(t *mcp.Tool, views []*View) {
	ui := map[string]any{"visibility": []string{"model"}}
	for _, v := range views {
		if slices.Contains(v.Calls, t.Name) {
			ui["visibility"] = []string{"model", "app"}
		}
		if slices.Contains(v.PageOnly, t.Name) {
			ui["visibility"] = []string{"app"}
		}
		if slices.Contains(v.Shows, t.Name) {
			ui["resourceUri"] = v.URI
			t.Description += ". An app that shows views adds " + v.Description
		}
	}
	t.Meta = mcp.Meta{"ui": ui}
}

// signIn tells an app that has no valid token where to get one. Clients that
// know this protocol send Channel-Revision and get errors as results instead.
func (s *Server) signIn(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if s.SignIn != nil && r.Header.Get("Channel-Revision") == "" {
			if where := s.SignIn(); where != "" {
				if _, err := s.Check(r.Header, false); protocol.Code(err) == protocol.Unauthenticated {
					challenge := fmt.Sprintf("Bearer resource_metadata=%q", where)
					if r.Header.Get("Authorization") != "" {
						challenge += `, error="invalid_token"`
					}
					w.Header().Set("WWW-Authenticate", challenge)
					WriteJSON(w, http.StatusUnauthorized, protocol.ErrorBody{Error: protocol.AsError(err)})
					return
				}
			}
		}
		next.ServeHTTP(w, r)
	})
}

// tool presents an operation to an MCP client.
func tool(op protocol.Operation) *mcp.Tool {
	t := &mcp.Tool{Name: op.Name, Description: op.Description, InputSchema: op.Input}
	readOnly := op.Method == http.MethodGet || op.Name == "listen"
	if op.ReadOnly != nil {
		readOnly = *op.ReadOnly
	}
	if readOnly || op.ReadOnly != nil {
		t.Annotations = &mcp.ToolAnnotations{ReadOnlyHint: readOnly, DestructiveHint: new(false), OpenWorldHint: new(false)}
	}
	return t
}

func (s *Server) rest(w http.ResponseWriter, r *http.Request, op *Op) {
	raw, err := readInput(w, r, op)
	var out any
	if err == nil {
		out, err = s.call(r.Context(), op, r.Header, raw)
	}
	if err != nil {
		WriteError(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, out)
}

func (s *Server) tool(ctx context.Context, r *mcp.CallToolRequest, op *Op) (*mcp.CallToolResult, error) {
	var h http.Header
	if r.Extra != nil {
		h = r.Extra.Header
	}
	if token := r.Params.GetProgressToken(); token != nil {
		sent := 0.0
		ctx = context.WithValue(ctx, emitKey{}, func(item protocol.Item) {
			raw, _ := json.Marshal(item)
			sent++
			// The result repeats every item, so a lost notification loses nothing.
			_ = r.Session.NotifyProgress(ctx, &mcp.ProgressNotificationParams{ProgressToken: token, Progress: sent, Message: string(raw)})
		})
	}
	out, err := s.call(ctx, op, h, r.Params.Arguments)
	if err != nil {
		out = protocol.ErrorBody{Error: protocol.AsError(err)}
	}
	raw, jsonErr := json.Marshal(out)
	if jsonErr != nil {
		return nil, jsonErr
	}
	return &mcp.CallToolResult{IsError: err != nil, StructuredContent: json.RawMessage(raw),
		Content: []mcp.Content{&mcp.TextContent{Text: string(raw)}}}, nil
}

// readInput takes input from the body, or from the query and path for GET.
func readInput(w http.ResponseWriter, r *http.Request, op *Op) (json.RawMessage, error) {
	if op.Info.Method != http.MethodGet {
		raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxBody))
		if err != nil {
			return nil, protocol.Errorf(protocol.InvalidRequest, "the body could not be read or is too large")
		}
		return raw, nil
	}
	kinds := map[string]reflect.Kind{}
	for i := range op.input.NumField() {
		f := op.input.Field(i)
		name, _, _ := strings.Cut(f.Tag.Get("json"), ",")
		kinds[name] = f.Type.Kind()
	}
	in := map[string]any{}
	for name, values := range r.URL.Query() {
		if len(values) != 1 {
			return nil, protocol.Errorf(protocol.InvalidRequest, "%s was given more than once", name)
		}
		in[name] = values[0]
		if kinds[name] == reflect.Int {
			n, err := strconv.Atoi(values[0])
			if err != nil {
				return nil, protocol.Errorf(protocol.InvalidRequest, "%s must be a whole number", name)
			}
			in[name] = n
		}
	}
	for name := range kinds {
		if v := r.PathValue(name); v != "" {
			in[name] = v
		}
	}
	return json.Marshal(in)
}

func WriteJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func WriteError(w http.ResponseWriter, err error) {
	e := protocol.AsError(err)
	if e.Code == protocol.Unauthenticated {
		w.Header().Set("WWW-Authenticate", "Bearer")
	}
	WriteJSON(w, e.Status(), protocol.ErrorBody{Error: e})
}

// logged records each request without its query, body or credentials.
func (s *Server) logged(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		c := &counter{ResponseWriter: w, status: http.StatusOK}
		defer func() {
			s.Log.Info("request", "method", r.Method, "path", r.URL.Path, "status", c.status,
				"bytes", c.bytes, "ms", time.Since(start).Milliseconds())
		}()
		next.ServeHTTP(c, r)
	})
}

type counter struct {
	http.ResponseWriter
	status int
	bytes  int64
}

func (c *counter) WriteHeader(status int) { c.status = status; c.ResponseWriter.WriteHeader(status) }
func (c *counter) Write(p []byte) (int, error) {
	n, err := c.ResponseWriter.Write(p)
	c.bytes += int64(n)
	return n, err
}
func (c *counter) Flush()                      { _ = http.NewResponseController(c.ResponseWriter).Flush() }
func (c *counter) Unwrap() http.ResponseWriter { return c.ResponseWriter }
