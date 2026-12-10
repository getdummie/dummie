// Package credential turns a request's scope into a usable token. It knows
// nothing about any particular integration: the scope is opaque strings.
package credential

import (
	"context"
	"encoding/json"
	"fmt"
	"time"
)

// Scope is everything that decides which token a request gets. It is also the
// cache key, so any field that changes the answer has to live here.
type Scope struct {
	// Integration is the name the request was routed to, "github" and so on.
	Integration string
	// ClientIP is the source address of the connection, which is the only
	// identity this proxy has.
	ClientIP string
	// Credential names which configured credential to use. Empty under broker
	// mode, where whatever serves the socket decides.
	Credential string
	// Resource is integration-defined: a repository slug for github. Empty
	// means the request named none, which cannot be authorized per resource.
	Resource string
	Write    bool
}

type Token struct {
	Value string
	// ExpiresAt zero means a static credential that never rotates.
	ExpiresAt time.Time
	// Upstream is an https base URL the source picked for this token, for
	// integrations whose upstream depends on the credential. Empty otherwise.
	Upstream string
	// Meter, when set, asks for this token's usage to be recorded under it.
	// Opaque here; the source decides what it names.
	Meter string
	// Account is the upstream account the token acts for, when its api asks
	// for one alongside the token.
	Account string

	// Headers go upstream as is, for a user-configured proxy.
	Headers map[string]string
	// Methods, when set, are the only request methods allowed through.
	Methods []string
	// InsecureTLS skips verifying the upstream's certificate.
	InsecureTLS bool
}

func (t Token) stale(skew time.Duration) bool {
	if t.ExpiresAt.IsZero() {
		return false
	}
	return time.Until(t.ExpiresAt) <= skew
}

type Source interface {
	Token(context.Context, Scope) (Token, error)
}

// Relayer answers a request on the proxy's behalf instead of handing out a
// credential for it: status and a JSON body, passed through as is.
type Relayer interface {
	Relay(ctx context.Context, path string, req RelayRequest) (int, []byte, error)
}

// RelayRequest is what the broker learns of a relayed request. Body is only
// set for a route that asks for it, and is always JSON.
type RelayRequest struct {
	VMIP   string          `json:"vm_ip"`
	Method string          `json:"method,omitempty"`
	Path   string          `json:"path,omitempty"`
	Query  string          `json:"query,omitempty"`
	Body   json.RawMessage `json:"body,omitempty"`
}

// Denial is a refusal that can be rendered to the caller, as opposed to a
// transport failure: the two get different statuses and different text.
type Denial struct {
	Status  int
	Message string
}

func (d *Denial) Error() string { return d.Message }

func Denyf(status int, format string, a ...any) *Denial {
	return &Denial{Status: status, Message: fmt.Sprintf(format, a...)}
}
