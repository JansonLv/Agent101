package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
)

func postChat(t *testing.T, handler http.Handler, body string, wantStatus int) []byte {
	t.Helper()
	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/v1/chat", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	resp := httptest.NewRecorder()
	handler.ServeHTTP(resp, req)
	if resp.Code != wantStatus {
		t.Fatalf("POST /v1/chat: got %d %s, want %d", resp.Code, resp.Body, wantStatus)
	}
	if mediaType, _, _ := strings.Cut(resp.Header().Get("Content-Type"), ";"); mediaType != "application/json" {
		t.Fatalf("Content-Type = %q, want application/json", mediaType)
	}
	return resp.Body.Bytes()
}

func checkChatResponse(t *testing.T, data []byte, wantText string, input, output int) {
	t.Helper()
	var got map[string]any
	if err := json.Unmarshal(data, &got); err != nil {
		t.Fatal(err)
	}
	runID, _ := got["run_id"].(string)
	latency, hasLatency := got["latency_ms"].(float64)
	if len(got) != 6 || runID == "" || !hasLatency || latency < 0 ||
		got["text"] != wantText || got["model"] != "mock-1" ||
		got["input_tokens"] != float64(input) || got["output_tokens"] != float64(output) {
		t.Errorf("unexpected chat response: %s", data)
	}
}

func TestChatHTTPMock(t *testing.T) {
	const body = `{"messages":[{"role":"user","content":"你好"},{"role":"user","content":"再见"}]}`
	data := postChat(t, newHandler(), body, http.StatusOK)
	checkChatResponse(t, data, "Mock 回复：我收到了『再见』", 2, 16)
}

func TestChatHTTPOrder(t *testing.T) {
	req := orderChatRequest(t, nil)
	body, err := json.Marshal(req)
	if err != nil {
		t.Fatal(err)
	}
	provider := &recordingChatProvider{complete: MockProvider{}.Complete}
	data := postChat(t, newHandlerWithProvider(provider), string(body), http.StatusOK)
	checkChatResponse(t, data, "Mock 回复：我收到了『那订单导出会受影响吗？』", 11, 25)
	if provider.calls != 1 || provider.ctx != t.Context() || !slices.Equal(provider.messages, req.Messages) || provider.model != nil {
		t.Fatalf("expected one Complete call with the request context, all messages and nil model, got %d calls and %+v", provider.calls, provider.messages)
	}
	t.Logf("HTTP 200, Complete calls = %d", provider.calls)
}

func TestChatHTTPInvalidRequest(t *testing.T) {
	for _, tc := range []struct {
		name  string
		body  string
		field string
	}{
		{"missing messages", `{}`, "messages"},
		{"empty messages", `{"messages":[]}`, "messages"},
		{"invalid role", `{"messages":[{"role":"user","content":"你好"},{"role":"tool","content":"再见"}]}`, "messages[1].role"},
		{"empty content", `{"messages":[{"role":"user","content":""}]}`, "messages[0].content"},
		{"malformed JSON", `{"messages":`, "JSON"},
		{"extra JSON", `{"messages":[{"role":"user","content":"你好"}]} {}`, "JSON"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			checkInvalidChatRequest(t, tc.body, tc.field)
		})
	}
}

func checkInvalidChatRequest(t *testing.T, body, field string) {
	t.Helper()
	provider := &recordingChatProvider{complete: MockProvider{}.Complete}
	data := postChat(t, newHandlerWithProvider(provider), body, http.StatusUnprocessableEntity)
	if provider.calls != 0 {
		t.Errorf("Complete calls = %d, want 0", provider.calls)
	}
	var problem struct {
		Error string `json:"error"`
	}
	if err := json.Unmarshal(data, &problem); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(problem.Error, field) {
		t.Errorf("expected error identifying %q, got %s", field, data)
	}
	t.Logf("HTTP 422, Complete calls = %d, response = %s", provider.calls, data)
}

func TestChatHTTPProviderError(t *testing.T) {
	provider := &recordingChatProvider{
		complete: func(context.Context, []ChatMessage, *string, GenerationConfig) (ProviderResult, error) {
			return ProviderResult{}, errors.New("internal details")
		},
	}
	data := postChat(t, newHandlerWithProvider(provider), `{"messages":[{"role":"user","content":"你好"}]}`, http.StatusInternalServerError)
	if provider.calls != 1 || !json.Valid(data) || strings.Contains(string(data), "internal details") {
		t.Errorf("Complete calls = %d, response = %s", provider.calls, data)
	}
}
