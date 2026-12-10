// Package integration is the seam between the proxy and whatever it fronts.
// The core handles binding, tls, identity and credentials; everything that is
// specific to one upstream lives behind Integration.
package integration

import (
	"fmt"
	"net/http"
	"net/http/httputil"
	"sort"
	"strings"
	"time"

	"intproxy/internal/credential"
)

// Route is what an integration makes of an inbound request: where it goes and
// what credential it needs to get there.
type Route struct {
	// Kind labels the request for logging and for picking an error shape.
	Kind string
	// Resource is what the credential can be scoped to, a repository slug for
	// github. Empty when the request names none.
	Resource string
	Write    bool

	UpstreamHost string
	UpstreamPath string

	// Relay, when set, is a broker path that answers this request outright;
	// nothing is proxied and no credential is fetched.
	Relay string
	// RelayBody sends the request's JSON body along with a relay.
	RelayBody bool

	// Generic marks an upstream a user picked: plain http is allowed and its
	// 401s and error bodies are its own business, so they pass through as is.
	Generic bool
}

type Integration interface {
	// Name is also the subdomain: <name>.<label>.<tld>.
	Name() string

	// Classify maps an inbound request onto an upstream one, or reports that
	// it is not something this integration serves.
	Classify(*http.Request) (Route, bool)

	// Apply puts the credential on the outbound request.
	Apply(*httputil.ProxyRequest, Route, credential.Token)

	// ModifyResponse fixes up what comes back, chiefly any upstream URL the
	// client is expected to follow.
	ModifyResponse(*http.Response) error

	// RenderError returns a refusal in whatever shape this route's client
	// actually surfaces to the person reading it.
	RenderError(r Route, status int, msg string) (contentType string, body []byte)

	// Describe is the body of a 404, telling a caller what this host serves.
	Describe() string
}

// Usage is what one response consumed, as far as the integration can tell.
type Usage struct {
	Model      string
	Input      int64
	Output     int64
	CacheRead  int64
	CacheWrite int64
}

// Metered is an Integration that can read usage off a response. Only asked
// for when the credential carries a meter.
type Metered interface {
	// Meter wraps resp.Body and calls done exactly once, when it is closed.
	Meter(resp *http.Response, done func(Usage))
}

// Transporter is an Integration that dials its upstreams itself rather than
// through the shared transport.
type Transporter interface {
	RoundTripper(credential.Token) http.RoundTripper
}

// Family is an Integration answering for every <x>-<Name> label, with <x>
// left for it to read off the Host.
type Family interface {
	Family()
}

type Options struct {
	// Name is what the config called this integration, and so its subdomain.
	Name string
	// Decode hands the integration its own config block. Nil when the block
	// carried nothing beyond a name.
	Decode func(any) error

	DocsURL string
	// SelfURL is how a client reaches this integration through the proxy.
	SelfURL func() string
	Version string
	// Transport is the shared one, for a Transporter to clone.
	Transport   *http.Transport
	DialTimeout time.Duration
}

type Factory func(Options) (Integration, error)

var registry = map[string]Factory{}

func Register(name string, f Factory) {
	if _, dup := registry[name]; dup {
		panic("integration: " + name + " is registered twice")
	}
	registry[name] = f
}

func Known(name string) bool {
	_, ok := registry[name]
	return ok
}

func Names() []string {
	out := make([]string, 0, len(registry))
	for name := range registry {
		out = append(out, name)
	}
	sort.Strings(out)
	return out
}

func New(name string, o Options) (Integration, error) {
	f, ok := registry[name]
	if !ok {
		return nil, fmt.Errorf("integration %q is not known; this build has %s", name, strings.Join(Names(), ", "))
	}
	return f(o)
}
