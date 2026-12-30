package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"testing/iotest"
	"testing/synctest"
	"time"
)

const (
	firstIntroDelta  = "我是一个"
	secondIntroDelta = "能帮你整理笔记的 AI 助手。"
	firstIntroEvent  = `data: {"choices":[{"delta":{"content":"我是一个"}}]}` + "\n\n"
	secondIntroEvent = `data: {"choices":[{"delta":{"content":"能帮你整理笔记的 AI 助手。"}}]}` + "\n\n"
	streamDone       = "data: [DONE]\n\n"
)

func TestOpenAIStreamDelivery(t *testing.T) {
	t.Run("self introduction", func(t *testing.T) {
		checkOpenAIStreamDelivery(t, introRequest(t, nil))
	})
	t.Run("with history", func(t *testing.T) {
		checkOpenAIStreamDelivery(t, introWithHistory(t))
	})
}

func checkOpenAIStreamDelivery(t *testing.T, req ChatRequest) {
	t.Helper()
	generation := GenerationConfig{Temperature: 0.2, TopP: 1, MaxOutputTokens: 128}
	var messages []any
	for _, m := range req.Messages {
		messages = append(messages, map[string]any{"role": m.Role, "content": m.Content})
	}
	want := map[string]any{
		"model": "demo-a", "messages": messages, "temperature": 0.2,
		"top_p": 1.0, "max_tokens": 128.0, "stream": true,
	}

	firstReceived := make(chan string, 1)
	returned := make(chan struct{})
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.Method != http.MethodPost || r.RequestURI != "/v1/chat/completions" ||
			r.Header.Get("Authorization") != "Bearer "+testAPIKey || r.Header.Get("Content-Type") != "application/json" {
			t.Error("unexpected request method, path or headers")
		}
		var got map[string]any
		if err := json.NewDecoder(r.Body).Decode(&got); err != nil || !reflect.DeepEqual(got, want) {
			t.Errorf("upstream payload = %v, err = %v", got, err)
		}

		w.Header().Set("Content-Type", "text/event-stream")
		flusher := http.NewResponseController(w)
		io.WriteString(w, `: keep-alive

data: {"choices":[{"delta":{"role":"assistant"}}]}

`+firstIntroEvent)
		if err := flusher.Flush(); err != nil {
			t.Error(err)
			return
		}
		// 没有收到首段回调就不发第二段，防止整份缓存也能通过。
		select {
		case delta := <-firstReceived:
			if delta != firstIntroDelta {
				t.Errorf("first delta = %q", delta)
				return
			}
			t.Logf("before sending second event, emit received %q", delta)
		case <-time.After(2 * time.Second):
			t.Error("first delta was not delivered before the second event")
			return
		}

		io.WriteString(w, `data: {"choices":[]}`+"\n\n"+secondIntroEvent+streamDone+
			`data: {"choices":[{"delta":{"content":"不应收到"}}]}`+"\n\n")
		if err := flusher.Flush(); err != nil {
			t.Error(err)
			return
		}
		// 保持 HTTP 响应打开，证明 [DONE] 本身就能让 Stream 返回。
		select {
		case <-returned:
			t.Log("Stream returned before HTTP EOF")
		case <-time.After(2 * time.Second):
			t.Error("Stream waited for HTTP EOF after [DONE]")
		}
	}))
	defer server.Close()

	var provider ModelProvider = NewOpenAICompatibleProvider(openAISettings(server.URL + "/v1/"))
	var deltas []string
	err := provider.Stream(t.Context(), req.Messages, req.Model, generation, func(delta string) error {
		deltas = append(deltas, delta)
		if len(deltas) == 1 {
			firstReceived <- delta
		}
		return nil
	})
	close(returned)
	if err != nil || calls.Load() != 1 {
		t.Fatalf("Stream error = %v, requests = %d", err, calls.Load())
	}
	if !slices.Equal(deltas, []string{firstIntroDelta, secondIntroDelta}) ||
		strings.Join(deltas, "") != "我是一个能帮你整理笔记的 AI 助手。" {
		t.Errorf("unexpected deltas: %q", deltas)
	}
	t.Logf("requests=%d, deltas=%q", calls.Load(), deltas)
}

