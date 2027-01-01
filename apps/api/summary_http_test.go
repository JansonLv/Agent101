package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
)

const summaryBody = `{"text":"` + summarySource + `"}`

func postSummary(t *testing.T, provider *recordingChatProvider, body string, status, calls int) map[string]any {
	t.Helper()
	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/v1/summaries", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	resp := httptest.NewRecorder()
	newHandlerWithProvider("test", provider).ServeHTTP(resp, req)
	if resp.Code != status || provider.calls != calls {
		t.Fatalf("HTTP %d, calls = %d, want %d and %d", resp.Code, provider.calls, status, calls)
	}
	if mediaType, _, _ := strings.Cut(resp.Header().Get("Content-Type"), ";"); mediaType != "application/json" {
		t.Fatalf("Content-Type = %q, want application/json", mediaType)
	}
	var got map[string]any
	if err := json.Unmarshal(resp.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	return got
}

func TestSummaryHTTP(t *testing.T) {
	provider := &recordingChatProvider{complete: MockProvider{}.Complete}
	got := postSummary(t, provider, summaryBody, http.StatusOK, 1)
	want := map[string]any{
		"title":    "Mock 摘要",
		"summary":  "请总结下面的原文：\n\n" + summarySource,
		"keywords": []any{"mock", "summary"},
	}
	id, _ := got["run_id"].(string)
	latency, ok := got["latency_ms"].(float64)
	if provider.ctx != t.Context() || len(got) != 9 || id == "" || !ok || latency < 0 ||
		!reflect.DeepEqual(got["result"], want) || got["model"] != "mock-1" ||
		got["schema_version"] != "summary.v1" || got["prompt_id"] != "summary.basic" || got["prompt_version"] != "1.0.0" ||
		got["input_tokens"] != 54.0 || got["output_tokens"] != 118.0 {
		t.Fatalf("unexpected summary response or request context: %v", got)
	}
}

func TestSummaryHTTPUsage(t *testing.T) {
	provider := &recordingChatProvider{
		complete: func(context.Context, []ChatMessage, *string, GenerationConfig) (ProviderResult, error) {
			return ProviderResult{
				Text:  `{"title":"测试","summary":"这是一个有效摘要","keywords":["测试"]}`,
				Model: "demo-a", InputTokens: nil, OutputTokens: new(0),
			}, nil
		},
	}
	got := postSummary(t, provider, summaryBody, http.StatusOK, 1)
	if input, exists := got["input_tokens"]; !exists || input != nil || got["output_tokens"] != 0.0 || got["model"] != "demo-a" {
		t.Fatalf("expected demo-a with usage null/0, got %v", got)
	}
}

func TestSummaryHTTPRequest(t *testing.T) {
	for _, tc := range []struct {
		name, body string
	}{
		{"short", `{"text":"太短"}`},
		{"9 characters", `{"text":"` + strings.Repeat("中", 9) + `"}`},
		{"10001 characters", `{"text":"` + strings.Repeat("中", 10001) + `"}`},
		{"missing text", `{}`},
		{"wrong type", `{"text":1234567890}`},
		{"malformed JSON", `{"text":`},
		{"extra JSON", summaryBody + ` {}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			provider := &recordingChatProvider{complete: MockProvider{}.Complete}
			got := postSummary(t, provider, tc.body, http.StatusUnprocessableEntity, 0)
			if message, _ := got["error"].(string); len(got) != 1 || message == "" || strings.Contains(message, summarySource) {
				t.Errorf("expected a safe validation error, got %v", got)
			}
		})
	}
	for _, length := range []int{10, 10000} {
		provider := &recordingChatProvider{complete: MockProvider{}.Complete}
		postSummary(t, provider, `{"text":"`+strings.Repeat("中", length)+`"}`, http.StatusOK, 1)
	}
}

func TestSummaryHTTPErrors(t *testing.T) {
	for _, tc := range []struct {
		name, text    string
		err           error
		code, message string
	}{
		{"invalid JSON", "not json", nil, "invalid_structured_output", "model did not return valid JSON"},
		{"missing fields", `{"title":"只有标题"}`, nil, "invalid_structured_output", "model JSON does not match SummaryResult"},
		{"timeout", "", &ProviderError{Code: "provider_timeout", Message: privateUpstreamBody}, "provider_timeout", "模型服务响应超时"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			provider := &recordingChatProvider{
				complete: func(context.Context, []ChatMessage, *string, GenerationConfig) (ProviderResult, error) {
					return ProviderResult{Text: tc.text}, tc.err
				},
			}
			logs := captureChatLogs(t)
			got := postSummary(t, provider, summaryBody, http.StatusBadGateway, 1)
			id, _ := got["run_id"].(string)
			if len(got) != 3 || id == "" || got["code"] != tc.code || got["message"] != tc.message {
				t.Fatalf("unexpected 502 response: %v", got)
			}
			wantLog := "gateway request failed run_id=" + id + " code=" + tc.code + "\n"
			if strings.Count(logs.String(), "\n") != 1 || !strings.HasSuffix(logs.String(), wantLog) {
				t.Error("expected one gateway failure log with the response run_id and code")
			}
			for _, private := range []string{summarySource, "只有标题", "not json", privateUpstreamBody} {
				if strings.Contains(logs.String(), private) || strings.Contains(id, private) {
					t.Error("response or log exposed private details")
				}
			}
		})
	}
}

func TestSummaryHTTPInternalError(t *testing.T) {
	provider := &recordingChatProvider{
		complete: func(context.Context, []ChatMessage, *string, GenerationConfig) (ProviderResult, error) {
			return ProviderResult{}, errors.New(privateUpstreamBody)
		},
	}
	got := postSummary(t, provider, summaryBody, http.StatusInternalServerError, 1)
	if len(got) != 1 || got["error"] != "summary failed" {
		t.Errorf("expected a generic summary error, got %v", got)
	}
}
