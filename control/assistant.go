package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/labstack/echo/v5"

	"control/internal/db"
)

const (
	assistantMaxSteps     = 25
	assistantMaxToolChars = 40000
	assistantMaxPrompt    = 20000
	assistantTitleLen     = 60
	assistantMaxPagePath  = 512
	assistantMaxPageTitle = 200
)

var assistantKeyAAD = []byte("assistant|global")

type AssistantHandler struct {
	q      *db.Queries
	cfg    authConfig
	mcp    *mcpServer
	sealer *llmSealer

	mu      sync.Mutex
	running map[string]bool
}

func newAssistantHandler(q *db.Queries, cfg authConfig, mcp *mcpServer, sealer *llmSealer) *AssistantHandler {
	return &AssistantHandler{q: q, cfg: cfg, mcp: mcp, sealer: sealer, running: map[string]bool{}}
}

func assistantDenyPAT(next echo.HandlerFunc) echo.HandlerFunc {
	return func(c *echo.Context) error {
		if m, _ := c.Get("auth").(string); m == "pat" {
			return echo.NewHTTPError(http.StatusForbidden, "the assistant is only available from a signed-in session")
		}
		return next(c)
	}
}

type assistantConfigDTO struct {
	Configured  bool   `json:"configured"`
	Enabled     bool   `json:"enabled"`
	Format      string `json:"format"`
	BaseURL     string `json:"base_url"`
	Model       string `json:"model"`
	Region      string `json:"region"`
	KeySet      bool   `json:"key_set"`
	SealerReady bool   `json:"sealer_ready"`
	UpdatedAt   string `json:"updated_at,omitempty"`
}

func (h *AssistantHandler) loadConfig(ctx context.Context) (db.AssistantConfig, bool, error) {
	row, err := h.q.GetAssistantConfig(ctx)
	if errors.Is(err, pgx.ErrNoRows) {
		return db.AssistantConfig{}, false, nil
	}
	return row, err == nil, err
}

func assistantUsable(row db.AssistantConfig) bool {
	return row.Enabled && row.Model != "" && (row.Format == assistantBedrock || len(row.SealedKey) > 0)
}

func (h *AssistantHandler) settingsFor(row db.AssistantConfig) (assistantSettings, error) {
	s := assistantSettings{Format: row.Format, BaseURL: row.BaseURL, Model: row.Model, Region: row.Region}
	if len(row.SealedKey) > 0 {
		if h.sealer == nil {
			return s, errors.New("LLM_KEY_ENCRYPTION_KEY is not set, so the assistant's key cannot be read")
		}
		key, err := h.sealer.open(row.SealedKey, assistantKeyAAD)
		if err != nil {
			return s, errors.New("the assistant's key could not be decrypted")
		}
		s.APIKey = key
	}
	return s, nil
}

// @Summary     The in-app assistant's model configuration
// @Tags        admin
// @Produce     json
// @Router      /admin/assistant [get]
func (h *AssistantHandler) GetConfig(c *echo.Context) error {
	row, ok, err := h.loadConfig(c.Request().Context())
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "could not read the assistant configuration")
	}
	d := assistantConfigDTO{Configured: ok, Format: assistantOpenAI, SealerReady: h.sealer != nil}
	if ok {
		d.Enabled, d.Format, d.BaseURL, d.Model, d.Region = row.Enabled, row.Format, row.BaseURL, row.Model, row.Region
		d.KeySet = len(row.SealedKey) > 0
		d.UpdatedAt = row.UpdatedAt.Time.Format(time.RFC3339)
	}
	return c.JSON(http.StatusOK, d)
}

type putAssistantConfigReq struct {
	Enabled bool   `json:"enabled"`
	Format  string `json:"format"`
	BaseURL string `json:"base_url"`
	Model   string `json:"model"`
	Region  string `json:"region"`
	APIKey  string `json:"api_key"`
}

