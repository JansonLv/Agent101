package main

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"testing"
	"testing/synctest"
	"time"
)

// 记录服务实际传入的参数，再交给每个用例指定的实现。
type recordingChatProvider struct {
	complete   func(context.Context, []ChatMessage, *string, GenerationConfig) (ProviderResult, error)
	calls      int
	ctx        context.Context
	messages   []ChatMessage
	model      *string
	generation GenerationConfig
}

func (p *recordingChatProvider) Complete(ctx context.Context, messages []ChatMessage, model *string, generation GenerationConfig) (ProviderResult, error) {
	p.calls++
	p.ctx, p.messages, p.model = ctx, slices.Clone(messages), model
	p.generation = generation
	return p.complete(ctx, messages, model, generation)
}

func (*recordingChatProvider) Stream(context.Context, []ChatMessage, *string, GenerationConfig, func(string) error) error {
	panic("ChatService.Chat unexpectedly called Stream")
}

func orderChatRequest(t *testing.T, model *string) ChatRequest {
	t.Helper()
	req := ChatRequest{
		Messages: []ChatMessage{
			{Role: RoleSystem, Content: "只依据原文作答，缺少的信息请明确说明。"},
			{Role: RoleUser, Content: "订单接口将在下月移除 buyer_name 字段。请用一句话概括变更，并说明影响哪些调用方。"},
			{Role: RoleAssistant, Content: "订单接口下月将移除 buyer_name 字段，公告未列出受影响的调用方。"},
			{Role: RoleUser, Content: "那订单导出会受影响吗？"},
		},
		Model: model,
	}
	if err := req.Validate(); err != nil {
		t.Fatal(err)
	}
	return req
}

func TestChatServiceMock(t *testing.T) {
	req := orderChatRequest(t, nil)
	wantMessages := slices.Clone(req.Messages)
	provider := &recordingChatProvider{complete: MockProvider{}.Complete}
	service := NewChatService(provider)
	var previousID string
	for call := 1; call <= 2; call++ {
		got, err := service.Chat(t.Context(), req)
		if err != nil {
			t.Fatal(err)
		}
		if provider.calls != call || provider.model != nil {
			t.Fatalf("after request %d: Complete calls = %d, model = %v", call, provider.calls, provider.model)
		}
		if provider.generation != (GenerationConfig{Temperature: 0.2, TopP: 1, MaxOutputTokens: 512}) {
			t.Errorf("default generation = %+v", provider.generation)
		}
		if provider.ctx != t.Context() || !slices.Equal(provider.messages, wantMessages) {
			t.Fatal("Mock did not receive the original context and messages")
		}
		if got.Text != "Mock 回复：我收到了『那订单导出会受影响吗？』" || got.Model != "mock-1" {
			t.Errorf("unexpected reply: %q (%s)", got.Text, got.Model)
		}
		if got.InputTokens == nil || *got.InputTokens != 11 || got.OutputTokens == nil || *got.OutputTokens != 25 {
			t.Error("expected simulated input/output usage of 11/25")
		}
		if got.RunID == "" || got.RunID == previousID || got.LatencyMS < 0 {
			t.Errorf("run_id = %q, previous = %q, latency_ms = %d", got.RunID, previousID, got.LatencyMS)
		}
		t.Logf("request %d: run_id=%s latency_ms=%d", call, got.RunID, got.LatencyMS)
		previousID = got.RunID
	}
}

func TestChatServiceProvider(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx := t.Context()
		req := orderChatRequest(t, new("requested-model"))
		wantMessages := slices.Clone(req.Messages)
		provider := &recordingChatProvider{
			complete: func(ctx context.Context, messages []ChatMessage, model *string, generation GenerationConfig) (ProviderResult, error) {
				time.Sleep(37 * time.Millisecond)
				result, err := exampleProvider{}.Complete(ctx, messages, model, generation)
				result.OutputTokens = new(0)
				return result, err
			},
		}
		got, err := NewChatService(provider).Chat(ctx, req)
		if err != nil {
			t.Fatal(err)
		}
		if provider.calls != 1 || provider.ctx != ctx || !slices.Equal(provider.messages, wantMessages) {
			t.Fatalf("expected one Complete call with the original context and messages, got %d calls, messages = %#v", provider.calls, provider.messages)
		}
		if provider.model == nil || *provider.model != "requested-model" {
			t.Fatal("requested model was not forwarded")
		}
		if got.Text != "公告未列出受影响的调用方。" || got.Model != "demo-a" {
			t.Errorf("unexpected provider reply: %q (%s)", got.Text, got.Model)
		}
		if got.LatencyMS != 37 {
			t.Errorf("latency_ms = %d, want 37", got.LatencyMS)
		}
		data, err := json.Marshal(got)
		if err != nil {
			t.Fatal(err)
		}
		var fields map[string]json.RawMessage
		if err := json.Unmarshal(data, &fields); err != nil {
			t.Fatal(err)
		}
		if string(fields["input_tokens"]) != "null" || string(fields["output_tokens"]) != "0" {
			t.Errorf("expected null input and zero output, got %s", data)
		}
	})
}

func TestChatServiceProviderError(t *testing.T) {
	wantErr := errors.New("provider failed")
	provider := &recordingChatProvider{
		complete: func(context.Context, []ChatMessage, *string, GenerationConfig) (ProviderResult, error) {
			return ProviderResult{Text: "未完成的回答"}, wantErr
		},
	}
	got, err := NewChatService(provider).Chat(t.Context(), orderChatRequest(t, nil))
	if !errors.Is(err, wantErr) || got != (ChatResponse{}) || provider.calls != 1 {
		t.Errorf("got response %+v, error %v, Complete calls %d", got, err, provider.calls)
	}
}
