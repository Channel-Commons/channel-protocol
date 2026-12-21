// Package client registers, finds services, gets access and uses channels.
package client

import (
	"bufio"
	"context"
	"crypto/rand"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/Channel-Commons/channel-protocol/reference/protocol"
)

// Client acts for one key, or without a key for whoever the network recognises
// from the connection. It needs only the network's entry URL.
type Client struct {
	Entry string
	Key   protocol.Key
	Via   Transport
	HTTP  *http.Client

	mu      sync.Mutex
	network *protocol.Description
	proof   cached
	tokens  map[string]cached
}

type cached struct {
	value string
	until time.Time
}

// New uses REST unless mcp is set.
func New(entry string, key protocol.Key, httpClient *http.Client, useMCP bool) *Client {
	httpClient = Direct(httpClient)
	c := &Client{Entry: strings.TrimSuffix(entry, "/"), Key: key, HTTP: httpClient, tokens: map[string]cached{}}
	if useMCP {
		c.Via = &MCP{HTTP: httpClient}
	} else {
		c.Via = &REST{HTTP: httpClient}
	}
	return c
}

// Network describes the network root.
func (c *Client) Network(ctx context.Context) (*protocol.Description, error) {
	c.mu.Lock()
	d := c.network
	c.mu.Unlock()
	if d != nil {
		return d, nil
	}
	d, err := c.Describe(ctx, c.Entry)
	if err != nil {
		return nil, err
	}
	if d.Role != "network" {
		return nil, protocol.Errorf(protocol.InvalidRequest, "%s is not a network root", c.Entry)
	}
	c.mu.Lock()
	c.network = d
	c.mu.Unlock()
	return d, nil
}

func (c *Client) Describe(ctx context.Context, base string) (*protocol.Description, error) {
	var d protocol.Description
	err := c.Via.Call(ctx, strings.TrimSuffix(base, "/"), "", "describe", nil, &d, nil)
	return &d, err
}

// Root calls an operation at the network root with a proof, or with a token if
// the client has no key.
func (c *Client) Root(ctx context.Context, op string, in, out any) error {
	d, err := c.Network(ctx)
	if err != nil {
		return err
	}
	if c.Key.IsZero() {
		if op == "issue_token" {
			return c.Via.Call(ctx, c.Entry, "", op, in, out, nil)
		}
		token, err := c.Token(ctx, d.Service.Address)
		if err != nil {
			return err
		}
		return c.Via.Call(ctx, c.Entry, token, op, in, out, nil)
	}
	c.mu.Lock()
	if time.Now().After(c.proof.until) {
		c.proof = cached{c.Key.Proof(d.Network.Name), time.Now().Add(protocol.MaxProofLife / 2)}
	}
	proof := c.proof.value
	c.mu.Unlock()
	return c.Via.Call(ctx, c.Entry, proof, op, in, out, nil)
}

// Token returns a token for a service address.
func (c *Client) Token(ctx context.Context, address string) (string, error) {
	c.mu.Lock()
	t := c.tokens[address]
	c.mu.Unlock()
	if time.Now().Before(t.until) {
		return t.value, nil
	}
	var out protocol.TokenResult
	if err := c.Root(ctx, "issue_token", protocol.TokenRequest{Audience: address}, &out); err != nil {
		return "", err
	}
	c.mu.Lock()
	c.tokens[address] = cached{out.Token, time.Now().Add(time.Until(out.ExpiresAt) / 2)}
	c.mu.Unlock()
	return out.Token, nil
}

// Find looks a service up by name.
func (c *Client) Find(ctx context.Context, name string) (*protocol.Service, error) {
	var out protocol.ServiceResult
	if err := c.Root(ctx, "get_service", protocol.NameRequest{Name: name}, &out); err != nil {
		return nil, err
	}
	return &out.Service, nil
}

// Do calls an operation directly at a service.
func (c *Client) Do(ctx context.Context, s *protocol.Service, op string, in, out any) error {
	return c.stream(ctx, s, op, in, out, nil)
}

