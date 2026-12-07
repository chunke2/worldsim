package llm

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"worldsim/internal/config"
)

func TestNormalizeMessagesForProviderMergesAdjacentPlainUsers(t *testing.T) {
	in := []Message{
		{Role: "system", Content: "sys"},
		{Role: "user", Content: "first"},
		{Role: "assistant", Content: "call", ToolCalls: []ToolCall{{ID: "1"}}},
		{Role: "user", Content: "[tool_result] chapter body"},
		{Role: "user", Content: "retry 1"},
		{Role: "user", Content: "   "},
		{Role: "user", Content: "retry 2"},
	}

	got := normalizeMessagesForProvider(in)
	if len(got) != 4 {
		t.Fatalf("expected 4 normalized messages, got %d: %+v", len(got), got)
	}
	if got[0].Role != "system" || got[1].Role != "user" || got[2].Role != "assistant" || got[3].Role != "user" {
		t.Fatalf("unexpected roles after normalization: %+v", got)
	}
	wantMerged := "[tool_result] chapter body\n\nretry 1\n\nretry 2"
	if got[3].Content != wantMerged {
		t.Fatalf("merged user content = %q, want %q", got[3].Content, wantMerged)
	}
	if in[3].Content != "[tool_result] chapter body" {
		t.Fatalf("input slice mutated unexpectedly: %q", in[3].Content)
	}
}

func TestCallAPIStreamAndSyncWithNativeToolCalls(t *testing.T) {
	streamSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprintln(w, `data: {"choices":[{"delta":{"tool_calls":[{"index":0,"id":"call_g1","type":"function","extra_content":{"google":{"thought_signature":"sig123"}},"function":{"name":"revise_chapter","arguments":"{\"num\":2,"}}]}}]}`)
		fmt.Fprintln(w, `data: {"choices":[{"delta":{"tool_calls":[{"index":0,"function":{"arguments":"\"feedback\":\"ok\"}"}}]},"finish_reason":"tool_calls"}]}`)
		fmt.Fprintln(w, `data: [DONE]`)
	}))
	defer streamSrv.Close()

	cfg := &config.APIConfig{
		BaseURL:            streamSrv.URL,
		URLStrict:          true,
		Model:              "gemini-4-hydrogen",
		HTTPTimeoutSeconds: 10,
	}
	tools := []Tool{{
		Type:     "function",
		Function: ToolFunction{Name: "revise_chapter", Description: "revise"},
	}}
	res, err := CallAPIStreamMessagesWithTools(context.Background(), cfg, []Message{{Role: "user", Content: "hi"}}, tools, nil)
	if err != nil {
		t.Fatalf("CallAPIStreamMessagesWithTools failed: %v", err)
	}
	if len(res.ToolCalls) != 1 {
		t.Fatalf("expected 1 streamed tool call, got %d", len(res.ToolCalls))
	}
	tc := res.ToolCalls[0]
	if tc.ID != "call_g1" || tc.Function.Name != "revise_chapter" || tc.Function.Arguments != `{"num":2,"feedback":"ok"}` {
		t.Fatalf("unexpected streamed tool call: %+v", tc)
	}
	if string(tc.ExtraContent) != `{"google":{"thought_signature":"sig123"}}` {
		t.Fatalf("extra_content lost in stream assembly: %s", string(tc.ExtraContent))
	}

	syncSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"choices":[{"finish_reason":"tool_calls","message":{"role":"assistant","content":"","tool_calls":[{"id":"call_g2","type":"function","extra_content":{"google":{"thought_signature":"sig456"}},"function":{"name":"read_chapter","arguments":"{\"num\":2}"}}]}}]}`)
	}))
	defer syncSrv.Close()

	syncCfg := &config.APIConfig{
		BaseURL:            syncSrv.URL,
		URLStrict:          true,
		Model:              "gemini-4-hydrogen",
		HTTPTimeoutSeconds: 10,
	}
	syncRes, err := CallAPIMessagesSyncWithTools(context.Background(), syncCfg, []Message{{Role: "user", Content: "hi"}}, tools)
	if err != nil {
		t.Fatalf("CallAPIMessagesSyncWithTools failed: %v", err)
	}
	if len(syncRes.ToolCalls) != 1 || syncRes.ToolCalls[0].Function.Name != "read_chapter" {
		t.Fatalf("unexpected sync tool calls: %+v", syncRes.ToolCalls)
	}
	if string(syncRes.ToolCalls[0].ExtraContent) != `{"google":{"thought_signature":"sig456"}}` {
		t.Fatalf("extra_content lost in sync call: %s", string(syncRes.ToolCalls[0].ExtraContent))
	}
}
