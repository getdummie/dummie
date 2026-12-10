package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	v4 "github.com/aws/aws-sdk-go-v2/aws/signer/v4"
	awsconfig "github.com/aws/aws-sdk-go-v2/config"
)

const (
	assistantOpenAI    = "openai"
	assistantAnthropic = "anthropic"
	assistantBedrock   = "bedrock"
)

const assistantMaxTokens = 8192

var assistantHTTPClient = &http.Client{Timeout: 5 * time.Minute}

// asstBlock and asstMessage mirror the web client's ChatMessage, so stored
// history and streamed events need no translation in the browser.
type asstBlock struct {
	Type      string         `json:"type"`
	Text      string         `json:"text,omitempty"`
	ID        string         `json:"id,omitempty"`
	Name      string         `json:"name,omitempty"`
	Arguments map[string]any `json:"arguments,omitempty"`
}

type asstMessage struct {
	Role         string      `json:"role"`
	Content      []asstBlock `json:"content"`
	ToolCallID   string      `json:"toolCallId,omitempty"`
	ToolName     string      `json:"toolName,omitempty"`
	IsError      bool        `json:"isError,omitempty"`
	StopReason   string      `json:"stopReason,omitempty"`
	ErrorMessage string      `json:"errorMessage,omitempty"`
	Model        string      `json:"model,omitempty"`
	Page         *asstPage   `json:"page,omitempty"`
	Timestamp    int64       `json:"timestamp"`
}

type asstPage struct {
	Path  string `json:"path"`
	Title string `json:"title,omitempty"`
}

func (m asstMessage) text() string {
	var parts []string
	for _, b := range m.Content {
		if b.Type == "text" && strings.TrimSpace(b.Text) != "" {
			parts = append(parts, b.Text)
		}
	}
	return strings.Join(parts, "\n\n")
}

// promptText is what the model reads for a user message: its text, led by the
// console page it was sent from.
func (m asstMessage) promptText() string {
	if m.Page == nil {
		return m.text()
	}
	where := m.Page.Path
	if m.Page.Title != "" {
		where = fmt.Sprintf("%s (%q)", m.Page.Path, m.Page.Title)
	}
	return fmt.Sprintf("<page>%s</page>\n\n%s", where, m.text())
}

func (m asstMessage) toolCalls() []asstBlock {
	var calls []asstBlock
	for _, b := range m.Content {
		if b.Type == "toolCall" {
			calls = append(calls, b)
		}
	}
	return calls
}

type assistantLLM interface {
	complete(ctx context.Context, system string, history []asstMessage, tools []*mcpTool) (asstMessage, error)
}

type assistantSettings struct {
	Format  string
	BaseURL string
	Model   string
	Region  string
	APIKey  string
}

func newAssistantLLM(ctx context.Context, s assistantSettings) (assistantLLM, error) {
	switch s.Format {
	case assistantOpenAI:
		base := strings.TrimRight(s.BaseURL, "/")
		if base == "" {
			base = "https://api.openai.com/v1"
		}
		return &openAIChat{base: base, key: s.APIKey, model: s.Model}, nil
	case assistantAnthropic:
		base := strings.TrimRight(s.BaseURL, "/")
		if base == "" {
			base = "https://api.anthropic.com"
		}
		return &anthropicChat{base: base, key: s.APIKey, model: s.Model}, nil
	case assistantBedrock:
		var opts []func(*awsconfig.LoadOptions) error
		if s.Region != "" {
			opts = append(opts, awsconfig.WithRegion(s.Region))
		}
		cfg, err := awsconfig.LoadDefaultConfig(ctx, opts...)
		if err != nil {
			return nil, fmt.Errorf("could not load AWS credentials: %w", err)
		}
		if cfg.Region == "" {
			return nil, errors.New("no AWS region: set one on the assistant or in the environment")
		}
		base := strings.TrimRight(s.BaseURL, "/")
		if base == "" {
			base = "https://bedrock-runtime." + cfg.Region + ".amazonaws.com"
		}
		return &bedrockChat{base: base, model: s.Model, cfg: cfg}, nil
	}
	return nil, fmt.Errorf("unknown assistant format %q", s.Format)
}

