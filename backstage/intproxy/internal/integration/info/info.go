// Package info relays a vm's read-only questions about itself and its owner
// to the broker. Nothing is proxied and no credential is fetched: the control
// server answers, as the vm's owner, from an allowlist of GET routes.
package info

import (
	"encoding/json"
	"net/http"
	"net/http/httputil"

	"intproxy/internal/credential"
	"intproxy/internal/integration"
)

func init() { integration.Register("info", New) }

const (
	kindRead = "read"
	kindMCP  = "mcp"

	// RelayInfo is the broker path that answers every request to this host.
	RelayInfo = "/v1/info"

	mcpPath = "/mcp"
)

type Info struct{}

func New(integration.Options) (integration.Integration, error) { return &Info{}, nil }

func (i *Info) Name() string { return "info" }

// Classify relays every method on /mcp, so the control server can answer the
// ones streamable http does not use with a 405, and GET for everything else.
func (i *Info) Classify(r *http.Request) (integration.Route, bool) {
	switch {
	case r.URL.Path == mcpPath:
		return integration.Route{Kind: kindMCP, Relay: RelayInfo, RelayBody: r.Method == http.MethodPost}, true
	case r.Method == http.MethodGet:
		return integration.Route{Kind: kindRead, Relay: RelayInfo}, true
	}
	return integration.Route{}, false
}

func (i *Info) Apply(*httputil.ProxyRequest, integration.Route, credential.Token) {}

func (i *Info) ModifyResponse(*http.Response) error { return nil }

func (i *Info) RenderError(_ integration.Route, _ int, msg string) (string, []byte) {
	body, _ := json.Marshal(map[string]string{"message": msg})
	return "application/json; charset=utf-8", append(body, '\n')
}

func (i *Info) Describe() string {
	return "intproxy: this host is read-only: GET / lists what this vm can read about itself and its owner, " +
		"and POST /mcp serves the same as MCP tools"
}
