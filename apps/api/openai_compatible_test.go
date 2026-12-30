package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"testing/iotest"
	"testing/synctest"
	"time"
)

const testAPIKey = "fake-key-for-local-test"

func openAISettings(baseURL string) Settings {
	return Settings{
		Provider: "openai_compatible", BaseURL: baseURL,
		APIKey: testAPIKey, ModelName: "demo-a", Timeout: 3 * time.Second,
	}
}

func TestOpenAICompleteRequest(t *testing.T) {
	const reply = `{
		"model":"demo-a-v2",
		"choices":[{"message":{"role":"assistant","content":"公告未说明订单导出是否依赖 buyer_name，暂时无法判断。"}}],
		"usage":{"prompt_tokens":80,"completion_tokens":24}
	}`
	for _, tc := range []struct {
		name, path string
		model      *string
		wantModel  string
		generation GenerationConfig
	}{
		{"default model", "/v1", nil, "demo-a", GenerationConfig{Temperature: 0.2, TopP: 1, MaxOutputTokens: 128}},
		{"explicit model", "/v1/", new("demo-b"), "demo-b", GenerationConfig{Temperature: 0.2, TopP: 1, MaxOutputTokens: 128}},
		{"zero temperature", "/v1/", nil, "demo-a", GenerationConfig{Temperature: 0, TopP: 0.75, MaxOutputTokens: 64}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := orderChatRequest(t, tc.model)
			var messages []any
			for _, m := range req.Messages {
				messages = append(messages, map[string]any{"role": m.Role, "content": m.Content})
			}
			// 按上游协议逐字段比对，缺少 stream:false 或多传网关字段都会失败。
			want := map[string]any{
				"model": tc.wantModel, "messages": messages, "stream": false,
				"temperature": tc.generation.Temperature, "top_p": tc.generation.TopP,
				"max_tokens": float64(tc.generation.MaxOutputTokens),
			}
			var calls atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls.Add(1)
				if r.Method != http.MethodPost || r.RequestURI != "/v1/chat/completions" {
					t.Errorf("unexpected target: %s %s", r.Method, r.RequestURI)
				}
				if r.Header.Get("Authorization") != "Bearer "+testAPIKey || r.Header.Get("Content-Type") != "application/json" {
					t.Error("expected Bearer authorization and JSON content type")
				}
				var got map[string]any
				body, err := io.ReadAll(r.Body)
				if err != nil || json.Unmarshal(body, &got) != nil || !reflect.DeepEqual(got, want) {
					t.Errorf("unexpected upstream payload: %s", body)
				}
				received, _ := got["messages"].([]any)
				t.Logf("%s %s, messages=%d, model=%v, temperature=%v, top_p=%v, max_tokens=%v, stream=%v",
					r.Method, r.RequestURI, len(received), got["model"], got["temperature"], got["top_p"], got["max_tokens"], got["stream"])
				w.Header().Set("Content-Type", "application/json")
				io.WriteString(w, reply)
			}))
			defer server.Close()
			provider := NewOpenAICompatibleProvider(openAISettings(server.URL + tc.path))
			got, err := provider.Complete(t.Context(), req.Messages, req.Model, tc.generation)
			if err != nil || calls.Load() != 1 {
				t.Fatalf("Complete: error=%v, requests=%d", err, calls.Load())
			}
			if got.Text != "公告未说明订单导出是否依赖 buyer_name，暂时无法判断。" || got.Model != "demo-a-v2" ||
				got.InputTokens == nil || *got.InputTokens != 80 || got.OutputTokens == nil || *got.OutputTokens != 24 {
				t.Fatalf("unexpected result: %+v", got)
			}
		})
	}
}

