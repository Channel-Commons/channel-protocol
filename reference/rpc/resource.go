package rpc

import (
	"net/http"
	"strings"
)

// ResourcePath is where an app learns which network to sign in to (RFC 9728).
const ResourcePath = "/.well-known/oauth-protected-resource"

// WriteResource describes a resource that takes tokens from issuer.
func WriteResource(w http.ResponseWriter, name, resource, issuer string) {
	WriteJSON(w, http.StatusOK, map[string]any{"resource": resource, "resource_name": name,
		"authorization_servers": []string{strings.TrimSuffix(issuer, "/")}, "bearer_methods_supported": []string{"header"}})
}
