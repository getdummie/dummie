package intproxy

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httputil"
	"net/netip"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"intproxy/internal/credential"
	"intproxy/internal/integration"
	"intproxy/internal/policy"
)

// maxRelayBody bounds a body relayed to the broker, an mcp message at most.
const maxRelayBody = 1 << 20

type Server struct {
	cfg     *Config
	log     *slog.Logger
	version string

	cert   atomic.Pointer[tls.Certificate]
	policy atomic.Pointer[policy.Policy]

	creds *credential.Cache
	relay credential.Relayer
	hosts map[string]integration.Integration
	// families answer for every <x><suffix> label; the key is "-<name>".
	families map[string]integration.Integration
	names    []string

	rp *httputil.ReverseProxy

	// usage receives one line per metered response; stdout when nil.
	usage   io.Writer
	usageMu sync.Mutex
}

func New(cfg *Config, log *slog.Logger, version string) (*Server, error) {
	s := &Server{
		cfg:     cfg,
		log:     log,
		version: version,
		hosts:    map[string]integration.Integration{},
		families: map[string]integration.Integration{},
	}

	if cfg.TLS.enabled() {
		if err := s.loadCertificate(); err != nil {
			return nil, err
		}
	} else {
		log.Warn("tls is off, so clients reach this proxy over plain http")
	}

	src, err := s.credentialSource()
	if err != nil {
		return nil, err
	}
	if r, ok := src.(credential.Relayer); ok {
		s.relay = r
	}
	s.creds = credential.NewCache(src,
		cfg.Credential.TokenSkew.Or(time.Minute),
		cfg.Credential.MaxAge.Or(time.Minute))

	if cfg.Credential.Mode == ModeLocal {
		if err := cfg.Policy.Compile(); err != nil {
			return nil, err
		}
		s.policy.Store(cfg.Policy)
	}

	transport := s.newTransport()
	for _, ic := range cfg.Integrations {
		if !ic.Enabled {
			continue
		}
		host := cfg.hostname(ic.Name)
		ig, err := integration.New(ic.kind(), integration.Options{
			Name:        ic.Name,
			Decode:      ic.Decode,
			DocsURL:     cfg.DocsURL,
			SelfURL:     func() string { return s.selfURL(host) },
			Version:     version,
			Transport:   transport,
			DialTimeout: cfg.DialTimeout.Or(10 * time.Second),
		})
		if err != nil {
			return nil, err
		}
		if _, ok := ig.(integration.Family); ok {
			s.families["-"+ic.Name] = ig
			s.names = append(s.names, cfg.hostname("*-"+ic.Name))
			continue
		}
		s.hosts[host] = ig
		s.names = append(s.names, host)
	}
	sort.Strings(s.names)

	s.rp = s.newReverseProxy(transport)
	return s, nil
}

// Hostnames are every vhost this proxy answers for.
func (s *Server) Hostnames() []string { return s.names }

func (s *Server) credentialSource() (credential.Source, error) {
	switch s.cfg.Credential.Mode {
	case ModeBroker:
		return credential.NewBroker(credential.BrokerConfig{
			Socket:  s.cfg.Credential.Broker.Socket,
			Timeout: s.cfg.Credential.Broker.Timeout.Or(5 * time.Second),
		}, s.cfg.DocsURL), nil

	case ModeLocal:
		sources := multiSource{}
		for _, ic := range s.cfg.Integrations {
			if !ic.Enabled {
				continue
			}
			static, err := credential.NewStatic(ic.Auth)
			if err != nil {
				return nil, fmt.Errorf("integration %q: %w", ic.Name, err)
			}
			sources[ic.Name] = static
			s.log.Warn("this proxy holds the credentials itself, so a compromise exposes them",
				"integration", ic.Name, "credentials", strings.Join(static.Names(), ","))
		}
		return sources, nil
	}
	return nil, fmt.Errorf("credential.mode %q is not known", s.cfg.Credential.Mode)
}

// multiSource routes to the credentials configured for each integration.
type multiSource map[string]credential.Source

func (m multiSource) Token(ctx context.Context, s credential.Scope) (credential.Token, error) {
	src, ok := m[s.Integration]
	if !ok {
		return credential.Token{}, credential.Denyf(http.StatusForbidden,
			"intproxy: no credential is configured for the %s integration", s.Integration)
	}
	return src.Token(ctx, s)
}

func (s *Server) loadCertificate() error {
	pair, err := tls.LoadX509KeyPair(s.cfg.TLS.Cert, s.cfg.TLS.Key)
	if err != nil {
		return fmt.Errorf("load certificate: %w", err)
	}
	s.cert.Store(&pair)
	return nil
}

// selfURL is how a client reaches this proxy, which is what upstream URLs in
// Link and Location headers get rewritten to.
func (s *Server) selfURL(host string) string {
	if s.cfg.TLS.enabled() {
		return "https://" + host
	}
	return "http://" + host
}