func TestOpenAICompleteResult(t *testing.T) {
	const choices = `"choices":[{"message":{"content":" 第一条\n"}},{"message":{"content":"第二条"}}]`
	for _, tc := range []struct {
		name, extra   string
		model         *string
		wantModel     string
		input, output *int
	}{
		{"no model or usage", "", nil, "demo-a", nil, nil},
		{"explicit model and null usage", `,"usage":null`, new("demo-b"), "demo-b", nil, nil},
		{"unknown input and zero output", `,"usage":{"completion_tokens":0}`, nil, "demo-a", nil, new(0)},
		{"zero input and unknown output", `,"usage":{"prompt_tokens":0,"completion_tokens":null}`, nil, "demo-a", new(0), nil},
		{"invalid input and known output", `,"usage":{"prompt_tokens":"unknown","completion_tokens":24}`, nil, "demo-a", nil, new(24)},
		{"nonstandard metadata", `,"model":42,"usage":[]`, nil, "demo-a", nil, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				io.WriteString(w, "{"+choices+tc.extra+"}")
			}))
			defer server.Close()
			req := orderChatRequest(t, tc.model)
			provider := NewOpenAICompatibleProvider(openAISettings(server.URL + "/v1"))
			got, err := provider.Complete(t.Context(), req.Messages, req.Model, req.generationConfig())
			want := ProviderResult{Text: " 第一条\n", Model: tc.wantModel, InputTokens: tc.input, OutputTokens: tc.output}
			if err != nil || !reflect.DeepEqual(got, want) {
				t.Fatalf("Complete() = %+v, %v, want %+v", got, err, want)
			}
		})
	}
}

func checkCompleteError(t *testing.T, result ProviderResult, err error, code string) {
	t.Helper()
	var problem *ProviderError
	if result != (ProviderResult{}) || !errors.As(err, &problem) || problem.Code != code || problem.Message == "" {
		t.Fatalf("expected empty result and %s, got %+v and %v", code, result, err)
	}
	if strings.Contains(err.Error(), testAPIKey) || strings.Contains(problem.Message, testAPIKey) {
		t.Error("error disclosed upstream details")
	}
}

func TestOpenAICompleteUpstreamErrors(t *testing.T) {
	for _, tc := range []struct {
		name       string
		status     int
		body, code string
	}{
		{"rate limited", 429, testAPIKey, "provider_http_error"},
		{"redirect", 307, testAPIKey, "provider_http_error"},
		{"bad JSON", 200, `{"choices":`, "invalid_provider_response"},
		{"extra JSON", 200, `{"choices":[{"message":{"content":"ok"}}]} {}`, "invalid_provider_response"},
		{"missing choices", 200, `{}`, "invalid_provider_response"},
		{"empty choices", 200, `{"choices":[]}`, "invalid_provider_response"},
		{"missing content", 200, `{"choices":[{"message":{}}]}`, "invalid_provider_response"},
		{"null content", 200, `{"choices":[{"message":{"content":null}}]}`, "invalid_provider_response"},
		{"non-string content", 200, `{"choices":[{"message":{"content":42}}]}`, "invalid_provider_response"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var calls atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls.Add(1)
				if tc.status == http.StatusTemporaryRedirect {
					w.Header().Set("Location", "/unexpected")
				}
				w.WriteHeader(tc.status)
				io.WriteString(w, tc.body)
			}))
			defer server.Close()
			req := orderChatRequest(t, nil)
			provider := NewOpenAICompatibleProvider(openAISettings(server.URL + "/v1"))
			result, err := provider.Complete(t.Context(), req.Messages, nil, req.generationConfig())
			checkCompleteError(t, result, err, tc.code)
			if calls.Load() != 1 {
				t.Errorf("upstream requests = %d, want 1", calls.Load())
			}
			t.Logf("HTTP %d, %s, requests=%d", tc.status, tc.code, calls.Load())
		})
	}
}

// 替换 HTTP 传输层，能观察到还没连上服务器就失败的尝试。
type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	defer req.Body.Close()
	return f(req)
}

// 只有替换传输层的测试需要访问具体实现，业务接口不暴露 HTTP 客户端。
func setOpenAITransport(t *testing.T, provider ModelProvider, transport roundTripFunc) {
	t.Helper()
	p, ok := provider.(*OpenAICompatibleProvider)
	if !ok {
		t.Fatalf("unexpected provider type %T", provider)
	}
	p.client.Transport = transport
}