// @Summary     Configure the in-app assistant
// @Description Leave api_key empty to keep the stored one. Bedrock signs with the control server's own AWS credentials, so it stores no key.
// @Tags        admin
// @Accept      json
// @Produce     json
// @Param       body body putAssistantConfigReq true "the model to use"
// @Router      /admin/assistant [put]
func (h *AssistantHandler) PutConfig(c *echo.Context) error {
	ctx := c.Request().Context()
	by, err := callerID(c)
	if err != nil {
		return echo.NewHTTPError(http.StatusUnauthorized, "not signed in")
	}
	var req putAssistantConfigReq
	if err := c.Bind(&req); err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "invalid request body")
	}
	req.Format = strings.TrimSpace(req.Format)
	req.BaseURL = strings.TrimSpace(req.BaseURL)
	req.Model = strings.TrimSpace(req.Model)
	req.Region = strings.TrimSpace(req.Region)
	req.APIKey = strings.TrimSpace(req.APIKey)

	switch req.Format {
	case assistantOpenAI, assistantAnthropic, assistantBedrock:
	default:
		return echo.NewHTTPError(http.StatusBadRequest, "format must be openai, anthropic or bedrock")
	}
	if req.Model == "" {
		return echo.NewHTTPError(http.StatusBadRequest, "a model is required")
	}
	if req.BaseURL != "" {
		u, err := url.Parse(req.BaseURL)
		if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
			return echo.NewHTTPError(http.StatusBadRequest, "base url must be an http or https url")
		}
	}

	existing, _, err := h.loadConfig(ctx)
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "could not read the assistant configuration")
	}
	sealed := existing.SealedKey
	switch {
	case req.Format == assistantBedrock:
		sealed = nil
	case req.APIKey != "":
		if h.sealer == nil {
			return echo.NewHTTPError(http.StatusServiceUnavailable, "set LLM_KEY_ENCRYPTION_KEY on the control server before storing a key")
		}
		if sealed, err = h.sealer.seal(req.APIKey, assistantKeyAAD); err != nil {
			return echo.NewHTTPError(http.StatusInternalServerError, "could not encrypt the key")
		}
	}
	if req.Enabled && req.Format == assistantAnthropic && len(sealed) == 0 {
		return echo.NewHTTPError(http.StatusBadRequest, "an api key is required for anthropic")
	}
	if req.Enabled && req.Format == assistantOpenAI && len(sealed) == 0 && req.BaseURL == "" {
		return echo.NewHTTPError(http.StatusBadRequest, "an api key is required for the default openai endpoint")
	}

	if _, err := h.q.UpsertAssistantConfig(ctx, db.UpsertAssistantConfigParams{
		Enabled: req.Enabled, Format: req.Format, BaseURL: req.BaseURL, Model: req.Model,
		Region: req.Region, SealedKey: sealed, UpdatedBy: by,
	}); err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "could not save the assistant configuration")
	}
	return h.GetConfig(c)
}

// @Summary     Remove the in-app assistant's configuration
// @Tags        admin
// @Router      /admin/assistant [delete]
func (h *AssistantHandler) DeleteConfig(c *echo.Context) error {
	if _, err := h.q.DeleteAssistantConfig(c.Request().Context()); err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "could not remove the assistant configuration")
	}
	return c.NoContent(http.StatusNoContent)
}

// @Summary     Send the assistant's model a one-line prompt
// @Description Checks the saved configuration end to end without tools.
// @Tags        admin
// @Produce     json
// @Router      /admin/assistant/test [post]
func (h *AssistantHandler) TestConfig(c *echo.Context) error {
	ctx := c.Request().Context()
	row, ok, err := h.loadConfig(ctx)
	if err != nil || !ok {
		return echo.NewHTTPError(http.StatusNotFound, "save a configuration first")
	}
	s, err := h.settingsFor(row)
	if err != nil {
		return echo.NewHTTPError(http.StatusServiceUnavailable, err.Error())
	}
	llm, err := newAssistantLLM(ctx, s)
	if err != nil {
		return echo.NewHTTPError(http.StatusBadGateway, err.Error())
	}
	ping := []asstMessage{{Role: "user", Content: []asstBlock{{Type: "text", Text: "Reply with the single word: ok"}}}}
	reply, err := llm.complete(ctx, "You are a connectivity check.", ping, nil)
	if err != nil {
		return echo.NewHTTPError(http.StatusBadGateway, err.Error())
	}
	return c.JSON(http.StatusOK, map[string]string{"reply": reply.text()})
}

// @Summary     Whether the assistant is available
// @Tags        assistant
// @Produce     json
// @Router      /assistant [get]
func (h *AssistantHandler) Status(c *echo.Context) error {
	row, ok, err := h.loadConfig(c.Request().Context())
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "could not read the assistant configuration")
	}
	enabled := ok && assistantUsable(row)
	d := map[string]any{"enabled": enabled}
	if enabled {
		d["model"] = row.Model
	}
	return c.JSON(http.StatusOK, d)
}

type assistantConversationDTO struct {
	ID        string `json:"id"`
	Title     string `json:"title"`
	CreatedAt string `json:"created_at"`
	UpdatedAt string `json:"updated_at"`
}

