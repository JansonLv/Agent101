package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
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
	data := postChat(t, testMockHandler(t), body, http.StatusOK)
	checkChatResponse(t, data, "Mock 回复：我收到了『再见』", 2, 16)
}

func TestChatHTTPOrder(t *testing.T) {
	req := orderChatRequest(t, nil)
	body, err := json.Marshal(req)
	if err != nil {
		t.Fatal(err)
	}
	provider := &recordingChatProvider{complete: MockProvider{}.Complete}
	data := postChat(t, newHandlerWithProvider("test", provider), string(body), http.StatusOK)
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
	data := postChat(t, newHandlerWithProvider("test", provider), body, http.StatusUnprocessableEntity)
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

const privateUpstreamBody = "private-upstream-response"

func orderChatBody(t *testing.T, messages []ChatMessage) string {
	t.Helper()
	data, err := json.Marshal(messages)
	if err != nil {
		t.Fatal(err)
	}
	return `{"messages":` + string(data) + `,"generation":{"max_output_tokens":128}}`
}

func captureChatLogs(t *testing.T) *bytes.Buffer {
	t.Helper()
	var logs bytes.Buffer
	previous := log.Writer()
	log.SetOutput(&logs)
	t.Cleanup(func() { log.SetOutput(previous) })
	return &logs
}

// 通过真实的 Gin 路由发送 5.2 的订单追问，捕获这一次请求的响应和日志。
func postFailingChat(t *testing.T, failure error, status int) (map[string]string, string) {
	t.Helper()
	req := orderChatRequest(t, nil)
	body := orderChatBody(t, req.Messages)
	provider := &recordingChatProvider{
		complete: func(context.Context, []ChatMessage, *string, GenerationConfig) (ProviderResult, error) {
			return ProviderResult{}, failure
		},
	}
	logs := captureChatLogs(t)
	data := postChat(t, newHandlerWithProvider("test", provider), body, status)
	if provider.calls != 1 || !slices.Equal(provider.messages, req.Messages) || provider.generation.MaxOutputTokens != 128 {
		t.Fatalf("expected one call with the order messages and limit 128, got %d calls, generation=%+v", provider.calls, provider.generation)
	}
	for _, private := range []string{testAPIKey, privateUpstreamBody, "internal details"} {
		if bytes.Contains(data, []byte(private)) || strings.Contains(logs.String(), private) {
			t.Error("response or log exposed private error details")
		}
	}
	var problem map[string]string
	if err := json.Unmarshal(data, &problem); err != nil {
		t.Fatal(err)
	}
	return problem, logs.String()
}

func TestChatHTTPProviderError(t *testing.T) {
	cause := fmt.Errorf("Bearer %s, body=%s", testAPIKey, privateUpstreamBody)
	seen := make(map[string]bool)
	for _, tc := range []struct{ code, message string }{
		{"provider_timeout", "模型服务响应超时"},
		{"provider_network_error", "无法连接模型服务"},
		{"provider_http_error", "模型服务返回了 HTTP 错误"},
		{"invalid_provider_response", "模型服务返回了无法识别的数据"},
	} {
		// 包装错误同时包含底层错误和不可信的说明，不能把错误链直接写入响应或日志。
		direct := &ProviderError{Code: tc.code, Message: tc.message}
		wrapped := fmt.Errorf("call failed: %w", errors.Join(cause, &ProviderError{Code: tc.code, Message: cause.Error()}))
		for _, input := range []struct {
			name string
			err  error
		}{{"direct", direct}, {"wrapped", wrapped}} {
			t.Run(tc.code+"/"+input.name, func(t *testing.T) {
				got, logs := postFailingChat(t, input.err, http.StatusBadGateway)
				id := got["run_id"]
				if len(got) != 3 || got["code"] != tc.code || got["message"] != tc.message || strings.TrimSpace(id) == "" || seen[id] {
					t.Fatalf("expected safe 502 details and a fresh run_id for %s, got %v", tc.code, got)
				}
				seen[id] = true
				fields := strings.Fields(logs)
				if strings.Count(logs, "\n") != 1 || !slices.Contains(fields, "run_id="+id) || !slices.Contains(fields, "code="+tc.code) {
					t.Errorf("log must contain the response run_id and code on one line")
				}
				t.Logf("HTTP 502, Complete calls = 1, code=%s, run_id=%s", got["code"], id)
			})
		}
	}
}

func TestChatHTTPInternalError(t *testing.T) {
	for _, tc := range []struct {
		name string
		err  error
	}{
		{"plain", errors.New("internal details")},
		{"text resembles a code", errors.New("provider_timeout: " + testAPIKey)},
		{"unknown provider code", &ProviderError{Code: testAPIKey, Message: privateUpstreamBody}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, _ := postFailingChat(t, tc.err, http.StatusInternalServerError)
			if len(got) != 1 || got["error"] != "chat failed" {
				t.Errorf("expected generic 500, got %v", got)
			}
			t.Log("HTTP 500, Complete calls = 1, error=chat failed")
		})
	}
}
