package main

import (
	"context"
	"log"
	"net"
	"net/netip"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"control/internal/proto"
)

const (
	resolveInterval = 30 * time.Second
	resolveTimeout  = 5 * time.Second
	// An address stays in the rule this long after the name stops returning it,
	// so open connections and the guest's own dns cache keep working.
	resolveGrace    = time.Hour
	resolveMaxAddrs = 64
)

var resolvePattern = regexp.MustCompile(regexp.QuoteMeta(proto.ResolvePrefix) + `([a-z0-9.-]+)` + regexp.QuoteMeta(proto.ResolveSuffix))

type hostResolver struct {
	mu       sync.Mutex
	template string
	upstream string
	seen     map[string]map[netip.Addr]time.Time
	loop     sync.Once
	lookup   func(ctx context.Context, upstream, name string) ([]netip.Addr, error)
	install  func(rules string) error
	now      func() time.Time
}

var ruleResolver = &hostResolver{
	seen:    map[string]map[netip.Addr]time.Time{},
	lookup:  lookupA,
	install: installSuricataRules,
	now:     time.Now,
}

func (h *hostResolver) apply(rules, upstream string) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.template = rules
	h.upstream = upstream
	if len(placeholderNames(rules)) > 0 {
		h.loop.Do(func() { go h.run() })
	}
	h.refresh()
	return h.install(h.render())
}

func (h *hostResolver) run() {
	t := time.NewTicker(resolveInterval)
	defer t.Stop()
	for range t.C {
		h.mu.Lock()
		if len(placeholderNames(h.template)) > 0 {
			h.refresh()
			if err := h.install(h.render()); err != nil {
				log.Printf("could not reinstall the suricata ruleset after re-resolving: %v", err)
			}
		}
		h.mu.Unlock()
	}
}

func (h *hostResolver) refresh() {
	now := h.now()
	names := placeholderNames(h.template)
	results := make([][]netip.Addr, len(names))
	var wg sync.WaitGroup
	for i, name := range names {
		wg.Add(1)
		go func() {
			defer wg.Done()
			ctx, cancel := context.WithTimeout(context.Background(), resolveTimeout)
			defer cancel()
			got, err := h.lookup(ctx, h.upstream, name)
			if err != nil {
				log.Printf("could not resolve %s for the suricata ruleset: %v", name, err)
			}
			results[i] = got
		}()
	}
	wg.Wait()

	keep := make(map[string]map[netip.Addr]time.Time, len(names))
	for i, name := range names {
		addrs := h.seen[name]
		if addrs == nil {
			addrs = map[netip.Addr]time.Time{}
		}
		for _, a := range results[i] {
			addrs[a] = now
		}
		for a, at := range addrs {
			if now.Sub(at) > resolveGrace {
				delete(addrs, a)
			}
		}
		keep[name] = addrs
	}
	h.seen = keep
}

func (h *hostResolver) render() string {
	lines := strings.Split(h.template, "\n")
	for i, line := range lines {
		m := resolvePattern.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		addrs := sortedAddrs(h.seen[m[1]])
		if len(addrs) == 0 {
			lines[i] = "# " + m[1] + " has not resolved to an address yet: " + line
			continue
		}
		lines[i] = resolvePattern.ReplaceAllLiteralString(line, suricataAddrList(addrs))
	}
	return strings.Join(lines, "\n")
}

func placeholderNames(rules string) []string {
	var names []string
	for _, m := range resolvePattern.FindAllStringSubmatch(rules, -1) {
		if !slices.Contains(names, m[1]) {
			names = append(names, m[1])
		}
	}
	return names
}

func sortedAddrs(seen map[netip.Addr]time.Time) []netip.Addr {
	out := make([]netip.Addr, 0, len(seen))
	for a := range seen {
		out = append(out, a)
	}
	slices.SortFunc(out, func(a, b netip.Addr) int { return a.Compare(b) })
	if len(out) > resolveMaxAddrs {
		out = out[:resolveMaxAddrs]
	}
	return out
}

func suricataAddrList(addrs []netip.Addr) string {
	if len(addrs) == 1 {
		return addrs[0].String()
	}
	parts := make([]string, len(addrs))
	for i, a := range addrs {
		parts[i] = a.String()
	}
	return "[" + strings.Join(parts, ",") + "]"
}

func lookupA(ctx context.Context, upstream, name string) ([]netip.Addr, error) {
	r := net.DefaultResolver
	if upstream != "" {
		r = &net.Resolver{
			PreferGo: true,
			Dial: func(ctx context.Context, network, _ string) (net.Conn, error) {
				var d net.Dialer
				return d.DialContext(ctx, network, upstream)
			},
		}
	}
	addrs, err := r.LookupNetIP(ctx, "ip4", name)
	if err != nil {
		return nil, err
	}
	for i, a := range addrs {
		addrs[i] = a.Unmap()
	}
	return addrs, nil
}