func toAssistantConversationDTO(r db.AssistantConversation) assistantConversationDTO {
	return assistantConversationDTO{
		ID:        uuid.UUID(r.ID.Bytes).String(),
		Title:     r.Title,
		CreatedAt: r.CreatedAt.Time.Format(time.RFC3339),
		UpdatedAt: r.UpdatedAt.Time.Format(time.RFC3339),
	}
}

func assistantTitle(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	if utf8.RuneCountInString(s) <= assistantTitleLen {
		return s
	}
	return string([]rune(s)[:assistantTitleLen-1]) + "…"
}

// @Summary     Your assistant conversations
// @Tags        assistant
// @Produce     json
// @Router      /assistant/conversations [get]
func (h *AssistantHandler) ListConversations(c *echo.Context) error {
	owner, err := callerID(c)
	if err != nil {
		return echo.NewHTTPError(http.StatusUnauthorized, "not signed in")
	}
	rows, err := h.q.ListAssistantConversations(c.Request().Context(), owner)
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "could not list your conversations")
	}
	items := make([]assistantConversationDTO, 0, len(rows))
	for _, r := range rows {
		items = append(items, toAssistantConversationDTO(r))
	}
	return c.JSON(http.StatusOK, map[string]any{"items": items})
}

type assistantTitleReq struct {
	Title string `json:"title"`
}

// @Summary     Start an assistant conversation
// @Tags        assistant
// @Accept      json
// @Produce     json
// @Param       body body assistantTitleReq false "an optional title"
// @Router      /assistant/conversations [post]
func (h *AssistantHandler) CreateConversation(c *echo.Context) error {
	owner, err := callerID(c)
	if err != nil {
		return echo.NewHTTPError(http.StatusUnauthorized, "not signed in")
	}
	var req assistantTitleReq
	_ = c.Bind(&req)
	row, err := h.q.CreateAssistantConversation(c.Request().Context(), db.CreateAssistantConversationParams{
		UserID: owner, Title: assistantTitle(req.Title),
	})
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "could not start a conversation")
	}
	return c.JSON(http.StatusCreated, toAssistantConversationDTO(row))
}

func (h *AssistantHandler) ownConversation(c *echo.Context) (db.AssistantConversation, error) {
	owner, err := callerID(c)
	if err != nil {
		return db.AssistantConversation{}, echo.NewHTTPError(http.StatusUnauthorized, "not signed in")
	}
	id, err := parseUUID(c.Param("id"))
	if err != nil {
		return db.AssistantConversation{}, echo.NewHTTPError(http.StatusBadRequest, "invalid conversation id")
	}
	row, err := h.q.GetAssistantConversation(c.Request().Context(), db.GetAssistantConversationParams{ID: id, UserID: owner})
	if errors.Is(err, pgx.ErrNoRows) {
		return row, echo.NewHTTPError(http.StatusNotFound, "conversation not found")
	}
	if err != nil {
		return row, echo.NewHTTPError(http.StatusInternalServerError, "could not read the conversation")
	}
	return row, nil
}

func (h *AssistantHandler) history(ctx context.Context, conv db.AssistantConversation) ([]asstMessage, error) {
	rows, err := h.q.ListAssistantMessages(ctx, conv.ID)
	if err != nil {
		return nil, err
	}
	out := make([]asstMessage, 0, len(rows))
	for _, raw := range rows {
		var m asstMessage
		if json.Unmarshal(raw, &m) == nil {
			out = append(out, m)
		}
	}
	return out, nil
}

// @Summary     One assistant conversation with its messages
// @Tags        assistant
// @Produce     json
// @Param       id path string true "conversation id" format(uuid)
// @Router      /assistant/conversations/{id} [get]
func (h *AssistantHandler) GetConversation(c *echo.Context) error {
	conv, err := h.ownConversation(c)
	if err != nil {
		return err
	}
	msgs, err := h.history(c.Request().Context(), conv)
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "could not read the conversation")
	}
	return c.JSON(http.StatusOK, map[string]any{
		"conversation": toAssistantConversationDTO(conv),
		"messages":     msgs,
		"running":      h.isRunning(conv),
	})
}

// @Summary     Rename an assistant conversation
// @Tags        assistant
// @Accept      json
// @Produce     json
// @Param       id path string true "conversation id" format(uuid)
// @Param       body body assistantTitleReq true "the new title"
// @Router      /assistant/conversations/{id} [patch]
func (h *AssistantHandler) RenameConversation(c *echo.Context) error {
	conv, err := h.ownConversation(c)
	if err != nil {
		return err
	}
	var req assistantTitleReq
	if err := c.Bind(&req); err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "invalid request body")
	}
	title := strings.Join(strings.Fields(req.Title), " ")
	if title == "" || utf8.RuneCountInString(title) > 200 {
		return echo.NewHTTPError(http.StatusBadRequest, "a title must be 1 to 200 characters")
	}
	row, err := h.q.RenameAssistantConversation(c.Request().Context(), db.RenameAssistantConversationParams{
		ID: conv.ID, UserID: conv.UserID, Title: title,
	})
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "could not rename the conversation")
	}
	return c.JSON(http.StatusOK, toAssistantConversationDTO(row))
}