func TestOpenAICompleteTransport(t *testing.T) {
	const providerTimeout, callerTimeout = 500 * time.Millisecond, 50 * time.Millisecond
	for _, tc := range []struct {
		name        string
		wantCalls   int
		wantElapsed time.Duration
		code        string
		callerErr   error
	}{
		{"connection failure", 1, 0, "provider_network_error", nil},
		{"provider timeout", 1, providerTimeout, "provider_timeout", nil},
		{"already canceled", 0, 0, "", context.Canceled},
		{"cancel in flight", 1, 0, "", context.Canceled},
		{"caller deadline", 1, callerTimeout, "", context.DeadlineExceeded},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				settings := openAISettings("http://127.0.0.1/v1")
				settings.Timeout = providerTimeout
				provider := NewOpenAICompatibleProvider(settings)
				req := orderChatRequest(t, nil)
				ctx, cancel := context.WithCancel(t.Context())
				defer cancel()
				if tc.wantCalls == 0 {
					cancel()
				}
				if tc.callerErr == context.DeadlineExceeded {
					var stop context.CancelFunc
					ctx, stop = context.WithTimeout(ctx, callerTimeout)
					defer stop()
				}
				calls := 0
				setOpenAITransport(t, provider, func(r *http.Request) (*http.Response, error) {
					calls++
					if tc.code == "provider_network_error" {
						return nil, errors.New("connection failed: " + testAPIKey)
					}
					if tc.callerErr == context.Canceled {
						cancel()
					}
					<-r.Context().Done()
					return nil, r.Context().Err()
				})
				start := time.Now()
				result, err := provider.Complete(ctx, req.Messages, nil, req.generationConfig())
				elapsed := time.Since(start)
				if tc.callerErr != nil {
					if result != (ProviderResult{}) || err != tc.callerErr {
						t.Fatalf("expected empty result and %v, got %+v, %v", tc.callerErr, result, err)
					}
				} else {
					checkCompleteError(t, result, err, tc.code)
				}
				if calls != tc.wantCalls || elapsed != tc.wantElapsed {
					t.Errorf("attempts=%d, elapsed=%s, want %d and %s", calls, elapsed, tc.wantCalls, tc.wantElapsed)
				}
				t.Logf("attempts=%d, elapsed=%s, err=%v", calls, elapsed, err)
			})
		})
	}
}

type trackedBody struct {
	io.Reader
	closed bool
}

func (b *trackedBody) Close() error {
	b.closed = true
	return nil
}

func TestOpenAICompleteCancelOnResponse(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	body := &trackedBody{Reader: strings.NewReader(testAPIKey)}
	provider := NewOpenAICompatibleProvider(openAISettings("http://127.0.0.1/v1"))
	setOpenAITransport(t, provider, func(*http.Request) (*http.Response, error) {
		cancel()
		return &http.Response{StatusCode: http.StatusTooManyRequests, Body: body}, nil
	})
	req := orderChatRequest(t, nil)
	result, err := provider.Complete(ctx, req.Messages, nil, req.generationConfig())
	if !body.closed || err != context.Canceled || result != (ProviderResult{}) {
		t.Fatalf("closed=%t, result=%+v, err=%v", body.closed, result, err)
	}
}

func TestOpenAICompleteResponseBody(t *testing.T) {
	for _, tc := range []struct {
		name   string
		status int
		reader io.Reader
		code   string
	}{
		{"success", 200, strings.NewReader(`{"choices":[{"message":{"content":"ok"}}]}`), ""},
		{"only first choice matters", 200, strings.NewReader(`{"choices":[{"message":{"content":"ok"}},{"message":{"content":[]}}]}`), ""},
		{"HTTP error", 401, strings.NewReader(testAPIKey), "provider_http_error"},
		{"invalid JSON", 200, strings.NewReader("{"), "invalid_provider_response"},
		{"interrupted read", 200, iotest.ErrReader(errors.New(testAPIKey)), "provider_network_error"},
		{"read timeout", 200, iotest.ErrReader(context.DeadlineExceeded), "provider_timeout"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			body := &trackedBody{Reader: tc.reader}
			provider := NewOpenAICompatibleProvider(openAISettings("http://127.0.0.1/v1"))
			setOpenAITransport(t, provider, func(*http.Request) (*http.Response, error) {
				return &http.Response{StatusCode: tc.status, Body: body}, nil
			})
			req := orderChatRequest(t, nil)
			result, err := provider.Complete(t.Context(), req.Messages, nil, req.generationConfig())
			if !body.closed {
				t.Error("response body was not closed")
			}
			if tc.code != "" {
				checkCompleteError(t, result, err, tc.code)
			} else if err != nil || result.Text != "ok" {
				t.Fatalf("Complete() = %+v, %v", result, err)
			}
		})
	}
}
