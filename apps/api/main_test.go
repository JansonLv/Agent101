package main

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func testMockHandler(t *testing.T) http.Handler {
	t.Helper()
	setupSettings(t, "")
	handler, err := newHandler()
	if err != nil {
		t.Fatal(err)
	}
	return handler
}

func TestHealth(t *testing.T) {
	checkHealth(t, testMockHandler(t), "mock")
}

func checkHealth(t *testing.T, handler http.Handler, provider string) {
	t.Helper()
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/health", nil))

	if response.Code != http.StatusOK {
		t.Fatalf("GET /health: got %d, want 200", response.Code)
	}
	if got, _, _ := strings.Cut(response.Header().Get("Content-Type"), ";"); got != "application/json" {
		t.Errorf("Content-Type = %q, want application/json", got)
	}
	var body map[string]any
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatalf("invalid JSON: %v", err)
	}
	if len(body) != 2 || body["status"] != "ok" || body["provider"] != provider {
		t.Errorf(`got %s, want {"status":"ok","provider":%q}`, response.Body, provider)
	}
}

func TestRouting(t *testing.T) {
	handler := testMockHandler(t)
	for _, tc := range []struct {
		method string
		path   string
		want   int
	}{
		{http.MethodHead, "/health", http.StatusOK},
		{http.MethodHead, "/docs", http.StatusOK},
		{http.MethodGet, "/healthy", http.StatusNotFound},
		{http.MethodGet, "/health/", http.StatusNotFound},
		{http.MethodGet, "/docs/", http.StatusNotFound},
		{http.MethodPost, "/v1/chat/", http.StatusNotFound},
		{http.MethodPost, "/v1/summaries/", http.StatusNotFound},
		{http.MethodGet, "/v1/chat/stream", http.StatusNotFound},
		{http.MethodPost, "/health", http.StatusMethodNotAllowed},
		{http.MethodPost, "/docs", http.StatusMethodNotAllowed},
		{http.MethodGet, "/v1/chat", http.StatusMethodNotAllowed},
		{http.MethodGet, "/v1/summaries", http.StatusMethodNotAllowed},
	} {
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, httptest.NewRequest(tc.method, tc.path, nil))
		if response.Code != tc.want {
			t.Errorf("%s %s: got %d, want %d", tc.method, tc.path, response.Code, tc.want)
		}
		if tc.want == http.StatusOK {
			continue
		}
		wantBody := "404 page not found\n"
		if tc.want == http.StatusMethodNotAllowed {
			wantBody = "Method Not Allowed\n"
			wantAllow := "GET, HEAD"
			if tc.path == "/v1/chat" || tc.path == "/v1/summaries" {
				wantAllow = "POST"
			}
			if got := response.Header().Get("Allow"); got != wantAllow {
				t.Errorf("%s %s: Allow = %q, want %q", tc.method, tc.path, got, wantAllow)
			}
		}
		if got := response.Body.String(); got != wantBody {
			t.Errorf("%s %s: body = %q, want %q", tc.method, tc.path, got, wantBody)
		}
		if got := response.Header().Get("Content-Type"); got != "text/plain; charset=utf-8" {
			t.Errorf("%s %s: unexpected Content-Type %q", tc.method, tc.path, got)
		}
	}
}

func TestDocs(t *testing.T) {
	server := httptest.NewServer(testMockHandler(t))
	defer server.Close()
	response, err := server.Client().Get(server.URL + "/docs")
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()

	if response.StatusCode != http.StatusOK {
		t.Fatalf("GET /docs: got %d, want 200", response.StatusCode)
	}
	if got, _, _ := strings.Cut(response.Header.Get("Content-Type"), ";"); got != "text/html" {
		t.Errorf("Content-Type = %q, want text/html", got)
	}
	body, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatal(err)
	}
	page := string(body)
	for _, want := range []string{
		"Agent Platform API", "0.1.0", "GET /health", `href="/health"`,
		`{"status":"ok","provider":"mock"}`, "openai_compatible",
		"POST /v1/chat", "application/json", "messages", "Mock 回复：我收到了『再见』", "mock-1", "422",
		"generation", "max_output_tokens", "temperature", "top_p", "502", "provider_timeout", "run_id",
		"POST /v1/summaries", summarySource, "summary.v1", "summary.basic", "invalid_structured_output",
	} {
		if !strings.Contains(page, want) {
			t.Errorf("GET /docs: missing %q", want)
		}
	}
	t.Logf("GET /docs over loopback: HTTP %d", response.StatusCode)
}
