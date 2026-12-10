package main

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/credentials"
)

var assistantTestHistory = []asstMessage{
	{Role: "user", Content: []asstBlock{{Type: "text", Text: "list my vms"}}},
	{Role: "assistant", StopReason: "toolUse", Content: []asstBlock{{Type: "toolCall", ID: "call_1", Name: "get_vms", Arguments: map[string]any{"limit": 5.0}}}},
	{Role: "toolResult", ToolCallID: "call_1", ToolName: "get_vms", Content: []asstBlock{{Type: "text", Text: `{"items":[]}`}}},
}

var assistantTestTools = []*mcpTool{{Name: "get_vms", Description: "List your VMs", InputSchema: map[string]any{"type": "object", "properties": map[string]any{}}}}

func fakeLLM(t *testing.T, check func(r *http.Request, body map[string]any), reply string) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		var body map[string]any
		if err := json.Unmarshal(raw, &body); err != nil {
			t.Errorf("request body is not json: %v", err)
		}
		check(r, body)
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, reply)
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestOpenAIChatRoundTrip(t *testing.T) {
	srv := fakeLLM(t, func(r *http.Request, body map[string]any) {
		if r.URL.Path != "/v1/chat/completions" || r.Header.Get("Authorization") != "Bearer k" {
			t.Errorf("path=%s auth=%q", r.URL.Path, r.Header.Get("Authorization"))
		}
		msgs := body["messages"].([]any)
		if len(msgs) != 4 || msgs[0].(map[string]any)["role"] != "system" || msgs[3].(map[string]any)["role"] != "tool" {
			t.Errorf("messages = %v", msgs)
		}
		call := msgs[2].(map[string]any)["tool_calls"].([]any)[0].(map[string]any)["function"].(map[string]any)
		if call["arguments"] != `{"limit":5}` {
			t.Errorf("arguments = %v", call["arguments"])
		}
	}, `{"choices":[{"message":{"content":"none","tool_calls":[{"id":"c2","function":{"name":"get_vms","arguments":"{\"limit\":1}"}}]}}]}`)

	llm := &openAIChat{base: srv.URL + "/v1", key: "k", model: "m"}
	reply, err := llm.complete(context.Background(), "sys", assistantTestHistory, assistantTestTools)
	if err != nil {
		t.Fatal(err)
	}
	calls := reply.toolCalls()
	if reply.text() != "none" || len(calls) != 1 || calls[0].Arguments["limit"] != 1.0 || reply.StopReason != "toolUse" {
		t.Errorf("reply = %+v", reply)
	}
}

func TestAnthropicChatRoundTrip(t *testing.T) {
	srv := fakeLLM(t, func(r *http.Request, body map[string]any) {
		if r.URL.Path != "/v1/messages" || r.Header.Get("x-api-key") != "k" || r.Header.Get("anthropic-version") == "" {
			t.Errorf("path=%s headers=%v", r.URL.Path, r.Header)
		}
		msgs := body["messages"].([]any)
		if len(msgs) != 3 {
			t.Fatalf("messages = %v", msgs)
		}
		last := msgs[2].(map[string]any)["content"].([]any)[0].(map[string]any)
		if last["type"] != "tool_result" || last["tool_use_id"] != "call_1" {
			t.Errorf("tool result = %v", last)
		}
		if body["system"] != "sys" {
			t.Errorf("system = %v", body["system"])
		}
	}, `{"content":[{"type":"text","text":"done"}],"stop_reason":"end_turn"}`)

	llm := &anthropicChat{base: srv.URL, key: "k", model: "m"}
	reply, err := llm.complete(context.Background(), "sys", assistantTestHistory, assistantTestTools)
	if err != nil {
		t.Fatal(err)
	}
	if reply.text() != "done" || reply.StopReason != "stop" {
		t.Errorf("reply = %+v", reply)
	}
}

func TestBedrockChatSignsAndParses(t *testing.T) {
	srv := fakeLLM(t, func(r *http.Request, body map[string]any) {
		if r.URL.Path != "/model/anthropic.claude-x/converse" {
			t.Errorf("path = %s", r.URL.Path)
		}
		if !strings.HasPrefix(r.Header.Get("Authorization"), "AWS4-HMAC-SHA256") {
			t.Errorf("request was not signed: %q", r.Header.Get("Authorization"))
		}
		if _, ok := body["toolConfig"]; !ok {
			t.Error("toolConfig missing")
		}
	}, `{"output":{"message":{"role":"assistant","content":[{"toolUse":{"toolUseId":"t1","name":"get_vms","input":{}}}]}},"stopReason":"tool_use"}`)

	cfg := aws.Config{Region: "us-east-1", Credentials: credentials.NewStaticCredentialsProvider("AKID", "SECRET", "")}
	llm := &bedrockChat{base: srv.URL, model: "anthropic.claude-x", cfg: cfg}
	reply, err := llm.complete(context.Background(), "sys", assistantTestHistory, assistantTestTools)
	if err != nil {
		t.Fatal(err)
	}
	if calls := reply.toolCalls(); len(calls) != 1 || calls[0].ID != "t1" {
		t.Errorf("reply = %+v", reply)
	}
}

func TestRepairHistoryAnswersOrphanedCalls(t *testing.T) {
	h := []asstMessage{
		{Role: "user", Content: []asstBlock{{Type: "text", Text: "hi"}}},
		{Role: "assistant", Content: []asstBlock{{Type: "toolCall", ID: "a", Name: "get_vms"}}},
		{Role: "assistant", StopReason: "error", ErrorMessage: "boom"},
		{Role: "user", Content: []asstBlock{{Type: "text", Text: "again"}}},
	}
	out := repairHistory(h)
	if len(out) != 4 || out[2].Role != "toolResult" || out[2].ToolCallID != "a" || !out[2].IsError {
		t.Errorf("repaired = %+v", out)
	}
}

func TestLLMProviderErrorsSurface(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"error":"bad key"}`, http.StatusUnauthorized)
	}))
	defer srv.Close()
	llm := &openAIChat{base: srv.URL, key: "k", model: "m"}
	if _, err := llm.complete(context.Background(), "sys", assistantTestHistory, nil); err == nil || !strings.Contains(err.Error(), "401") {
		t.Errorf("err = %v, want the provider's 401", err)
	}
}

func TestAssistantPageContext(t *testing.T) {
	m := asstMessage{Role: "user", Content: []asstBlock{{Type: "text", Text: "how much ram"}}}
	if got := m.promptText(); got != "how much ram" {
		t.Fatalf("without a page: %q", got)
	}
	m.Page = cleanAssistantPage(&asstPage{Path: " /vms/abc ", Title: "  dev\n<box>  "})
	want := "<page>/vms/abc (\"dev box\")</page>\n\nhow much ram"
	if got := m.promptText(); got != want {
		t.Fatalf("with a page: got %q, want %q", got, want)
	}
	for _, p := range []*asstPage{nil, {Path: "vms/abc"}, {Path: "/vms/</page>"}, {Path: "/" + strings.Repeat("a", assistantMaxPagePath)}} {
		if cleanAssistantPage(p) != nil {
			t.Fatalf("page %+v should be dropped", p)
		}
	}
}
