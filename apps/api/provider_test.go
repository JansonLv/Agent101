package main

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
)

// exampleProvider 只演示接口的用法，回答由测试给定，不根据消息生成。
type exampleProvider struct{}

func (exampleProvider) Complete(ctx context.Context, _ []ChatMessage, _ *string, _ GenerationConfig) (ProviderResult, error) {
	if err := ctx.Err(); err != nil {
		return ProviderResult{}, err
	}
	return ProviderResult{Text: "公告未列出受影响的调用方。", Model: "demo-a"}, nil
}

func (exampleProvider) Stream(ctx context.Context, _ []ChatMessage, _ *string, _ GenerationConfig, emit func(string) error) error {
	for _, delta := range []string{"公告未列出", "受影响的调用方。"} {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := emit(delta); err != nil {
			return err
		}
	}
	return ctx.Err()
}

func TestModelProvider(t *testing.T) {
	var provider ModelProvider = exampleProvider{}
	req := ChatRequest{Messages: []ChatMessage{
		{Role: RoleSystem, Content: "只依据原文作答。"},
		{Role: RoleUser, Content: "订单接口会移除哪个字段？"},
		{Role: RoleAssistant, Content: "buyer_name"},
		{Role: RoleUser, Content: " 那订单导出会受影响吗？\n"},
	}}

	t.Run("complete and stream", func(t *testing.T) {
		result, err := provider.Complete(t.Context(), req.Messages, req.Model, req.generationConfig())
		if err != nil {
			t.Fatal(err)
		}
		want := ProviderResult{Text: "公告未列出受影响的调用方。", Model: "demo-a"}
		if result != want {
			t.Fatalf("Complete() = %+v, want %+v", result, want)
		}

		var deltas []string
		err = provider.Stream(t.Context(), req.Messages, req.Model, req.generationConfig(), func(delta string) error {
			deltas = append(deltas, delta)
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(deltas, []string{"公告未列出", "受影响的调用方。"}) || strings.Join(deltas, "") != result.Text {
			t.Errorf("unexpected stream deltas: %q", deltas)
		}
	})

	t.Run("already canceled", func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		if _, err := provider.Complete(ctx, req.Messages, req.Model, req.generationConfig()); !errors.Is(err, context.Canceled) {
			t.Errorf("Complete() error = %v, want context.Canceled", err)
		}
		err := provider.Stream(ctx, req.Messages, req.Model, req.generationConfig(), func(string) error {
			t.Error("unexpected delta after cancellation")
			return nil
		})
		if !errors.Is(err, context.Canceled) {
			t.Errorf("Stream() error = %v, want context.Canceled", err)
		}
	})

	t.Run("cancel after first delta", func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		calls := 0
		err := provider.Stream(ctx, req.Messages, req.Model, req.generationConfig(), func(string) error {
			calls++
			cancel()
			return nil
		})
		if !errors.Is(err, context.Canceled) || calls != 1 {
			t.Errorf("Stream() error = %v, calls = %d, want context.Canceled and 1 call", err, calls)
		}
	})

	t.Run("emit error", func(t *testing.T) {
		writeErr := errors.New("write failed")
		calls := 0
		err := provider.Stream(t.Context(), req.Messages, req.Model, req.generationConfig(), func(string) error {
			calls++
			return writeErr
		})
		if !errors.Is(err, writeErr) || calls != 1 {
			t.Errorf("Stream() error = %v, calls = %d, want write error and 1 call", err, calls)
		}
	})
}
