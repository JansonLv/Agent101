package main

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
)

func TestGatewayRejectsInvalidSettings(t *testing.T) {
	for _, tc := range []struct{ field, value string }{
		{"MODEL_PROVIDER", "unknown"},
		{"MODEL_TIMEOUT_SECONDS", "0"},
		{"MODEL_BASE_URL", ""},
		{"MODEL_API_KEY", ""},
	} {
		t.Run(tc.field, func(t *testing.T) {
			setupSettings(t, "MODEL_PROVIDER=openai_compatible\nMODEL_BASE_URL=http://127.0.0.1/v1\nMODEL_API_KEY="+testAPIKey)
			t.Setenv(tc.field, tc.value)
			handler, err := newHandler()
			if handler != nil || err == nil || !strings.Contains(err.Error(), tc.field) || strings.Contains(err.Error(), testAPIKey) {
				t.Fatalf("expected startup to fail before serving with a safe error naming %s", tc.field)
			}
			t.Logf("startup rejected: %s", tc.field)
		})
	}
}

func TestGatewayMock(t *testing.T) {
	handler := testMockHandler(t)
	// 创建后再改环境变量，健康检查和聊天都应沿用启动时的选择。
	t.Setenv("MODEL_PROVIDER", "openai_compatible")
	checkHealth(t, handler, "mock")
	body := chatBodyWithLimit(t, introRequest(t, nil).Messages)
	data := postChat(t, handler, body, http.StatusOK)
	checkChatResponse(t, data, "Mock 回复：我收到了『请用一句话介绍自己』", 9, 23)
	t.Logf("mock: %s", data)
}

func testCompatibleHandler(t *testing.T, upstreamURL string) http.Handler {
	t.Helper()
	setupSettings(t, "MODEL_PROVIDER=openai_compatible\nMODEL_BASE_URL="+upstreamURL+"/v1/\nMODEL_API_KEY="+testAPIKey+"\nMODEL_NAME=demo-a\n")
	handler, err := newHandler()
	if err != nil {
		t.Fatal(err)
	}
	return handler
}

func TestGatewayRejectsInvalidInput(t *testing.T) {
	var calls atomic.Int32
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer upstream.Close()
	handler := testCompatibleHandler(t, upstream.URL)
	data := postChat(t, handler, `{}`, http.StatusUnprocessableEntity)
	if !strings.Contains(string(data), "messages") || calls.Load() != 0 {
		t.Errorf("invalid request: upstream calls=%d, response=%s", calls.Load(), data)
	}
	t.Logf("HTTP 422, upstream calls=%d", calls.Load())
}

func TestGatewayOpenAICompatible(t *testing.T) {
	const answer = "我是一个能帮你整理笔记的 AI 助手。"
	const reply = `{"model":"demo-a-v2","choices":[{"message":{"role":"assistant","content":"` + answer + `"}}]`
	single := introRequest(t, nil).Messages
	history := introWithHistory(t).Messages
	for _, tc := range []struct {
		name          string
		messages      []ChatMessage
		status        int
		response      string
		input, output any
	}{
		{"self introduction", single, 200, reply + `,"usage":{"prompt_tokens":80,"completion_tokens":24}}`, 80.0, 24.0},
		{"with history", history, 200, reply + `,"usage":{"prompt_tokens":80,"completion_tokens":24}}`, 80.0, 24.0},
		{"no usage", single, 200, reply + `}`, nil, nil},
		{"zero input", single, 200, reply + `,"usage":{"prompt_tokens":0}}`, 0.0, nil},
		{"zero output", single, 200, reply + `,"usage":{"completion_tokens":0}}`, nil, 0.0},
		{"rate limited", single, 429, privateUpstreamBody + testAPIKey, nil, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			body := chatBodyWithLimit(t, tc.messages)
			var calls atomic.Int32
			upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls.Add(1)
				if r.Method != http.MethodPost || r.RequestURI != "/v1/chat/completions" || r.Header.Get("Authorization") != "Bearer "+testAPIKey {
					t.Error("unexpected upstream method, target or authorization")
				}
				var payload struct {
					Model     string        `json:"model"`
					Messages  []ChatMessage `json:"messages"`
					MaxTokens int           `json:"max_tokens"`
					Stream    *bool         `json:"stream"`
				}
				if err := json.NewDecoder(r.Body).Decode(&payload); err != nil || payload.Model != "demo-a" ||
					!slices.Equal(payload.Messages, tc.messages) || payload.MaxTokens != 128 || payload.Stream == nil || *payload.Stream {
					t.Error("expected original messages, demo-a, max_tokens=128 and stream=false")
				}
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(tc.status)
				io.WriteString(w, tc.response)
			}))
			defer upstream.Close()

			handler := testCompatibleHandler(t, upstream.URL)
			t.Setenv("MODEL_PROVIDER", "mock")
			checkHealth(t, handler, "openai_compatible")
			if calls.Load() != 0 {
				t.Fatalf("startup and health made %d upstream calls", calls.Load())
			}

			wantStatus := http.StatusOK
			if tc.status == http.StatusTooManyRequests {
				wantStatus = http.StatusBadGateway
			}
			logs := captureChatLogs(t)
			data := postChat(t, handler, body, wantStatus)
			if calls.Load() != 1 {
				t.Fatalf("upstream calls = %d, want 1", calls.Load())
			}
			for _, private := range []string{testAPIKey, privateUpstreamBody} {
				if strings.Contains(string(data), private) || strings.Contains(logs.String(), private) {
					t.Fatal("upstream details exposed in response or logs")
				}
			}
			var got map[string]any
			if err := json.Unmarshal(data, &got); err != nil {
				t.Fatal(err)
			}
			runID, _ := got["run_id"].(string)
			if runID == "" {
				t.Fatal("missing run_id")
			}
			if wantStatus == http.StatusBadGateway {
				message, _ := got["message"].(string)
				if len(got) != 3 || got["code"] != "provider_http_error" || message == "" {
					t.Errorf("unexpected error response: %s", data)
				}
				fields := strings.Fields(logs.String())
				if !slices.Contains(fields, "run_id="+runID) || !slices.Contains(fields, "code=provider_http_error") {
					t.Error("expected the 502 run_id and code in the gateway log")
				}
			} else {
				latency, hasLatency := got["latency_ms"].(float64)
				input, hasInput := got["input_tokens"]
				output, hasOutput := got["output_tokens"]
				if len(got) != 6 || got["text"] != answer || got["model"] != "demo-a-v2" ||
					!hasLatency || latency < 0 || !hasInput || input != tc.input || !hasOutput || output != tc.output {
					t.Errorf("unexpected chat response: %s", data)
				}
			}
			t.Logf("upstream calls: health=0, chat=1, max_tokens=128, HTTP %d -> %d, %s", tc.status, wantStatus, data)
		})
	}
}
