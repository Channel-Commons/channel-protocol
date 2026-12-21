package network

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/Channel-Commons/channel-protocol/reference/client"
	"github.com/Channel-Commons/channel-protocol/reference/protocol"
	"github.com/Channel-Commons/channel-protocol/reference/rpc"
)

const (
	offersLife = 10 * time.Second // how long a service's list of operations is reused
	maxOffers  = 40               // operations of one service
	maxSchema  = 16 << 10
)

var (
	operationName = regexp.MustCompile(`^[a-z][a-z0-9_]{0,39}$`)
	toolName      = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,64}$`)
)

// offers is what a service adds, as it last described it.
type offers struct {
	ops   []protocol.Operation
	until time.Time
}

// added returns the operations that a service adds. The last known ones serve
// while it does not answer.
func (n *Network) added(ctx context.Context, name string) ([]protocol.Operation, error) {
	n.mu.Lock()
	l := n.s.Services[name]
	if l == nil || l.Withdrawn {
		n.mu.Unlock()
		return nil, protocol.Errorf(protocol.NotFound, "no service %s", name)
	}
	url, known := l.URL, n.offers[name]
	n.mu.Unlock()
	if time.Now().Before(known.until) {
		return known.ops, nil
	}
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	var d protocol.Description
	err := n.via.Call(client.WithRevision(ctx, protocol.Revision), url, "", "describe", nil, &d, nil)
	if err != nil {
		n.cfg.Log.Warn("operations not read", "service", name, "error", err)
		err = protocol.Errorf(protocol.Unavailable, "%s cannot be used now", name)
	} else {
		known.ops = usable(d.Operations)
	}
	known.until = time.Now().Add(offersLife)
	n.mu.Lock()
	n.offers[name] = known
	n.mu.Unlock()
	if known.ops != nil {
		err = nil
	}
	return known.ops, err
}

// usable keeps the operations that follow the draft. The list comes from the
// service, so nothing in it is trusted.
func usable(all []protocol.Operation) []protocol.Operation {
	out := []protocol.Operation{}
	for _, op := range all {
		var schema struct {
			Type string `json:"type"`
		}
		if op.Right == "" || !operationName.MatchString(op.Name) || op.Method != http.MethodPost || op.Path != "/v1/operations/"+op.Name ||
			protocol.CheckText("description", op.Description, 500, true) != nil ||
			len(op.Input) > maxSchema || bytes.Contains(op.Input, []byte(`"$ref"`)) || bytes.Contains(op.Input, []byte(`"x-mcp`)) ||
			json.Unmarshal(op.Input, &schema) != nil || schema.Type != "object" {
			continue
		}
		if out = append(out, op); len(out) == maxOffers {
			break
		}
	}
	return out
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
	ops, err := n.added(ctx, service)
	if err != nil {
		return nil, err
	}
	i := slices.IndexFunc(ops, func(op protocol.Operation) bool { return op.Name == operation })
	if i < 0 {
		return nil, protocol.Errorf(protocol.NotFound, "%s does not add an operation %s", service, operation)
	}
	if len(bytes.TrimSpace(in)) == 0 {
		in = json.RawMessage("{}")
	}
	var out json.RawMessage
	err = n.forward(ctx, c, service, func(ctx context.Context, url, token string) error {
		return n.via.Use(ctx, url, token, ops[i], in, &out)
	})
	if err == nil && !bytes.HasPrefix(bytes.TrimSpace(out), []byte("{")) {
		err = protocol.Errorf(protocol.Unavailable, "%s gave a result that is not an object", service)
	}
	return out, err
}

// tools shows an MCP client the operations of every service that is online. An
// app does not see what it may not use.
func (n *Network) tools(ctx context.Context, h http.Header, all []*rpc.Op) []*rpc.Op {
	bearer, _ := strings.CutPrefix(h.Get("Authorization"), "Bearer ")
	c, err := n.authenticate(bearer)
	if err != nil || c.Identity == "" {
		return all
	}
	out := slices.Clone(all)
	if c.App != "" {
		for i, op := range out {
			if slices.Contains([]string{"write_item", "inspect_queue", "pull_item", "ack_item", "issue_token", "list_apps", "remove_app"}, op.Info.Name) {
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
		asking.Go(func() { found[i], _ = n.added(ctx, name) })
	}
	asking.Wait()
	for i, name := range names {
		for _, op := range found[i] {
			operation := op.Name
			op.Name = name + "__" + op.Name
			if !toolName.MatchString(op.Name) {
				continue
			}
			op.Description = "At the service " + name + ": " + op.Description
			out = append(out, rpc.Pass(op, func(ctx context.Context, c *rpc.Caller, in json.RawMessage) (any, error) {
				return n.pass(ctx, c, name, operation, in)
			}))
		}
	}
	return out
}