// repairHistory answers tool calls a stopped run never got to, since every
// provider rejects a call without a result.
func repairHistory(history []asstMessage) []asstMessage {
	answered := map[string]bool{}
	for _, m := range history {
		if m.Role == "toolResult" {
			answered[m.ToolCallID] = true
		}
	}
	out := make([]asstMessage, 0, len(history))
	for _, m := range history {
		if m.Role == "assistant" && m.StopReason == "error" && len(m.Content) == 0 {
			continue
		}
		out = append(out, m)
		if m.Role != "assistant" {
			continue
		}
		for _, call := range m.toolCalls() {
			if !answered[call.ID] {
				out = append(out, asstMessage{
					Role: "toolResult", ToolCallID: call.ID, ToolName: call.Name, IsError: true,
					Content: []asstBlock{{Type: "text", Text: "the call was interrupted before it ran"}},
				})
			}
		}
	}
	return out
}

func postLLM(ctx context.Context, req *http.Request) ([]byte, error) {
	resp, err := assistantHTTPClient.Do(req.WithContext(ctx))
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode >= 300 {
		msg := strings.TrimSpace(string(raw))
		if len(msg) > 500 {
			msg = msg[:500] + "…"
		}
		return nil, fmt.Errorf("the model provider answered %d: %s", resp.StatusCode, msg)
	}
	return raw, nil
}