func (c *Client) stream(ctx context.Context, s *protocol.Service, op string, in, out any, onItem func(protocol.Item)) error {
	token, err := c.Token(ctx, s.Address)
	if err != nil {
		return err
	}
	return c.Via.Call(ctx, s.URL, token, op, in, out, onItem)
}

// Listen receives text items until it has enough or time runs out. onItem is
// called once for each item, in order, as early as the interface allows.
func (c *Client) Listen(ctx context.Context, s *protocol.Service, in protocol.ListenRequest, onItem func(protocol.Item)) ([]protocol.Item, error) {
	var mu sync.Mutex
	last := int64(0)
	once := func(item protocol.Item) {
		mu.Lock()
		defer mu.Unlock()
		if onItem != nil && item.Sequence > last {
			last = item.Sequence
			onItem(item)
		}
	}
	var out protocol.ItemList
	err := c.stream(ctx, s, "listen", in, &out, once)
	// Over MCP, a notification can be overtaken by the result, which repeats it.
	for _, item := range out.Items {
		once(item)
	}
	return out.Items, err
}

// Open starts a direct stream or download at a service.
func (c *Client) Open(ctx context.Context, s *protocol.Service, url string) (*http.Response, error) {
	if !strings.HasPrefix(url, s.URL+"/") {
		return nil, protocol.Errorf(protocol.InvalidRequest, "the service pointed to another host")
	}
	token, err := c.Token(ctx, s.Address)
	if err != nil {
		return nil, err
	}
	return Open(ctx, c.HTTP, url, token)
}

// Open requests a URL with a bearer token.
func Open(ctx context.Context, h *http.Client, url, bearer string) (*http.Response, error) {
	return agree(ctx, func(ctx context.Context) (*http.Response, error) { return open(ctx, h, url, bearer) })
}

func open(ctx context.Context, h *http.Client, url, bearer string) (*http.Response, error) {
	r, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	setHeaders(r, bearer)
	res, err := h.Do(r)
	if err != nil {
		return nil, unreachable(err)
	}
	if err := responseError(res); err != nil {
		res.Body.Close()
		return nil, err
	}
	return res, nil
}

// Events reads text items from an event stream until next returns false.
func Events(r io.Reader, next func(protocol.Item) bool) error {
	scan := bufio.NewScanner(r)
	scan.Buffer(nil, 64<<20)
	for scan.Scan() {
		data, ok := strings.CutPrefix(scan.Text(), "data: ")
		if !ok {
			continue
		}
		var item protocol.Item
		if err := json.Unmarshal([]byte(data), &item); err != nil {
			return err
		}
		if !next(item) {
			return nil
		}
	}
	return scan.Err()
}

// NewID makes an identifier for a message or item.
func NewID() string { return rand.Text() }

// Send writes a registration message and waits for the private reply. Calling
// it again with the same id is safe.
func (c *Client) Send(ctx context.Context, id string, m protocol.Message) (*protocol.Reply, error) {
	raw, err := json.Marshal(m)
	if err != nil {
		return nil, err
	}
	if err := c.Root(ctx, "write_item", protocol.WriteRequest{Channel: "/", ID: id, Content: string(raw)}, nil); err != nil {
		return nil, err
	}
	for {
		var got protocol.PullResult
		if err := c.Root(ctx, "pull_item", protocol.PullRequest{Channel: "/"}, &got); err != nil {
			return nil, err
		}
		if got.Item != nil {
			if err := c.Root(ctx, "ack_item", protocol.AckRequest{Channel: "/", Lease: got.Lease}, nil); err != nil {
				return nil, err
			}
			var reply protocol.Reply
			if err := json.Unmarshal([]byte(got.Item.Content), &reply); err != nil {
				return nil, err
			}
			if reply.InReplyTo != id {
				continue // an older reply that was never collected
			}
			if !reply.OK {
				return &reply, reply.Error
			}
			return &reply, nil
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(250 * time.Millisecond):
		}
	}
}
