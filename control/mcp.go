package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/labstack/echo/v5"

	"control/internal/db"
)

const mcpPath = "/mcp"

const mcpMaxBody = 4 << 20

var mcpProtocolVersions = []string{"2025-11-25", "2025-06-18", "2025-03-26"}

// Tags whose routes a personal access token cannot use, or that are no use to an agent.
var mcpHiddenTags = map[string]bool{"admin": true, "assistant": true, "auth": true, "docs": true, "tokens": true}

var mcpForwardHeaders = []string{"User-Agent", "X-Forwarded-For", "X-Real-Ip"}

var mcpPathParam = regexp.MustCompile(`\{([^}]+)\}`)

var mcpNameUnsafe = regexp.MustCompile(`[^a-z0-9]+`)

type mcpTool struct {
	Name        string         `json:"name"`
	Title       string         `json:"title,omitempty"`
	Description string         `json:"description"`
	InputSchema map[string]any `json:"inputSchema"`
	Annotations map[string]any `json:"annotations"`

	method      string
	path        string
	pathParams  []string
	queryParams []string
	hasBody     bool
}

type mcpServer struct {
	router http.Handler
	base   string
	tools  []*mcpTool
	byName map[string]*mcpTool

	// fixed pins path parameters, so a view can leave them out of its tools.
	fixed        map[string]string
	instructions string
}

type oaParam struct {
	Name        string `json:"name"`
	In          string `json:"in"`
	Description string `json:"description"`
	Required    bool   `json:"required"`
	Schema      any    `json:"schema"`
}

type oaOperation struct {
	Summary     string    `json:"summary"`
	Description string    `json:"description"`
	Tags        []string  `json:"tags"`
	Parameters  []oaParam `json:"parameters"`
	RequestBody *struct {
		Description string `json:"description"`
		Required    bool   `json:"required"`
		Content     map[string]struct {
			Schema any `json:"schema"`
		} `json:"content"`
	} `json:"requestBody"`
}

type oaSpec struct {
	Servers []struct {
		URL string `json:"url"`
	} `json:"servers"`
	Paths      map[string]map[string]json.RawMessage `json:"paths"`
	Components struct {
		Schemas map[string]any `json:"schemas"`
	} `json:"components"`
}

var oaMethods = []string{"get", "post", "put", "patch", "delete"}

func newMCPServer(router http.Handler, spec []byte) *mcpServer {
	s := &mcpServer{router: router, base: "/api/v1", byName: map[string]*mcpTool{}}
	var doc oaSpec
	if len(spec) == 0 {
		log.Print("mcp: no openapi spec embedded; /mcp will offer no tools")
		return s
	}
	if err := json.Unmarshal(spec, &doc); err != nil {
		log.Printf("mcp: could not parse the openapi spec; /mcp will offer no tools: %v", err)
		return s
	}
	if len(doc.Servers) > 0 && strings.HasPrefix(doc.Servers[0].URL, "/") {
		s.base = strings.TrimRight(doc.Servers[0].URL, "/")
	}

	paths := make([]string, 0, len(doc.Paths))
	for p := range doc.Paths {
		paths = append(paths, p)
	}
	slices.Sort(paths)
	for _, p := range paths {
		for _, m := range oaMethods {
			raw, ok := doc.Paths[p][m]
			if !ok {
				continue
			}
			var op oaOperation
			if err := json.Unmarshal(raw, &op); err != nil {
				log.Printf("mcp: skipping %s %s: %v", strings.ToUpper(m), p, err)
				continue
			}
			if slices.ContainsFunc(op.Tags, func(t string) bool { return mcpHiddenTags[t] }) {
				continue
			}
			t := buildMCPTool(m, p, op, doc.Components.Schemas)
			base := t.Name
			for n := 2; s.byName[t.Name] != nil; n++ {
				t.Name = fmt.Sprintf("%s_%d", base, n)
			}
			s.tools = append(s.tools, t)
			s.byName[t.Name] = t
		}
	}
	return s
}

func mcpToolName(method, path string) string {
	name := mcpNameUnsafe.ReplaceAllString(strings.ToLower(method+"_"+path), "_")
	name = strings.Trim(name, "_")
	if len(name) > 64 {
		name = strings.TrimRight(name[:64], "_")
	}
	return name
}