func jsonRequest(ctx context.Context, url string, body any) (*http.Request, []byte, error) {
	raw, err := json.Marshal(body)
	if err != nil {
		return nil, nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(raw))
	if err != nil {
		return nil, nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	return req, raw, nil
}

func parseToolArgs(raw string) map[string]any {
	args := map[string]any{}
	if strings.TrimSpace(raw) != "" {
		_ = json.Unmarshal([]byte(raw), &args)
	}
	return args
}

type openAIChat struct {
	base, key, model string
}

func (o *openAIChat) complete(ctx context.Context, system string, history []asstMessage, tools []*mcpTool) (asstMessage, error) {
	msgs := []map[string]any{{"role": "system", "content": system}}
	for _, m := range history {
		switch m.Role {
		case "user":
			msgs = append(msgs, map[string]any{"role": "user", "content": m.promptText()})
		case "assistant":
			am := map[string]any{"role": "assistant", "content": m.text()}
			var calls []map[string]any
			for _, c := range m.toolCalls() {
				args, _ := json.Marshal(nonNilArgs(c.Arguments))
				calls = append(calls, map[string]any{
					"id": c.ID, "type": "function",
					"function": map[string]any{"name": c.Name, "arguments": string(args)},
				})
			}
			if len(calls) > 0 {
				am["tool_calls"] = calls
			}
			msgs = append(msgs, am)
		case "toolResult":
			msgs = append(msgs, map[string]any{"role": "tool", "tool_call_id": m.ToolCallID, "content": m.text()})
		}
	}
	body := map[string]any{"model": o.model, "messages": msgs}
	if len(tools) > 0 {
		defs := make([]map[string]any, 0, len(tools))
		for _, t := range tools {
			defs = append(defs, map[string]any{"type": "function", "function": map[string]any{
				"name": t.Name, "description": t.Description, "parameters": t.InputSchema,
			}})
		}
		body["tools"] = defs
	}

	req, _, err := jsonRequest(ctx, o.base+"/chat/completions", body)
	if err != nil {
		return asstMessage{}, err
	}
	if o.key != "" {
		req.Header.Set("Authorization", "Bearer "+o.key)
	}
	raw, err := postLLM(ctx, req)
	if err != nil {
		return asstMessage{}, err
	}

	var out struct {
		Choices []struct {
			Message struct {
				Content   *string `json:"content"`
				ToolCalls []struct {
					ID       string `json:"id"`
					Function struct {
						Name      string `json:"name"`
						Arguments string `json:"arguments"`
					} `json:"function"`
				} `json:"tool_calls"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := json.Unmarshal(raw, &out); err != nil || len(out.Choices) == 0 {
		return asstMessage{}, errors.New("the model provider sent a response this server could not read")
	}
	msg := out.Choices[0].Message
	reply := asstMessage{Role: "assistant", Model: o.model, StopReason: "stop"}
	if msg.Content != nil && *msg.Content != "" {
		reply.Content = append(reply.Content, asstBlock{Type: "text", Text: *msg.Content})
	}
	for _, c := range msg.ToolCalls {
		reply.Content = append(reply.Content, asstBlock{Type: "toolCall", ID: c.ID, Name: c.Function.Name, Arguments: parseToolArgs(c.Function.Arguments)})
		reply.StopReason = "toolUse"
	}
	return reply, nil
}

type anthropicChat struct {
	base, key, model string
}

func (a *anthropicChat) complete(ctx context.Context, system string, history []asstMessage, tools []*mcpTool) (asstMessage, error) {
	var msgs []map[string]any
	push := func(role string, blocks ...map[string]any) {
		if n := len(msgs); n > 0 && msgs[n-1]["role"] == role {
			msgs[n-1]["content"] = append(msgs[n-1]["content"].([]map[string]any), blocks...)
			return
		}
		msgs = append(msgs, map[string]any{"role": role, "content": blocks})
	}
	for _, m := range history {
		switch m.Role {
		case "user":
			push("user", map[string]any{"type": "text", "text": nonEmpty(m.promptText())})
		case "assistant":
			blocks := []map[string]any{}
			if t := m.text(); t != "" {
				blocks = append(blocks, map[string]any{"type": "text", "text": t})
			}
			for _, c := range m.toolCalls() {
				blocks = append(blocks, map[string]any{"type": "tool_use", "id": c.ID, "name": c.Name, "input": nonNilArgs(c.Arguments)})
			}
			if len(blocks) == 0 {
				blocks = append(blocks, map[string]any{"type": "text", "text": "(no reply)"})
			}
			push("assistant", blocks...)
		case "toolResult":
			push("user", map[string]any{"type": "tool_result", "tool_use_id": m.ToolCallID, "content": nonEmpty(m.text()), "is_error": m.IsError})
		}
	}
	body := map[string]any{"model": a.model, "max_tokens": assistantMaxTokens, "system": system, "messages": msgs}
	if len(tools) > 0 {
		defs := make([]map[string]any, 0, len(tools))
		for _, t := range tools {
			defs = append(defs, map[string]any{"name": t.Name, "description": t.Description, "input_schema": t.InputSchema})
		}
		defs[len(defs)-1]["cache_control"] = map[string]any{"type": "ephemeral"}
		body["tools"] = defs
	}

	req, _, err := jsonRequest(ctx, a.base+"/v1/messages", body)
	if err != nil {
		return asstMessage{}, err
	}
	req.Header.Set("x-api-key", a.key)
	req.Header.Set("anthropic-version", "2023-06-01")
	raw, err := postLLM(ctx, req)
	if err != nil {
		return asstMessage{}, err
	}

	var out struct {
		Content []struct {
			Type  string         `json:"type"`
			Text  string         `json:"text"`
			ID    string         `json:"id"`
			Name  string         `json:"name"`
			Input map[string]any `json:"input"`
		} `json:"content"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return asstMessage{}, errors.New("the model provider sent a response this server could not read")
	}
	reply := asstMessage{Role: "assistant", Model: a.model, StopReason: "stop"}
	for _, b := range out.Content {
		switch b.Type {
		case "text":
			reply.Content = append(reply.Content, asstBlock{Type: "text", Text: b.Text})
		case "tool_use":
			reply.Content = append(reply.Content, asstBlock{Type: "toolCall", ID: b.ID, Name: b.Name, Arguments: nonNilArgs(b.Input)})
			reply.StopReason = "toolUse"
		}
	}
	return reply, nil
}

// bedrockChat speaks the Converse API, which takes one shape for every model
// on Bedrock, and signs with whatever the default AWS credential chain finds.
type bedrockChat struct {
	base, model string
	cfg         aws.Config
}

func (b *bedrockChat) complete(ctx context.Context, system string, history []asstMessage, tools []*mcpTool) (asstMessage, error) {
	var msgs []map[string]any
	push := func(role string, blocks ...map[string]any) {
		if n := len(msgs); n > 0 && msgs[n-1]["role"] == role {
			msgs[n-1]["content"] = append(msgs[n-1]["content"].([]map[string]any), blocks...)
			return
		}
		msgs = append(msgs, map[string]any{"role": role, "content": blocks})
	}
	for _, m := range history {
		switch m.Role {
		case "user":
			push("user", map[string]any{"text": nonEmpty(m.promptText())})
		case "assistant":
			blocks := []map[string]any{}
			if t := m.text(); t != "" {
				blocks = append(blocks, map[string]any{"text": t})
			}
			for _, c := range m.toolCalls() {
				blocks = append(blocks, map[string]any{"toolUse": map[string]any{"toolUseId": c.ID, "name": c.Name, "input": nonNilArgs(c.Arguments)}})
			}
			if len(blocks) == 0 {
				blocks = append(blocks, map[string]any{"text": "(no reply)"})
			}
			push("assistant", blocks...)
		case "toolResult":
			status := "success"
			if m.IsError {
				status = "error"
			}
			push("user", map[string]any{"toolResult": map[string]any{
				"toolUseId": m.ToolCallID, "status": status,
				"content": []map[string]any{{"text": nonEmpty(m.text())}},
			}})
		}
	}
	body := map[string]any{
		"messages":        msgs,
		"system":          []map[string]any{{"text": system}},
		"inferenceConfig": map[string]any{"maxTokens": assistantMaxTokens},
	}
	if len(tools) > 0 {
		defs := make([]map[string]any, 0, len(tools))
		for _, t := range tools {
			defs = append(defs, map[string]any{"toolSpec": map[string]any{
				"name": t.Name, "description": t.Description, "inputSchema": map[string]any{"json": t.InputSchema},
			}})
		}
		body["toolConfig"] = map[string]any{"tools": defs}
	}

	req, raw, err := jsonRequest(ctx, b.base+"/model/"+url.PathEscape(b.model)+"/converse", body)
	if err != nil {
		return asstMessage{}, err
	}
	creds, err := b.cfg.Credentials.Retrieve(ctx)
	if err != nil {
		return asstMessage{}, fmt.Errorf("could not load AWS credentials: %w", err)
	}
	sum := sha256.Sum256(raw)
	if err := v4.NewSigner().SignHTTP(ctx, creds, req, hex.EncodeToString(sum[:]), "bedrock", b.cfg.Region, time.Now()); err != nil {
		return asstMessage{}, fmt.Errorf("could not sign the bedrock request: %w", err)
	}
	resp, err := postLLM(ctx, req)
	if err != nil {
		return asstMessage{}, err
	}

	var out struct {
		Output struct {
			Message struct {
				Content []struct {
					Text    *string `json:"text"`
					ToolUse *struct {
						ToolUseID string         `json:"toolUseId"`
						Name      string         `json:"name"`
						Input     map[string]any `json:"input"`
					} `json:"toolUse"`
				} `json:"content"`
			} `json:"message"`
		} `json:"output"`
	}
	if err := json.Unmarshal(resp, &out); err != nil {
		return asstMessage{}, errors.New("bedrock sent a response this server could not read")
	}
	reply := asstMessage{Role: "assistant", Model: b.model, StopReason: "stop"}
	for _, c := range out.Output.Message.Content {
		switch {
		case c.Text != nil:
			reply.Content = append(reply.Content, asstBlock{Type: "text", Text: *c.Text})
		case c.ToolUse != nil:
			reply.Content = append(reply.Content, asstBlock{Type: "toolCall", ID: c.ToolUse.ToolUseID, Name: c.ToolUse.Name, Arguments: nonNilArgs(c.ToolUse.Input)})
			reply.StopReason = "toolUse"
		}
	}
	return reply, nil
}

func nonNilArgs(m map[string]any) map[string]any {
	if m == nil {
		return map[string]any{}
	}
	return m
}

func nonEmpty(s string) string {
	if strings.TrimSpace(s) == "" {
		return "(empty)"
	}
	return s
}
