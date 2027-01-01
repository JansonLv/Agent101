package main

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"slices"
	"testing"
	"testing/synctest"
	"time"
)

const summarySource = "结构化输出必须先经过 JSON 解析和业务 Schema 校验，才能进入后续业务流程。"

func TestSummarize(t *testing.T) {
	provider := &recordingChatProvider{complete: MockProvider{}.Complete}
	service := NewChatService(provider)
	wantMessages := []ChatMessage{
		{Role: RoleSystem, Content: wantSummarySystem},
		{Role: RoleUser, Content: "请总结下面的原文：\n\n" + summarySource},
	}
	wantResult := SummaryResult{"Mock 摘要", wantMessages[1].Content, []string{"mock", "summary"}}
	var previousID string
	for call := 1; call <= 2; call++ {
		got, err := service.Summarize(t.Context(), SummaryRequest{Text: summarySource})
		if err != nil {
			t.Fatal(err)
		}
		if provider.calls != call || provider.ctx != t.Context() || !slices.Equal(provider.messages, wantMessages) {
			t.Fatalf("Complete calls = %d, messages = %#v", provider.calls, provider.messages)
		}
		if provider.model != nil || provider.generation != defaultGenerationConfig() {
			t.Errorf("unexpected model or generation: %v, %+v", provider.model, provider.generation)
		}
		if got.PromptID != "summary.basic" || got.PromptVersion != "1.0.0" || got.SchemaVersion != "summary.v1" {
			t.Errorf("unexpected prompt or schema: %+v", got)
		}
		if got.Model != "mock-1" || !reflect.DeepEqual(got.Result, wantResult) {
			t.Errorf("unexpected summary: %+v", got)
		}
		if got.InputTokens == nil || *got.InputTokens != 54 || got.OutputTokens == nil || *got.OutputTokens != 118 {
			t.Fatal("expected Mock usage 54/118")
		}
		if got.RunID == "" || got.RunID == previousID || got.LatencyMS < 0 {
			t.Errorf("run_id = %q, previous = %q, latency_ms = %d", got.RunID, previousID, got.LatencyMS)
		}
		t.Logf("request %d: run_id=%s, model=%s, usage=%d/%d", call, got.RunID, got.Model, *got.InputTokens, *got.OutputTokens)
		previousID = got.RunID
	}
}

func TestSummarizeUsage(t *testing.T) {
	for _, tc := range []struct {
		input, output         *int
		wantInput, wantOutput string
	}{
		{new(12), new(0), "12", "0"},
		{nil, new(7), "null", "7"},
	} {
		synctest.Test(t, func(t *testing.T) {
			provider := &recordingChatProvider{
				complete: func(context.Context, []ChatMessage, *string, GenerationConfig) (ProviderResult, error) {
					time.Sleep(37 * time.Millisecond)
					return ProviderResult{
						Text:  `{"title":"测试","summary":"这是一个有效摘要","keywords":["测试"]}`,
						Model: "demo-a", InputTokens: tc.input, OutputTokens: tc.output,
					}, nil
				},
			}
			got, err := NewChatService(provider).Summarize(t.Context(), SummaryRequest{Text: summarySource})
			if err != nil || provider.calls != 1 || got.Model != "demo-a" || got.Result.Title != "测试" || got.LatencyMS != 37 {
				t.Fatalf("response = %+v, error = %v, calls = %d", got, err, provider.calls)
			}
			data, err := json.Marshal(got)
			if err != nil {
				t.Fatal(err)
			}
			var fields map[string]json.RawMessage
			if err := json.Unmarshal(data, &fields); err != nil {
				t.Fatal(err)
			}
			if string(fields["input_tokens"]) != tc.wantInput || string(fields["output_tokens"]) != tc.wantOutput {
				t.Errorf("want usage %s/%s, got %s", tc.wantInput, tc.wantOutput, data)
			}
			t.Logf("usage=%s/%s, latency_ms=%d", fields["input_tokens"], fields["output_tokens"], got.LatencyMS)
		})
	}
}

func TestSummarizeErrors(t *testing.T) {
	for _, tc := range []struct {
		name, text  string
		providerErr error
	}{
		{"provider failure", "未完成的回答", &ProviderError{Code: "provider_timeout", Message: "timeout"}},
		{"invalid JSON", "not json", nil},
		{"missing fields", `{"title":"只有标题"}`, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			provider := &recordingChatProvider{
				complete: func(context.Context, []ChatMessage, *string, GenerationConfig) (ProviderResult, error) {
					return ProviderResult{Text: tc.text, Model: "demo-a"}, tc.providerErr
				},
			}
			got, err := NewChatService(provider).Summarize(t.Context(), SummaryRequest{Text: summarySource})
			if provider.calls != 1 || !reflect.DeepEqual(got, SummaryResponse{}) {
				t.Fatalf("response = %+v, calls = %d", got, provider.calls)
			}
			var invalid *StructuredOutputError
			if tc.providerErr != nil {
				if !errors.Is(err, tc.providerErr) {
					t.Errorf("want original provider error, got %v", err)
				}
			} else if !errors.As(err, &invalid) {
				t.Errorf("want StructuredOutputError, got %v", err)
			}
		})
	}
}
