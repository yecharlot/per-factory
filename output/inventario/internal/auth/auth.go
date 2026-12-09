package auth

import (
	"context"
	"net/http"
	"strings"
)

// DevAuthenticator maps Bearer token -> ActorID (token string itself in dev mode).
type DevAuthenticator struct{}

func (DevAuthenticator) Authenticate(ctx context.Context, actorID string) error {
	if strings.TrimSpace(actorID) == "" {
		return errUnauthenticated
	}
	return nil
}

var errUnauthenticated = errString("unauthenticated")

type errString string

func (e errString) Error() string { return string(e) }

// RoleCapabilities is generated from the domain spec.
var RoleCapabilities = map[string][]string{
	"clerk":   {"inventory.write", "inventory.read"},
	"visitor": {"inventory.read"},
	"admin":   {"inventory.write", "inventory.read", "inventory.adjust"},
}

func ActorFromRequest(r *http.Request) (string, error) {
	h := r.Header.Get("Authorization")
	if h == "" {
		return "", errUnauthenticated
	}
	const p = "Bearer "
	if !strings.HasPrefix(h, p) {
		return "", errUnauthenticated
	}
	actor := strings.TrimSpace(strings.TrimPrefix(h, p))
	if actor == "" {
		return "", errUnauthenticated
	}
	return actor, nil
}

func HasCapability(actor, capability string) bool {
	caps, ok := RoleCapabilities[actor]
	if !ok {
		return false
	}
	for _, c := range caps {
		if c == "*" || c == capability {
			return true
		}
	}
	return false
}
