package main

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"

	"github.com/labstack/echo/v5"
)

func TestMCPToolsFromEmbeddedSpec(t *testing.T) {
	s := newMCPServer(nil, loadOpenAPISpec())
	if len(s.tools) == 0 {
		t.Skip("no openapi spec embedded")
	}
	valid := regexp.MustCompile(`^[a-z0-9_]{1,64}$`)
	seen := map[string]bool{}
	for _, tool := range s.tools {
		if !valid.MatchString(tool.Name) {
			t.Errorf("tool name %q is not a valid MCP tool name", tool.Name)
		}
		if seen[tool.Name] {
			t.Errorf("duplicate tool name %q", tool.Name)
		}
		seen[tool.Name] = true
		if strings.HasPrefix(tool.path, "/admin") || strings.HasPrefix(tool.path, "/me/tokens") {
			t.Errorf("%s %s should not be exposed over MCP", tool.method, tool.path)
		}
		if _, err := json.Marshal(tool); err != nil {
			t.Errorf("tool %q does not marshal: %v", tool.Name, err)
		}
	}
	if !seen["get_vms"] || !seen["post_vms_id_start"] {
		t.Errorf("expected get_vms and post_vms_id_start among %d tools", len(s.tools))
	}
}

const mcpTestSpec = `{
  "openapi": "3.1.0",
  "servers": [{"url": "/api/v1"}],
  "paths": {
    "/vms/{id}/targets": {
      "post": {
        "summary": "Allow a destination",
        "tags": ["vms"],
        "parameters": [{"name": "dry", "in": "query", "schema": {"type": "boolean"}}],
        "requestBody": {"required": true, "content": {"application/json": {"schema": {"$ref": "#/components/schemas/main.req"}}}}
      }
    },
    "/admin/users": {"get": {"tags": ["admin"]}}
  },
  "components": {"schemas": {"main.req": {"type": "object", "properties": {"host": {"type": "string"}}}}}
}`

func mcpRPC(t *testing.T, e *echo.Echo, body string) (*httptest.ResponseRecorder, rpcResponse) {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, mcpPath, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer dpat_test")
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	var resp rpcResponse
	if rec.Code == http.StatusOK {
		if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
			t.Fatalf("bad response %q: %v", rec.Body.String(), err)
		}
	}
	return rec, resp
}

func TestMCPCallDispatchesThroughRouter(t *testing.T) {
	e := echo.New()
	var gotAuth, gotQuery, gotBody string
	e.POST("/api/v1/vms/:id/targets", func(c *echo.Context) error {
		gotAuth = c.Request().Header.Get("Authorization")
		gotQuery = c.Request().URL.RawQuery
		b, _ := io.ReadAll(c.Request().Body)
		gotBody = string(b)
		if c.Param("id") == "missing" {
			return echo.NewHTTPError(http.StatusNotFound, "vm not found")
		}
		return c.JSON(http.StatusCreated, map[string]string{"vm": c.Param("id")})
	})
	s := newMCPServer(e, []byte(mcpTestSpec))
	e.POST(mcpPath, s.handle)

	if len(s.tools) != 1 || s.tools[0].Name != "post_vms_id_targets" {
		t.Fatalf("tools = %+v, want only post_vms_id_targets", s.tools)
	}
	props := s.tools[0].InputSchema["properties"].(map[string]any)
	if _, ok := props["body"].(map[string]any)["properties"]; !ok {
		t.Errorf("body schema $ref was not inlined: %v", props["body"])
	}

	_, resp := mcpRPC(t, e, `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"post_vms_id_targets","arguments":{"id":"abc","dry":true,"body":{"host":"example.com"}}}}`)
	result := resp.Result.(map[string]any)
	if result["isError"] != false {
		t.Errorf("isError = %v, want false: %v", result["isError"], result)
	}
	if gotAuth != "Bearer dpat_test" || gotQuery != "dry=true" || gotBody != `{"host":"example.com"}` {
		t.Errorf("forwarded auth=%q query=%q body=%q", gotAuth, gotQuery, gotBody)
	}
	text := result["content"].([]any)[0].(map[string]any)["text"].(string)
	if !strings.Contains(text, `"vm":"abc"`) {
		t.Errorf("text = %q, want the api response", text)
	}

	_, resp = mcpRPC(t, e, `{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"post_vms_id_targets","arguments":{"id":"missing","body":{}}}}`)
	result = resp.Result.(map[string]any)
	if result["isError"] != true {
		t.Errorf("a 404 from the api should be a tool error: %v", result)
	}

	_, resp = mcpRPC(t, e, `{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"get_admin_users","arguments":{}}}`)
	if resp.Error == nil {
		t.Errorf("hidden admin tool should be unknown, got %v", resp.Result)
	}

	rec, _ := mcpRPC(t, e, `{"jsonrpc":"2.0","method":"notifications/initialized"}`)
	if rec.Code != http.StatusAccepted {
		t.Errorf("notification status = %d, want 202", rec.Code)
	}

	_, resp = mcpRPC(t, e, `{"jsonrpc":"2.0","id":4,"method":"initialize","params":{"protocolVersion":"2025-06-18"}}`)
	if v := resp.Result.(map[string]any)["protocolVersion"]; v != "2025-06-18" {
		t.Errorf("protocolVersion = %v, want the client's", v)
	}
}

func TestMCPAuthRejectsNonPATCredentials(t *testing.T) {
	e := echo.New()
	e.POST(mcpPath, func(c *echo.Context) error { return c.NoContent(http.StatusOK) }, mcpAuth(nil))
	for _, h := range []string{"", "Bearer eyJhbGciOiJIUzI1NiJ9.x.y", "dpat_noscheme"} {
		req := httptest.NewRequest(http.MethodPost, mcpPath, strings.NewReader(`{}`))
		if h != "" {
			req.Header.Set("Authorization", h)
		}
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)
		if rec.Code != http.StatusUnauthorized {
			t.Errorf("Authorization %q: status = %d, want 401", h, rec.Code)
		}
	}
}
