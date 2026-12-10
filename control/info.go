package main

import (
	"errors"
	"log"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/labstack/echo/v5"

	"control/internal/db"
	"control/internal/proto"
)

const (
	integrationKindInfo = "info"

	// infoSelf stands for the calling vm's own id in a path.
	infoSelf = "self"
)

// infoRoutes are the only routes a vm reaches through info.int.<tld>: its own,
// and its owner's account. An allowlist, so a new route is never exposed by accident.
var infoRoutes = []string{
	"/me",
	"/me/llm-usage",
	"/vms/quota",
	"/vms/{id}",
	"/vms/{id}/connected",
	"/vms/{id}/denied",
	"/vms/{id}/domain",
	"/vms/{id}/integrations",
	"/vms/{id}/shares",
	"/vms/{id}/targets",
	"/vms/{id}/workspace",
}

const infoInstructions = "Read-only details about the VM these tools are called from and about its owner's account: " +
	"its specs and state, allowed destinations, denied egress attempts, domains, attached integrations, shares, " +
	"the owner's quota and llm usage. Nothing here can change anything. A tool's result is the API's response body."

// newInfoServer is the mcp server narrowed to infoRoutes, with {id} left out of
// every tool because it is always the calling vm.
func newInfoServer(m *mcpServer) *mcpServer {
	v := &mcpServer{router: m.router, base: m.base, byName: map[string]*mcpTool{}, instructions: infoInstructions}
	for _, t := range m.tools {
		if t.method != http.MethodGet || !slices.Contains(infoRoutes, t.path) {
			continue
		}
		c := *t
		c.InputSchema = withoutParam(t.InputSchema, "id")
		c.Description = strings.ReplaceAll(t.Description, "{id}", infoSelf)
		c.Annotations = map[string]any{"readOnlyHint": true}
		v.tools = append(v.tools, &c)
		v.byName[c.Name] = &c
	}
	return v
}

func withoutParam(schema map[string]any, name string) map[string]any {
	out := map[string]any{}
	for k, v := range schema {
		out[k] = v
	}
	if props, ok := schema["properties"].(map[string]any); ok {
		p := map[string]any{}
		for k, v := range props {
			if k != name {
				p[k] = v
			}
		}
		out["properties"] = p
	}
	if req, ok := schema["required"].([]string); ok {
		r := slices.DeleteFunc(slices.Clone(req), func(s string) bool { return s == name })
		if len(r) > 0 {
			out["required"] = r
		} else {
			delete(out, "required")
		}
	}
	return out
}

func (s *mcpServer) forVM(vmID string) *mcpServer {
	v := *s
	v.fixed = map[string]string{"id": vmID}
	return &v
}

// target maps a vm's GET path onto the api route it stands for. {id} matches
// only "self" or the vm's own id, and only the route's own query parameters
// pass through.
func (s *mcpServer) target(path, rawQuery string) (*mcpTool, string, bool) {
	got := strings.Split(strings.Trim(path, "/"), "/")
	for _, t := range s.tools {
		want := strings.Split(strings.Trim(t.path, "/"), "/")
		if len(want) != len(got) {
			continue
		}
		filled := make([]string, len(want))
		ok := true
		for i, seg := range want {
			switch {
			case seg == got[i] && !strings.HasPrefix(seg, "{"):
				filled[i] = seg
			case strings.HasPrefix(seg, "{") && strings.HasSuffix(seg, "}"):
				v, pinned := s.fixed[strings.Trim(seg, "{}")]
				if !pinned || (got[i] != infoSelf && got[i] != v) {
					ok = false
				}
				filled[i] = url.PathEscape(v)
			default:
				ok = false
			}
			if !ok {
				break
			}
		}
		if !ok {
			continue
		}
		in, _ := url.ParseQuery(rawQuery)
		query := url.Values{}
		for _, name := range t.queryParams {
			if vals, ok := in[name]; ok {
				query[name] = vals
			}
		}
		target := s.base + "/" + strings.Join(filled, "/")
		if len(query) > 0 {
			target += "?" + query.Encode()
		}
		return t, target, true
	}
	return nil, "", false
}

