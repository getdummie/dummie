package main

import "testing"

func TestNormalizeTargetHost(t *testing.T) {
	for _, tc := range []struct {
		name  string
		req   createTargetReq
		ok    bool
		kind  string
		trans string
	}{
		{"a domain on a custom port", createTargetReq{Kind: "host", Destination: "DB.Example.com", Ports: "5432"}, true, "host", "tcp"},
		{"udp", createTargetReq{Kind: "host", Destination: "ntp.example.com", Transport: "udp", Ports: "123"}, true, "host", "udp"},
		{"icmp is refused", createTargetReq{Kind: "host", Destination: "example.com", Transport: "icmp"}, false, "", ""},
		{"an address is refused", createTargetReq{Kind: "host", Destination: "1.2.3.4", Ports: "22"}, false, "", ""},
		{"a bad port is refused", createTargetReq{Kind: "host", Destination: "example.com", Ports: "70000"}, false, "", ""},
		{"a plain domain stays a domain", createTargetReq{Destination: "example.com"}, true, "domain", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			nt, err := normalizeTarget(tc.req)
			if (err == nil) != tc.ok {
				t.Fatalf("err = %v, want ok %v", err, tc.ok)
			}
			if !tc.ok {
				return
			}
			if nt.params.Kind != tc.kind || nt.params.Transport != tc.trans {
				t.Fatalf("got kind %q transport %q, want %q %q", nt.params.Kind, nt.params.Transport, tc.kind, tc.trans)
			}
		})
	}
	nt, _ := normalizeTarget(createTargetReq{Kind: "host", Destination: "DB.Example.com", Ports: "5432"})
	if nt.params.Destination != "db.example.com" {
		t.Fatalf("destination was not lowercased: %q", nt.params.Destination)
	}
}