// @Summary     Delete an assistant conversation
// @Tags        assistant
// @Param       id path string true "conversation id" format(uuid)
// @Router      /assistant/conversations/{id} [delete]
func (h *AssistantHandler) DeleteConversation(c *echo.Context) error {
	conv, err := h.ownConversation(c)
	if err != nil {
		return err
	}
	if h.isRunning(conv) {
		return echo.NewHTTPError(http.StatusConflict, "stop the assistant before deleting this conversation")
	}
	if _, err := h.q.DeleteAssistantConversation(c.Request().Context(), db.DeleteAssistantConversationParams{
		ID: conv.ID, UserID: conv.UserID,
	}); err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "could not delete the conversation")
	}
	return c.NoContent(http.StatusNoContent)
}

func (h *AssistantHandler) isRunning(conv db.AssistantConversation) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.running[uuid.UUID(conv.ID.Bytes).String()]
}

func (h *AssistantHandler) claim(conv db.AssistantConversation) (func(), bool) {
	key := uuid.UUID(conv.ID.Bytes).String()
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.running[key] {
		return nil, false
	}
	h.running[key] = true
	return func() {
		h.mu.Lock()
		delete(h.running, key)
		h.mu.Unlock()
	}, true
}

func assistantSystemPrompt(u db.User) string {
	return fmt.Sprintf(`You are the assistant built into dummie, a self-service platform for running microVMs.
You act as the user %q through tools; each tool calls one route of the dummie API with that user's permissions and runs as soon as you call it.
A user message may start with <page>path ("title")</page>: the console page the user was on when they sent it. Console paths mirror API routes, so /vms/{id} is the VM with that id; read "this", "it" or "here" as that page's subject and look it up with tools.
Look things up with tools rather than guessing ids or state. Before destroying, deleting or revoking anything, make sure the user asked for exactly that.
Answer concisely in GitHub-flavored markdown, and use tables when listing several things.
Today is %s.`, u.Username, time.Now().UTC().Format("Monday, 2 January 2006"))
}

type assistantSendReq struct {
	Text string    `json:"text"`
	Page *asstPage `json:"page,omitempty"`
}

func cleanAssistantPage(p *asstPage) *asstPage {
	if p == nil {
		return nil
	}
	path := strings.TrimSpace(p.Path)
	if !strings.HasPrefix(path, "/") || len(path) > assistantMaxPagePath || strings.ContainsAny(path, "<>\r\n") {
		return nil
	}
	title := strings.Join(strings.Fields(p.Title), " ")
	title = strings.NewReplacer("<", "", ">", "").Replace(title)
	if utf8.RuneCountInString(title) > assistantMaxPageTitle {
		title = string([]rune(title)[:assistantMaxPageTitle])
	}
	return &asstPage{Path: path, Title: title}
}

