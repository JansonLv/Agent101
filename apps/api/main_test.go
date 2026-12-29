package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestHealth(t *testing.T) {
	response := httptest.NewRecorder()
	newHandler().ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/health", nil))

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
	if len(body) != 1 || body["status"] != "ok" {
		t.Errorf(`got %s, want {"status":"ok"}`, response.Body)
	}
}

func TestRouting(t *testing.T) {
	handler := newHandler()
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
		{http.MethodPost, "/health", http.StatusMethodNotAllowed},
		{http.MethodPost, "/docs", http.StatusMethodNotAllowed},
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
			if got := response.Header().Get("Allow"); got != "GET, HEAD" {
				t.Errorf("%s %s: Allow = %q, want GET, HEAD", tc.method, tc.path, got)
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
	response := httptest.NewRecorder()
	newHandler().ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/docs", nil))

	if response.Code != http.StatusOK {
		t.Fatalf("GET /docs: got %d, want 200", response.Code)
	}
	if got, _, _ := strings.Cut(response.Header().Get("Content-Type"), ";"); got != "text/html" {
		t.Errorf("Content-Type = %q, want text/html", got)
	}
	for _, want := range []string{
		"Agent Platform API", "0.1.0", "GET /health", `href="/health"`,
		"POST /v1/chat", "application/json", "messages", "Mock 回复：我收到了『再见』", "mock-1", "422",
	} {
		if !strings.Contains(response.Body.String(), want) {
			t.Errorf("GET /docs: missing %q", want)
		}
	}
}
