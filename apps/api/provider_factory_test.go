package main

import (
	"strings"
	"testing"
	"time"
)

func TestProviderFactory(t *testing.T) {
	mock, err := newProvider(Settings{Provider: "mock", ModelName: "mock-1", Timeout: 30 * time.Second})
	if _, ok := mock.(MockProvider); err != nil || !ok {
		t.Fatalf("mock: got %T, err=%v", mock, err)
	}
	compatible, err := newProvider(openAISettings("http://127.0.0.1/v1"))
	if _, ok := compatible.(*OpenAICompatibleProvider); err != nil || !ok {
		t.Fatalf("openai_compatible: got %T, err=%v", compatible, err)
	}
}

func TestProviderFactoryRejectsInvalidSettings(t *testing.T) {
	for _, tc := range []struct {
		field  string
		change func(*Settings)
	}{
		{"MODEL_PROVIDER", func(s *Settings) { s.Provider = "unknown" }},
		{"MODEL_BASE_URL", func(s *Settings) { s.BaseURL = "" }},
		{"MODEL_API_KEY", func(s *Settings) { s.APIKey = " " }},
		{"MODEL_TIMEOUT_SECONDS", func(s *Settings) { s.Timeout = 0 }},
	} {
		t.Run(tc.field, func(t *testing.T) {
			settings := openAISettings("http://127.0.0.1/v1")
			tc.change(&settings)
			provider, err := newProvider(settings)
			if provider != nil || err == nil || !strings.Contains(err.Error(), tc.field) || strings.Contains(err.Error(), testAPIKey) {
				t.Errorf("expected no provider and a safe error naming %s", tc.field)
			}
		})
	}
}