// @Summary     Send a message to the assistant
// @Description Streams the run as server-sent events: the user's message, each model reply and each tool call as it starts and ends, then agent_settled.
// @Tags        assistant
// @Accept      json
// @Produce     text/event-stream
// @Param       id path string true "conversation id" format(uuid)
// @Param       body body assistantSendReq true "the message, and optionally the console page it was sent from"
// @Router      /assistant/conversations/{id}/messages [post]
func (h *AssistantHandler) Send(c *echo.Context) error {
	ctx := c.Request().Context()
	conv, err := h.ownConversation(c)
	if err != nil {
		return err
	}
	var req assistantSendReq
	if err := c.Bind(&req); err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "invalid request body")
	}
	req.Text = strings.TrimSpace(req.Text)
	if req.Text == "" {
		return echo.NewHTTPError(http.StatusBadRequest, "a message is required")
	}
	if len(req.Text) > assistantMaxPrompt {
		return echo.NewHTTPError(http.StatusBadRequest, "that message is too long")
	}

	row, ok, err := h.loadConfig(ctx)
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "could not read the assistant configuration")
	}
	if !ok || !assistantUsable(row) {
		return echo.NewHTTPError(http.StatusServiceUnavailable, "the assistant is not configured")
	}
	settings, err := h.settingsFor(row)
	if err != nil {
		return echo.NewHTTPError(http.StatusServiceUnavailable, err.Error())
	}
	llm, err := newAssistantLLM(ctx, settings)
	if err != nil {
		return echo.NewHTTPError(http.StatusServiceUnavailable, err.Error())
	}
	user, err := h.q.GetUserByID(ctx, conv.UserID)
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "could not read your account")
	}
	history, err := h.history(ctx, conv)
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "could not read the conversation")
	}

	release, ok := h.claim(conv)
	if !ok {
		return echo.NewHTTPError(http.StatusConflict, "the assistant is already answering in this conversation")
	}
	defer release()

	// Writes outlive a closed panel, so what already happened is kept.
	store := context.WithoutCancel(ctx)
	if conv.Title == "" {
		_, _ = h.q.RenameAssistantConversation(store, db.RenameAssistantConversationParams{
			ID: conv.ID, UserID: conv.UserID, Title: assistantTitle(req.Text),
		})
	}
	defer func() { _ = h.q.TouchAssistantConversation(store, conv.ID) }()

	w := c.Response()
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	rc := http.NewResponseController(w)
	emit := func(ev map[string]any) {
		b, _ := json.Marshal(ev)
		_, _ = fmt.Fprintf(w, "data: %s\n\n", b)
		_ = rc.Flush()
	}
	keep := func(m asstMessage) asstMessage {
		if m.Timestamp == 0 {
			m.Timestamp = time.Now().UnixMilli()
		}
		history = append(history, m)
		if raw, err := json.Marshal(m); err == nil {
			_ = h.q.AddAssistantMessage(store, db.AddAssistantMessageParams{ConversationID: conv.ID, Message: raw})
		}
		emit(map[string]any{"type": "message_end", "message": m})
		return m
	}

	emit(map[string]any{"type": "agent_start"})
	defer emit(map[string]any{"type": "agent_settled"})
	keep(asstMessage{Role: "user", Content: []asstBlock{{Type: "text", Text: req.Text}}, Page: cleanAssistantPage(req.Page)})

	system := assistantSystemPrompt(user)
	for step := 0; ; step++ {
		if step == assistantMaxSteps {
			keep(asstMessage{Role: "assistant", StopReason: "error", ErrorMessage: fmt.Sprintf("stopped after %d steps; ask again to carry on", assistantMaxSteps)})
			return nil
		}
		reply, err := llm.complete(ctx, system, repairHistory(history), h.mcp.tools)
		if ctx.Err() != nil {
			keep(asstMessage{Role: "assistant", StopReason: "aborted", Model: row.Model})
			return nil
		}
		if err != nil {
			keep(asstMessage{Role: "assistant", StopReason: "error", ErrorMessage: err.Error(), Model: row.Model})
			return nil
		}
		reply = keep(reply)
		calls := reply.toolCalls()
		if len(calls) == 0 {
			return nil
		}
		for _, call := range calls {
			emit(map[string]any{"type": "tool_execution_start", "toolCallId": call.ID})
			result := h.runTool(c.Request(), user, call)
			keep(result)
			emit(map[string]any{
				"type": "tool_execution_end", "toolCallId": call.ID, "isError": result.IsError,
				"result": map[string]any{"content": result.Content},
			})
			if ctx.Err() != nil {
				keep(asstMessage{Role: "assistant", StopReason: "aborted", Model: row.Model})
				return nil
			}
		}
	}
}

func (h *AssistantHandler) runTool(orig *http.Request, user db.User, call asstBlock) asstMessage {
	out := asstMessage{Role: "toolResult", ToolCallID: call.ID, ToolName: call.Name}
	fail := func(msg string) asstMessage {
		out.IsError = true
		out.Content = []asstBlock{{Type: "text", Text: msg}}
		return out
	}
	t := h.mcp.byName[call.Name]
	if t == nil {
		return fail("there is no tool called " + call.Name)
	}
	token, err := newAccessToken(user, h.cfg.jwtSecret, 5*time.Minute)
	if err != nil {
		return fail("could not authorise the call")
	}
	res := h.mcp.call(orig, "Bearer "+token, t, nonNilArgs(call.Arguments))
	if isErr, _ := res["isError"].(bool); isErr {
		out.IsError = true
	}
	if content, ok := res["content"].([]map[string]any); ok && len(content) > 0 {
		text, _ := content[0]["text"].(string)
		if len(text) > assistantMaxToolChars {
			text = text[:assistantMaxToolChars] + "\n… (truncated)"
		}
		out.Content = []asstBlock{{Type: "text", Text: text}}
	}
	return out
}