// lookup prefers an exact name, so a family can never shadow a built-in.
func (s *Server) lookup(host string) (integration.Integration, bool) {
	if ig, ok := s.hosts[host]; ok {
		return ig, true
	}
	label, ok := strings.CutSuffix(host, "."+s.cfg.label()+"."+s.cfg.TLD)
	if !ok || strings.Contains(label, ".") {
		return nil, false
	}
	for suffix, ig := range s.families {
		if prefix, ok := strings.CutSuffix(label, suffix); ok && prefix != "" {
			return ig, true
		}
	}
	return nil, false
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	ig, ok := s.lookup(hostOnly(r.Host))
	if !ok {
		s.notFound(w)
		return
	}

	route, ok := ig.Classify(r)
	if !ok {
		s.writeError(w, ig, integration.Route{}, http.StatusNotFound, ig.Describe())
		return
	}

	ip, err := clientIP(r.RemoteAddr)
	if err != nil {
		s.writeError(w, ig, route, http.StatusForbidden, "intproxy: could not determine the calling client")
		return
	}

	if route.Relay != "" {
		s.relayed(w, r, ig, route, ip)
		return
	}

	scope := credential.Scope{
		Integration: ig.Name(),
		ClientIP:    ip.String(),
		Resource:    route.Resource,
		Write:       route.Write,
	}

	if p := s.policy.Load(); p != nil {
		d, err := p.Allow(ip, ig.Name(), route.Resource, route.Write)
		if err != nil {
			s.deny(w, ig, route, ip, err)
			return
		}
		scope.Credential = d.Credential
	}

	tok, err := s.creds.Token(r.Context(), scope)
	if err != nil {
		s.deny(w, ig, route, ip, err)
		return
	}

	if len(tok.Methods) > 0 && !slices.Contains(tok.Methods, r.Method) {
		w.Header().Set("Allow", strings.Join(tok.Methods, ", "))
		s.writeError(w, ig, route, http.StatusMethodNotAllowed,
			"intproxy: "+r.Method+" is not one of the methods this proxy allows")
		return
	}

	s.log.Debug("proxying", "client", ip.String(), "integration", ig.Name(),
		"kind", route.Kind, "resource", route.Resource, "write", route.Write)
	s.proxy(w, r, ig, route, tok)
}

// relayed hands the whole answer to the broker. Local mode has nobody to ask.
func (s *Server) relayed(w http.ResponseWriter, r *http.Request, ig integration.Integration, route integration.Route, ip netip.Addr) {
	if s.relay == nil {
		s.writeError(w, ig, route, http.StatusNotImplemented, "intproxy: this endpoint needs credential.mode: broker")
		return
	}
	rr := credential.RelayRequest{VMIP: ip.String(), Method: r.Method, Path: r.URL.Path, Query: r.URL.RawQuery}
	if route.RelayBody {
		raw, err := io.ReadAll(io.LimitReader(r.Body, maxRelayBody+1))
		if err != nil || len(raw) > maxRelayBody || !json.Valid(raw) {
			s.writeError(w, ig, route, http.StatusBadRequest, "intproxy: the body must be JSON of at most 1 MiB")
			return
		}
		rr.Body = raw
	}
	status, body, err := s.relay.Relay(r.Context(), route.Relay, rr)
	if err != nil {
		s.log.Warn("could not relay", "client", ip.String(), "integration", ig.Name(), "path", route.Relay, "error", err)
		s.writeError(w, ig, route, http.StatusBadGateway, "intproxy: could not reach the control server, so this request can be retried")
		return
	}
	if status < 200 || status > 299 {
		var be struct {
			Message string `json:"message"`
		}
		_ = json.Unmarshal(body, &be)
		if be.Message == "" {
			be.Message = "the control server could not answer this request"
		}
		s.writeError(w, ig, route, status, "intproxy: "+be.Message)
		return
	}
	if len(body) == 0 {
		w.WriteHeader(status)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Content-Length", strconv.Itoa(len(body)))
	w.WriteHeader(status)
	_, _ = w.Write(body)
}

func (s *Server) deny(w http.ResponseWriter, ig integration.Integration, route integration.Route, ip netip.Addr, err error) {
	var d *credential.Denial
	if !errors.As(err, &d) {
		s.log.Warn("could not obtain a credential", "client", ip.String(), "integration", ig.Name(), "error", err)
		s.writeError(w, ig, route, http.StatusBadGateway, "intproxy: could not obtain a credential for this request")
		return
	}
	s.log.Info("refused", "client", ip.String(), "integration", ig.Name(), "kind", route.Kind,
		"resource", route.Resource, "write", route.Write, "status", d.Status, "reason", d.Message)
	s.writeError(w, ig, route, d.Status, d.Message)
}

func (s *Server) writeError(w http.ResponseWriter, ig integration.Integration, route integration.Route, status int, msg string) {
	ct, body := ig.RenderError(route, status, msg)
	w.Header().Set("Content-Type", ct)
	w.Header().Set("Content-Length", strconv.Itoa(len(body)))
	w.WriteHeader(status)
	_, _ = w.Write(body)
}

func (s *Server) notFound(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.WriteHeader(http.StatusNotFound)
	_, _ = fmt.Fprintf(w, "intproxy: nothing is served on this host; this proxy answers for %s\n", strings.Join(s.names, ", "))
}

func hostOnly(host string) string {
	if h, _, err := net.SplitHostPort(host); err == nil {
		return strings.ToLower(h)
	}
	return strings.ToLower(host)
}

// clientIP is the whole of this proxy's identity model. In a managed fleet it
// is trustworthy because the firewall drops any packet whose source is not the
// exact address allocated to that interface; standing alone, it is only as
// good as the network it sits on.
func clientIP(remote string) (netip.Addr, error) {
	host, _, err := net.SplitHostPort(remote)
	if err != nil {
		return netip.Addr{}, err
	}
	addr, err := netip.ParseAddr(host)
	if err != nil {
		return netip.Addr{}, err
	}
	return addr.Unmap(), nil
}