func TestOpenAIStreamFrames(t *testing.T) {
	const controls = `event: message
: heartbeat

data: {"choices":[{"delta":{}}]}

data: {"choices":[{"delta":{"content":null}}]}

data: {"choices":[{"delta":{"content":""}}]}

data: {"choices":[{"delta":{"content":42}}]}

data: {"choices":[{"delta":{"content":"  "}},{"delta":{"content":"跳过第二个候选"}}]}

data: {"choices":[{"delta":{"content":" 继续\n"}}]}

`
	byteByByte := iotest.OneByteReader(strings.NewReader(strings.ReplaceAll(controls+streamDone, "\n", "\r\n")))
	firstOnly := `data: {"choices":[{"delta":{"content":"第一项"}},{"delta":42}]}` + "\n\n"
	badFirst := `data: {"choices":[{"delta":42},{"delta":{"content":"第二项"}}]}` + "\n\n"
	badFrame := `data: {"secret":"` + testAPIKey + `"` + "\n\n"
	disconnected := io.MultiReader(strings.NewReader(firstIntroEvent), iotest.ErrReader(errors.New(testAPIKey)))
	for _, tc := range []struct {
		name   string
		status int
		reader io.Reader
		want   []string
		code   string
	}{
		{"control frames and whitespace", 200, byteByByte, []string{"  ", " 继续\n"}, ""},
		{"only first choice matters", 200, strings.NewReader(firstOnly + streamDone), []string{"第一项"}, ""},
		{"invalid first delta", 200, strings.NewReader(badFirst + streamDone), nil, "invalid_provider_response"},
		{"clean EOF", 200, strings.NewReader(strings.TrimRight(firstIntroEvent, "\n")), []string{firstIntroDelta}, ""},
		{"HTTP failure", 429, strings.NewReader(firstIntroEvent + testAPIKey), nil, "provider_http_error"},
		{"bad JSON", 200, strings.NewReader(badFrame + secondIntroEvent), nil, "invalid_provider_response"},
		{"bad JSON after text", 200, strings.NewReader(firstIntroEvent + badFrame + secondIntroEvent), []string{firstIntroDelta}, "invalid_provider_response"},
		{"connection lost", 200, disconnected, []string{firstIntroDelta}, "provider_network_error"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			body := &trackedBody{Reader: tc.reader}
			requests := 0
			provider := NewOpenAICompatibleProvider(openAISettings("http://127.0.0.1/v1"))
			setOpenAITransport(t, provider, func(*http.Request) (*http.Response, error) {
				requests++
				return &http.Response{StatusCode: tc.status, Body: body}, nil
			})
			req := introRequest(t, nil)
			var deltas []string
			err := provider.Stream(t.Context(), req.Messages, nil, req.generationConfig(), func(text string) error {
				deltas = append(deltas, text)
				return nil
			})
			if requests != 1 || !body.closed || !slices.Equal(deltas, tc.want) {
				t.Errorf("requests=%d, closed=%t, deltas=%q, want %q", requests, body.closed, deltas, tc.want)
			}
			if tc.code == "" {
				if err != nil {
					t.Fatal(err)
				}
				return
			}
			var problem *ProviderError
			if !errors.As(err, &problem) || problem.Code != tc.code || problem.Message == "" || strings.Contains(err.Error(), testAPIKey) {
				t.Fatalf("expected sanitized %s, got %v", tc.code, err)
			}
			t.Logf("code=%s, callbacks=%d, closed=%t", problem.Code, len(deltas), body.closed)
		})
	}
}

