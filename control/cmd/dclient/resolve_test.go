package main

import (
	"context"
	"net/netip"
	"strings"
	"testing"
	"time"
)

func testResolver(answers map[string][]string) (*hostResolver, *string, *time.Time) {
	installed := new(string)
	now := new(time.Time)
	*now = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	h := &hostResolver{
		seen: map[string]map[netip.Addr]time.Time{},
		lookup: func(_ context.Context, _, name string) ([]netip.Addr, error) {
			var out []netip.Addr
			for _, a := range answers[name] {
				out = append(out, netip.MustParseAddr(a))
			}
			return out, nil
		},
		install: func(rules string) error { *installed = rules; return nil },
		now:     func() time.Time { return *now },
	}
	h.loop.Do(func() {})
	return h, installed, now
}

const hostRule = `pass tcp 10.0.0.2 any -> @resolve:db.example.com@ 5432 (msg:"x"; sid:1; rev:1;)`

func TestResolverFillsThePlaceholder(t *testing.T) {
	h, installed, _ := testResolver(map[string][]string{"db.example.com": {"5.6.7.8", "1.2.3.4"}})
	if err := h.apply(hostRule, ""); err != nil {
		t.Fatal(err)
	}
	want := `pass tcp 10.0.0.2 any -> [1.2.3.4,5.6.7.8] 5432 (msg:"x"; sid:1; rev:1;)`
	if *installed != want {
		t.Fatalf("got %q, want %q", *installed, want)
	}
}

func TestResolverCommentsOutAnUnresolvedName(t *testing.T) {
	h, installed, _ := testResolver(nil)
	if err := h.apply(hostRule, ""); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(*installed, "# db.example.com has not resolved") {
		t.Fatalf("an unresolved rule was not commented out: %q", *installed)
	}
}

func TestResolverKeepsOldAddressesForTheGracePeriod(t *testing.T) {
	answers := map[string][]string{"db.example.com": {"1.2.3.4"}}
	h, _, now := testResolver(answers)
	if err := h.apply(hostRule, ""); err != nil {
		t.Fatal(err)
	}

	answers["db.example.com"] = []string{"5.6.7.8"}
	*now = now.Add(time.Minute)
	h.refresh()
	if got := h.render(); !strings.Contains(got, "[1.2.3.4,5.6.7.8]") {
		t.Fatalf("the old address was dropped inside the grace period: %q", got)
	}

	*now = now.Add(resolveGrace + time.Minute)
	h.refresh()
	if got := h.render(); !strings.Contains(got, "-> 5.6.7.8 5432") {
		t.Fatalf("the old address outlived the grace period: %q", got)
	}
}

func TestResolverLeavesOtherRulesAlone(t *testing.T) {
	h, installed, _ := testResolver(nil)
	rules := `pass tcp 10.0.0.2 any -> 1.2.3.4 22 (msg:"x"; sid:1; rev:1;)`
	if err := h.apply(rules, ""); err != nil {
		t.Fatal(err)
	}
	if *installed != rules {
		t.Fatalf("got %q", *installed)
	}
}