type infoRouteDTO struct {
	Path        string   `json:"path"`
	Summary     string   `json:"summary"`
	QueryParams []string `json:"query_params,omitempty"`
}

func (s *mcpServer) index() map[string]any {
	routes := make([]infoRouteDTO, 0, len(s.tools))
	for _, t := range s.tools {
		routes = append(routes, infoRouteDTO{
			Path:        strings.ReplaceAll(t.path, "{id}", infoSelf),
			Summary:     t.Title,
			QueryParams: t.queryParams,
		})
	}
	return map[string]any{
		"about":  infoInstructions,
		"routes": routes,
		"mcp":    "POST /mcp serves the same routes as MCP tools over streamable HTTP",
	}
}

// Info answers what a vm asked info.int.<tld>, relayed by its host: read-only
// routes about the vm itself and its owner's account, run as that owner.
func (h *ClientHandler) Info(c *echo.Context) error {
	client, err := h.authClient(c)
	if err != nil {
		return err
	}
	if h.info == nil {
		return echo.NewHTTPError(http.StatusServiceUnavailable, "the info endpoint is not available on this control server")
	}
	var req proto.InfoRequest
	if err := c.Bind(&req); err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "could not decode the request")
	}
	ip := net.ParseIP(strings.TrimSpace(req.VMIP))
	if ip == nil || ip.To4() == nil {
		return echo.NewHTTPError(http.StatusBadRequest, "vm_ip is not an IPv4 address")
	}

	ctx := c.Request().Context()
	vm, err := h.q.GetVMByClientIP(ctx, db.GetVMByClientIPParams{ClientID: client.ID, VMIP: ip.String()})
	if errors.Is(err, pgx.ErrNoRows) {
		return echo.NewHTTPError(http.StatusNotFound, "no vm on this host has that address")
	}
	if err != nil {
		log.Printf("info: could not find the vm at %s on client %s: %v", ip, clientLabel(client), err)
		return echo.NewHTTPError(http.StatusInternalServerError, "could not find this vm")
	}
	if !vm.CreatedBy.Valid {
		return echo.NewHTTPError(http.StatusNotFound, "this vm has no owner to read on behalf of")
	}
	owner, err := h.q.GetUserByID(ctx, vm.CreatedBy)
	if err != nil {
		return echo.NewHTTPError(http.StatusNotFound, "this vm's owner could not be read")
	}
	token, err := newAccessToken(owner, h.jwtSecret, time.Minute)
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "could not authorise the request")
	}
	auth := "Bearer " + token
	view := h.info.forVM(uuid.UUID(vm.ID.Bytes).String())

	path := "/" + strings.Trim(req.Path, "/")
	switch {
	case path == mcpPath && req.Method == http.MethodPost:
		status, resp := view.rpc(c.Request(), req.Body, auth)
		if resp == nil {
			return c.NoContent(status)
		}
		return c.JSON(status, resp)
	case path == mcpPath:
		return echo.NewHTTPError(http.StatusMethodNotAllowed, "the mcp endpoint takes POST only")
	case req.Method != http.MethodGet:
		return echo.NewHTTPError(http.StatusMethodNotAllowed, "this endpoint is read-only: only GET, and POST /mcp")
	case path == "/":
		return c.JSON(http.StatusOK, view.index())
	}

	_, target, ok := view.target(path, req.Query)
	if !ok {
		return echo.NewHTTPError(http.StatusNotFound, "not one of the routes this vm can read; GET / lists them")
	}
	rec, err := view.dispatch(c.Request(), auth, http.MethodGet, target, nil)
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "could not build the request")
	}
	ctype := rec.Header().Get("Content-Type")
	if ctype == "" {
		ctype = echo.MIMEApplicationJSON
	}
	return c.Blob(rec.Code, ctype, rec.Body.Bytes())
}
