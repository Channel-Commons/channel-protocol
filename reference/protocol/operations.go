package protocol

import (
	"encoding/json"
	"time"
)

// Inputs and results of the operations in spec/draft/operations.md.

type Empty struct{}

type Description struct {
	Role       string      `json:"role"`
	Revisions  []string    `json:"revisions"`
	Network    NetworkInfo `json:"network"`
	Service    Service     `json:"service"`
	Key        string      `json:"key"`
	Registered bool        `json:"registered"`
	Consent    string      `json:"consent,omitempty"`
	Offered    *Service    `json:"offered,omitempty"` // set when it differs from the registered record
	Interfaces Interfaces  `json:"interfaces"`
	Operations []Operation `json:"operations"`
}

type NetworkInfo struct {
	Name string `json:"name"`
	Key  string `json:"key"`
	// Identification lists the ways the network recognises people.
	Identification []string `json:"identification,omitempty"`
}

type Interfaces struct {
	REST string `json:"rest"`
	MCP  string `json:"mcp"`
}

type Operation struct {
	Name        string          `json:"name"`
	Description string          `json:"description"`
	Method      string          `json:"method"`
	Path        string          `json:"path"`
	Input       json.RawMessage `json:"input"`

	// Set for operations that the service adds itself.
	Channel  string `json:"channel,omitempty"`
	Right    string `json:"right,omitempty"`
	ReadOnly *bool  `json:"read_only,omitempty"`
}

type AccessRequest struct {
	Channel string `json:"channel" jsonschema:"channel path"`
	Right   string `json:"right" jsonschema:"read or write"`
}

type ForwardedAccessRequest struct {
	Service string `json:"service" jsonschema:"service name"`
	Channel string `json:"channel" jsonschema:"channel path"`
	Right   string `json:"right" jsonschema:"read or write"`
}

type GrantResult struct {
	Grant Grant `json:"grant"`
}

type AccessList struct {
	Channel string `json:"channel,omitempty" jsonschema:"only this channel"`
}

type GrantList struct {
	Grants []Grant `json:"grants"`
}

type AccessDecision struct {
	Identity  string `json:"identity"`
	Channel   string `json:"channel"`
	Right     string `json:"right" jsonschema:"read or write"`
	Decision  string `json:"decision" jsonschema:"grant, refuse or withdraw"`
	ExpiresIn int    `json:"expires_in,omitempty" jsonschema:"seconds until a grant ends"`
}

type ConnectRequest struct {
	Channel string `json:"channel" jsonschema:"channel path"`
	Parts   string `json:"parts,omitempty" jsonschema:"video, audio or both separated by a comma"`
}

type ForwardedConnectRequest struct {
	Service string `json:"service" jsonschema:"service name"`
	Channel string `json:"channel" jsonschema:"channel path"`
	Parts   string `json:"parts,omitempty" jsonschema:"video, audio or both separated by a comma"`
}

type Connection struct {
	URL       string    `json:"url"`
	Transport string    `json:"transport"`
	MediaType string    `json:"media_type"`
	Parts     []string  `json:"parts,omitempty"`
	State     string    `json:"state"`
	Timeline  *Timeline `json:"timeline,omitempty"`
}

type ListenRequest struct {
	Channel        string `json:"channel" jsonschema:"channel path"`
	MaxItems       int    `json:"max_items,omitempty" jsonschema:"return after this many items, default 1"`
	TimeoutSeconds int    `json:"timeout_seconds,omitempty" jsonschema:"return after this long, default 30, at most 300"`
}

type ItemList struct {
	Items []Item `json:"items"`
}

type PublishRequest struct {
	Channel string `json:"channel"`
	ID      string `json:"id" jsonschema:"chosen by the sender, repeated on retry"`
	Content string `json:"content"`
}

type InspectRequest struct {
	Channel string `json:"channel"`
	Limit   int    `json:"limit,omitempty" jsonschema:"at most this many items, default 100"`
}

type WriteRequest struct {
	Channel       string `json:"channel"`
	ID            string `json:"id" jsonschema:"chosen by the sender, repeated on retry"`
	Content       string `json:"content,omitempty"`
	ContentBase64 string `json:"content_base64,omitempty" jsonschema:"bytes, instead of content"`
	MediaType     string `json:"media_type,omitempty"`
}

type ItemResult struct {
	Item Item `json:"item"`
}

type PullRequest struct {
	Channel      string `json:"channel"`
	LeaseSeconds int    `json:"lease_seconds,omitempty" jsonschema:"1 to 300, default 30"`
}

type PullResult struct {
	Item           *Item      `json:"item,omitempty"`
	Lease          string     `json:"lease,omitempty"`
	LeaseExpiresAt *time.Time `json:"lease_expires_at,omitempty"`
}

type AckRequest struct {
	Channel string `json:"channel"`
	Lease   string `json:"lease"`
}

type AckResult struct {
	Consumed bool `json:"consumed"`
}

type TokenRequest struct {
	Audience string `json:"audience" jsonschema:"address of the service that will receive the token"`
}

type TokenResult struct {
	Token     string    `json:"token"`
	Identity  string    `json:"identity"`
	ExpiresAt time.Time `json:"expires_at"`
}

type SearchRequest struct {
	Q string `json:"q,omitempty" jsonschema:"words to find in names, descriptions, addresses and types"`
}

type ServiceList struct {
	Services []Service `json:"services"`
}

type NameRequest struct {
	Name string `json:"name"`
}

type ServiceResult struct {
	Service Service `json:"service"`
	// Operations are the ones the service adds itself.
	Operations []Operation `json:"operations,omitempty"`
}

type CallRequest struct {
	Service   string         `json:"service" jsonschema:"service name"`
	Operation string         `json:"operation" jsonschema:"one of the operations that get_service lists"`
	Input     map[string]any `json:"input,omitempty" jsonschema:"input of the operation"`
}

// App is an app that a person has allowed to act for them.
type App struct {
	ID      string    `json:"id"`
	Name    string    `json:"name"`
	Client  string    `json:"client"`
	For     string    `json:"for"` // address it can use
	Allowed time.Time `json:"allowed"`
	Used    time.Time `json:"used"`
}

type AppList struct {
	Apps []App `json:"apps"`
}

type AppRequest struct {
	App string `json:"app" jsonschema:"id from list_apps"`
}