func buildMCPTool(method, path string, op oaOperation, schemas map[string]any) *mcpTool {
	t := &mcpTool{
		Name:   mcpToolName(method, path),
		Title:  op.Summary,
		method: strings.ToUpper(method),
		path:   path,
	}

	props := map[string]any{}
	required := []string{}
	described := map[string]oaParam{}
	for _, p := range op.Parameters {
		described[p.In+":"+p.Name] = p
	}

	for _, m := range mcpPathParam.FindAllStringSubmatch(path, -1) {
		name := m[1]
		prop := map[string]any{"type": "string"}
		if p, ok := described["path:"+name]; ok && p.Description != "" {
			prop["description"] = p.Description
		}
		props[name] = prop
		required = append(required, name)
		t.pathParams = append(t.pathParams, name)
	}

	for _, p := range op.Parameters {
		if p.In != "query" || props[p.Name] != nil {
			continue
		}
		prop, _ := resolveSchemaRefs(p.Schema, schemas, nil).(map[string]any)
		if prop == nil {
			prop = map[string]any{"type": "string"}
		}
		if p.Description != "" {
			prop["description"] = p.Description
		}
		props[p.Name] = prop
		if p.Required {
			required = append(required, p.Name)
		}
		t.queryParams = append(t.queryParams, p.Name)
	}

	if rb := op.RequestBody; rb != nil {
		var schema any = map[string]any{"type": "object"}
		if c, ok := rb.Content["application/json"]; ok && c.Schema != nil {
			schema = resolveSchemaRefs(c.Schema, schemas, nil)
		}
		body, _ := schema.(map[string]any)
		if body == nil {
			body = map[string]any{"type": "object"}
		}
		desc := "JSON request body"
		if rb.Description != "" {
			desc += ": " + rb.Description
		}
		body["description"] = desc
		props["body"] = body
		if rb.Required {
			required = append(required, "body")
		}
		t.hasBody = true
	}

	t.InputSchema = map[string]any{"type": "object", "properties": props}
	if len(required) > 0 {
		t.InputSchema["required"] = required
	}

	var desc []string
	if op.Summary != "" {
		desc = append(desc, op.Summary)
	}
	if op.Description != "" {
		desc = append(desc, op.Description)
	}
	desc = append(desc, fmt.Sprintf("Calls `%s %s`.", t.method, path))
	t.Description = strings.Join(desc, "\n\n")

	readOnly := t.method == http.MethodGet
	t.Annotations = map[string]any{"readOnlyHint": readOnly}
	if !readOnly {
		t.Annotations["destructiveHint"] = t.method == http.MethodDelete || strings.HasSuffix(path, "/destroy")
	}
	return t
}

// resolveSchemaRefs inlines component $refs, since MCP clients resolve them unevenly.
func resolveSchemaRefs(node any, schemas map[string]any, seen []string) any {
	switch v := node.(type) {
	case map[string]any:
		if ref, ok := v["$ref"].(string); ok {
			name, found := strings.CutPrefix(ref, "#/components/schemas/")
			target, exists := schemas[name]
			if !found || !exists || slices.Contains(seen, name) {
				return map[string]any{"type": "object"}
			}
			return resolveSchemaRefs(target, schemas, append(seen, name))
		}
		out := make(map[string]any, len(v))
		for k, child := range v {
			out[k] = resolveSchemaRefs(child, schemas, seen)
		}
		return out
	case []any:
		out := make([]any, len(v))
		for i, child := range v {
			out[i] = resolveSchemaRefs(child, schemas, seen)
		}
		return out
	default:
		return v
	}
}

func mcpAuth(q *db.Queries) echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			raw, ok := strings.CutPrefix(c.Request().Header.Get("Authorization"), "Bearer ")
			if !ok || !strings.HasPrefix(raw, patPrefix) {
				return echo.NewHTTPError(http.StatusUnauthorized, "send a personal access token as Authorization: Bearer dpat_...")
			}
			if err := authenticatePAT(c, q, raw); err != nil {
				return err
			}
			return next(c)
		}
	}
}

type rpcRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type rpcResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  any             `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

func mcpMethodNotAllowed(c *echo.Context) error {
	c.Response().Header().Set("Allow", http.MethodPost)
	return echo.NewHTTPError(http.StatusMethodNotAllowed, "this MCP server is stateless: POST JSON-RPC messages to /mcp")
}

func (s *mcpServer) handle(c *echo.Context) error {
	r := c.Request()
	body, err := io.ReadAll(http.MaxBytesReader(c.Response(), r.Body, mcpMaxBody))
	if err != nil {
		return echo.NewHTTPError(http.StatusRequestEntityTooLarge, "request body too large")
	}
	status, resp := s.rpc(r, body, r.Header.Get("Authorization"))
	if resp == nil {
		return c.NoContent(status)
	}
	return c.JSON(status, resp)
}

// rpc answers one JSON-RPC message; a nil response means there is nothing to send back.
func (s *mcpServer) rpc(r *http.Request, body []byte, auth string) (int, *rpcResponse) {
	var req rpcRequest
	if err := json.Unmarshal(body, &req); err != nil {
		return http.StatusBadRequest, &rpcResponse{JSONRPC: "2.0", ID: json.RawMessage("null"),
			Error: &rpcError{Code: -32700, Message: "parse error: expected a single JSON-RPC message"}}
	}
	if req.Method == "" || len(req.ID) == 0 || string(req.ID) == "null" {
		return http.StatusAccepted, nil
	}

	resp := rpcResponse{JSONRPC: "2.0", ID: req.ID}
	switch req.Method {
	case "initialize":
		resp.Result = s.initialize(req.Params)
	case "ping":
		resp.Result = map[string]any{}
	case "tools/list":
		resp.Result = map[string]any{"tools": s.tools}
	case "tools/call":
		var p struct {
			Name      string         `json:"name"`
			Arguments map[string]any `json:"arguments"`
		}
		if err := json.Unmarshal(req.Params, &p); err != nil {
			resp.Error = &rpcError{Code: -32602, Message: "invalid params"}
			break
		}
		t := s.byName[p.Name]
		if t == nil {
			resp.Error = &rpcError{Code: -32602, Message: "unknown tool: " + p.Name}
			break
		}
		resp.Result = s.call(r, auth, t, p.Arguments)
	default:
		resp.Error = &rpcError{Code: -32601, Message: "method not found: " + req.Method}
	}
	return http.StatusOK, &resp
}

func (s *mcpServer) initialize(params json.RawMessage) map[string]any {
	var p struct {
		ProtocolVersion string `json:"protocolVersion"`
	}
	_ = json.Unmarshal(params, &p)
	v := mcpProtocolVersions[0]
	if slices.Contains(mcpProtocolVersions, p.ProtocolVersion) {
		v = p.ProtocolVersion
	}
	return map[string]any{
		"protocolVersion": v,
		"capabilities":    map[string]any{"tools": map[string]any{"listChanged": false}},
		"serverInfo":      map[string]any{"name": "dummie", "version": version},
		"instructions":    s.instructionsText(),
	}
}

func (s *mcpServer) instructionsText() string {
	if s.instructions != "" {
		return s.instructions
	}
	return "Each tool calls one route of the dummie control API as the owner of the personal access token, " +
		"so it can do whatever that user can do with their own VMs. A tool's result is the API's response body."
}

func mcpToolResult(text string, isError bool) map[string]any {
	return map[string]any{
		"content": []map[string]any{{"type": "text", "text": text}},
		"isError": isError,
	}
}

func (s *mcpServer) call(orig *http.Request, auth string, t *mcpTool, args map[string]any) map[string]any {
	path := t.path
	for _, name := range t.pathParams {
		v, ok := args[name]
		if f, pinned := s.fixed[name]; pinned {
			v, ok = f, true
		}
		if !ok || v == nil || mcpArgString(v) == "" {
			return mcpToolResult("missing required argument: "+name, true)
		}
		path = strings.ReplaceAll(path, "{"+name+"}", url.PathEscape(mcpArgString(v)))
	}

	query := url.Values{}
	for _, name := range t.queryParams {
		switch v := args[name].(type) {
		case nil:
		case []any:
			for _, item := range v {
				query.Add(name, mcpArgString(item))
			}
		default:
			query.Set(name, mcpArgString(v))
		}
	}
	target := s.base + path
	if len(query) > 0 {
		target += "?" + query.Encode()
	}

	var body io.Reader
	if b, ok := args["body"]; ok && b != nil && t.hasBody {
		raw, err := json.Marshal(b)
		if err != nil {
			return mcpToolResult("body is not valid JSON: "+err.Error(), true)
		}
		body = bytes.NewReader(raw)
	}

	rec, err := s.dispatch(orig, auth, t.method, target, body)
	if err != nil {
		return mcpToolResult("could not build the request: "+err.Error(), true)
	}

	text := strings.TrimSpace(rec.Body.String())
	if loc := rec.Header().Get("Location"); loc != "" && rec.Code >= 300 && rec.Code < 400 {
		text = strings.TrimSpace("Location: " + loc + "\n" + text)
	}
	if rec.Code >= 400 || text == "" {
		text = strings.TrimSpace(fmt.Sprintf("HTTP %d %s\n%s", rec.Code, http.StatusText(rec.Code), text))
	}
	return mcpToolResult(text, rec.Code >= 400)
}

// dispatch runs one API request through the router in-process, as whoever auth names.
func (s *mcpServer) dispatch(orig *http.Request, auth, method, target string, body io.Reader) (*httptest.ResponseRecorder, error) {
	req, err := http.NewRequestWithContext(orig.Context(), method, target, body)
	if err != nil {
		return nil, err
	}
	for _, h := range mcpForwardHeaders {
		if v := orig.Header.Get(h); v != "" {
			req.Header.Set(h, v)
		}
	}
	req.Header.Set("Authorization", auth)
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	req.RemoteAddr = orig.RemoteAddr

	rec := httptest.NewRecorder()
	s.router.ServeHTTP(rec, req)
	return rec, nil
}

func mcpArgString(v any) string {
	switch x := v.(type) {
	case string:
		return x
	case float64:
		return strconv.FormatFloat(x, 'f', -1, 64)
	case bool:
		return strconv.FormatBool(x)
	default:
		b, _ := json.Marshal(x)
		return string(b)
	}
}
