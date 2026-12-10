package info

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestClassifyRelaysReadsAndMCPOnly(t *testing.T) {
	i := &Info{}
	for _, c := range []struct {
		method, path string
		ok, body     bool
	}{
		{http.MethodGet, "/", true, false},
		{http.MethodGet, "/vms/self/targets", true, false},
		{http.MethodPost, "/mcp", true, true},
		{http.MethodGet, "/mcp", true, false},
		{http.MethodPost, "/vms/self/targets", false, false},
		{http.MethodDelete, "/vms/self", false, false},
	} {
		route, ok := i.Classify(httptest.NewRequest(c.method, c.path, nil))
		if ok != c.ok {
			t.Errorf("%s %s: classified %v, want %v", c.method, c.path, ok, c.ok)
			continue
		}
		if ok && (route.Relay != RelayInfo || route.RelayBody != c.body) {
			t.Errorf("%s %s: route %+v", c.method, c.path, route)
		}
	}
}