func TestOpenAIStreamStops(t *testing.T) {
	writeErr := errors.New("receiver stopped")
	for _, tc := range []struct {
		name      string
		preCancel bool
		wantCalls int
		wantErr   error
	}{
		{"already canceled", true, 0, context.Canceled},
		{"cancel after first delta", false, 1, context.Canceled},
		{"emit error", false, 1, writeErr},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			if tc.preCancel {
				cancel()
			}
			// 分两次提供正文。除了回调次数，还能检查是否多读了下一段。
			rest := strings.NewReader(secondIntroEvent + streamDone)
			body := &trackedBody{Reader: io.MultiReader(strings.NewReader(firstIntroEvent), rest)}
			requests := 0
			provider := NewOpenAICompatibleProvider(openAISettings("http://127.0.0.1/v1"))
			setOpenAITransport(t, provider, func(*http.Request) (*http.Response, error) {
				requests++
				return &http.Response{StatusCode: http.StatusOK, Body: body}, nil
			})
			req := introRequest(t, nil)
			calls := 0
			err := provider.Stream(ctx, req.Messages, nil, req.generationConfig(), func(text string) error {
				calls++
				if text != firstIntroDelta {
					t.Errorf("unexpected delta %q", text)
				}
				if tc.wantErr == writeErr {
					return writeErr
				}
				cancel()
				return nil
			})
			if err != tc.wantErr || requests != tc.wantCalls || calls != tc.wantCalls {
				t.Errorf("err=%v, requests=%d, callbacks=%d", err, requests, calls)
			}
			if requests > 0 && !body.closed {
				t.Error("response body was not closed")
			}
			if rest.Len() != len(secondIntroEvent+streamDone) {
				t.Error("continued reading after stop")
			}
			t.Logf("err=%v, requests=%d, callbacks=%d, closed=%t", err, requests, calls, body.closed)
		})
	}
}

// 上游已发出首段，此后没有新数据，直到 HTTP 请求超时或被调用方取消。
type stalledStream struct{ ctx context.Context }

func (s stalledStream) Read([]byte) (int, error) {
	<-s.ctx.Done()
	return 0, s.ctx.Err()
}

func TestOpenAIStreamReadDeadline(t *testing.T) {
	const timeout = 500 * time.Millisecond
	for _, tc := range []struct {
		name        string
		deadline    time.Duration
		wantElapsed time.Duration
	}{
		{"provider timeout", 0, timeout},
		{"caller deadline", 50 * time.Millisecond, 50 * time.Millisecond},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				ctx := t.Context()
				if tc.deadline > 0 {
					var cancel context.CancelFunc
					ctx, cancel = context.WithTimeout(ctx, tc.deadline)
					defer cancel()
				}
				settings := openAISettings("http://127.0.0.1/v1")
				settings.Timeout = timeout
				provider := NewOpenAICompatibleProvider(settings)
				body := &trackedBody{}
				setOpenAITransport(t, provider, func(r *http.Request) (*http.Response, error) {
					body.Reader = io.MultiReader(strings.NewReader(firstIntroEvent), stalledStream{r.Context()})
					return &http.Response{StatusCode: http.StatusOK, Body: body}, nil
				})
				req := introRequest(t, nil)
				calls := 0
				start := time.Now()
				err := provider.Stream(ctx, req.Messages, nil, req.generationConfig(), func(string) error {
					calls++
					return nil
				})
				elapsed := time.Since(start)
				var problem *ProviderError
				if tc.deadline > 0 {
					if err != context.DeadlineExceeded {
						t.Errorf("expected caller deadline, got %v", err)
					}
				} else if !errors.As(err, &problem) || problem.Code != "provider_timeout" {
					t.Errorf("expected provider_timeout, got %v", err)
				}
				if calls != 1 || !body.closed || elapsed != tc.wantElapsed {
					t.Errorf("callbacks=%d, closed=%t, elapsed=%s", calls, body.closed, elapsed)
				}
				t.Logf("err=%v, callbacks=%d, closed=%t, elapsed=%s", err, calls, body.closed, elapsed)
			})
		})
	}
}
