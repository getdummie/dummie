package main

import (
	"net/http"
	"slices"
	"testing"
)

func TestInfoServerExposesOnlyAllowlistedReads(t *testing.T) {
	s := newInfoServer(newMCPServer(nil, loadOpenAPISpec()))
	var paths []string
	for _, tool := range s.tools {
		if tool.method != http.MethodGet {
			t.Errorf("%s is %s, not GET", tool.Name, tool.method)
		}
		props, _ := tool.InputSchema["properties"].(map[string]any)
		if _, ok := props["id"]; ok {
			t.Errorf("%s still asks for an id", tool.Name)
		}
		for _, p := range tool.pathParams {
			if p != "id" {
				t.Errorf("%s has a path parameter %q that is not pinned to the vm", tool.Name, p)
			}
		}
		paths = append(paths, tool.path)
	}
	for _, want := range infoRoutes {
		if !slices.Contains(paths, want) {
			t.Errorf("GET %s is allowlisted but not in the embedded spec", want)
		}
	}
}

func TestInfoTargetPinsTheVM(t *testing.T) {
	s := (&mcpServer{base: "/api/v1", tools: []*mcpTool{
		{method: http.MethodGet, path: "/vms/quota"},
		{method: http.MethodGet, path: "/vms/{id}/targets", pathParams: []string{"id"}},
		{method: http.MethodGet, path: "/me/llm-usage", queryParams: []string{"month"}},
	}}).forVM("vm-1")

	for path, want := range map[string]string{
		"/vms/self/targets":   "/api/v1/vms/vm-1/targets",
		"/vms/vm-1/targets/":  "/api/v1/vms/vm-1/targets",
		"/vms/quota":          "/api/v1/vms/quota",
		"/me/llm-usage":       "/api/v1/me/llm-usage?month=2026-12",
		"/vms/other/targets":  "",
		"/vms/self/../quota":  "",
		"/integrations":       "",
		"/vms/self/targets/x": "",
	} {
		_, got, ok := s.target(path, "month=2026-12&evil=1")
		if want == "" {
			if ok {
				t.Errorf("%s resolved to %s, want refused", path, got)
			}
			continue
		}
		if !ok || got != want {
			t.Errorf("%s resolved to %q (%v), want %q", path, got, ok, want)
		}
	}
}
