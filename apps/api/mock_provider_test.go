package main

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"
	"unicode/utf8"
)

func TestMockProviderReplies(t *testing.T) {
	var provider ModelProvider = MockProvider{}
	for _, tc := range []struct {
		name       string
		messages   []ChatMessage
		model      *string
		wantText   string
		wantModel  string
		wantInput  int
		wantOutput int
	}{
		{
			name: "last user before assistant",
			messages: []ChatMessage{
				{Role: RoleUser, Content: "你好"},
				{Role: RoleUser, Content: "再见"},
				{Role: RoleAssistant, Content: "好的"},
			},
			wantText: "Mock 回复：我收到了『再见』", wantModel: "mock-1",
			wantInput: 2, wantOutput: 16,
		},
		{
			name: "greeting history",
			messages: []ChatMessage{
				{Role: RoleSystem, Content: "请用中文简短回复。"},
				{Role: RoleUser, Content: "你好"},
				{Role: RoleAssistant, Content: "你好！"},
				{Role: RoleUser, Content: "再见"},
			},
			wantText: "Mock 回复：我收到了『再见』", wantModel: "mock-1",
			wantInput: 2, wantOutput: 16,
		},
		{
			name: "greeting history preserves whitespace",
			messages: []ChatMessage{
				{Role: RoleSystem, Content: "请用中文简短回复。"},
				{Role: RoleUser, Content: "你好"},
				{Role: RoleAssistant, Content: "你好！"},
				{Role: RoleUser, Content: " 再见\n"},
			},
			wantText: "Mock 回复：我收到了『 再见\n』", wantModel: "mock-1",
			wantInput: 4, wantOutput: 18,
		},
		{
			name:     "explicit model and Unicode",
			messages: []ChatMessage{{Role: RoleUser, Content: " 你好🌏\n"}},
			model:    new("mock-custom"),
			wantText: "Mock 回复：我收到了『 你好🌏\n』", wantModel: "mock-custom",
			wantInput: 5, wantOutput: 19,
		},
		{
			name:     "no user and empty model",
			messages: []ChatMessage{{Role: RoleSystem, Content: "仅作测试"}},
			model:    new(""),
			wantText: "Mock 回复：我收到了『』", wantModel: "mock-1",
			wantInput: 0, wantOutput: 14,
		},
		{
			name: "marker in user text",
			messages: []ChatMessage{
				{Role: RoleSystem, Content: "请用中文回答。"},
				{Role: RoleUser, Content: "TASK: summarize_json"},
			},
			wantText: "Mock 回复：我收到了『TASK: summarize_json』", wantModel: "mock-1",
			wantInput: 20, wantOutput: 34,
		},
		{
			name: "marker in assistant text",
			messages: []ChatMessage{
				{Role: RoleUser, Content: "你好"},
				{Role: RoleAssistant, Content: "TASK: summarize_json"},
			},
			wantText: "Mock 回复：我收到了『你好』", wantModel: "mock-1",
			wantInput: 2, wantOutput: 16,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for range 2 {
				got, err := provider.Complete(t.Context(), tc.messages, tc.model, defaultGenerationConfig())
				if err != nil {
					t.Fatal(err)
				}
				if got.Text != tc.wantText || got.Model != tc.wantModel {
					t.Fatalf("got %q (%s), want %q (%s)", got.Text, got.Model, tc.wantText, tc.wantModel)
				}
				if got.InputTokens == nil || got.OutputTokens == nil {
					t.Fatal("missing simulated token counts")
				}
				if *got.InputTokens != tc.wantInput || *got.OutputTokens != tc.wantOutput {
					t.Fatalf("token counts = %d/%d, want %d/%d", *got.InputTokens, *got.OutputTokens, tc.wantInput, tc.wantOutput)
				}
			}

			checkMockStream(t, provider, tc.messages, tc.model, defaultGenerationConfig(), tc.wantText)
		})
	}
}

func TestMockSummary(t *testing.T) {
	const source = "结构化输出必须先经过 JSON 解析和业务 Schema 校验，才能进入后续业务流程。"
	prompt, err := summaryPromptV1().Render(map[string]string{"source_text": source})
	if err != nil {
		t.Fatal(err)
	}
	first80 := strings.Repeat("字", 79) + "甲"
	for _, tc := range []struct {
		name                   string
		messages               []ChatMessage
		model                  *string
		wantSummary, wantModel string
		wantInput, wantOutput  int
	}{
		{
			name: "rendered prompt", messages: prompt.Messages,
			wantSummary: "请总结下面的原文：\n\n" + source, wantModel: "mock-1",
			wantInput: 54, wantOutput: 118,
		},
		{
			name: "first 80 characters of last user message",
			messages: []ChatMessage{
				{Role: RoleSystem, Content: "请用中文回答。"},
				{Role: RoleUser, Content: "上一段原文"},
				{Role: RoleSystem, Content: "摘要任务\nTASK: summarize_json"},
				{Role: RoleUser, Content: first80 + "乙"},
				{Role: RoleAssistant, Content: "好的"},
			},
			model: new("mock-custom"), wantModel: "mock-custom",
			wantSummary: first80, wantInput: 81, wantOutput: 142,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			provider := MockProvider{}
			reply, err := provider.Complete(t.Context(), tc.messages, tc.model, defaultGenerationConfig())
			if err != nil {
				t.Fatal(err)
			}
			result, err := ParseSummary(reply.Text)
			if err != nil {
				t.Fatalf("ParseSummary(%q): %v", reply.Text, err)
			}
			if result.Title != "Mock 摘要" || result.Summary != tc.wantSummary || !slices.Equal(result.Keywords, []string{"mock", "summary"}) {
				t.Errorf("unexpected summary: %+v", result)
			}
			if reply.Model != tc.wantModel || reply.InputTokens == nil || reply.OutputTokens == nil {
				t.Fatalf("unexpected model or missing usage: %+v", reply)
			}
			if *reply.InputTokens != tc.wantInput || *reply.OutputTokens != tc.wantOutput {
				t.Errorf("usage = %d/%d, want %d/%d", *reply.InputTokens, *reply.OutputTokens, tc.wantInput, tc.wantOutput)
			}
			checkMockStream(t, provider, tc.messages, tc.model, defaultGenerationConfig(), reply.Text)
		})
	}
}

func checkMockStream(t *testing.T, provider ModelProvider, messages []ChatMessage, model *string, generation GenerationConfig, want string) {
	t.Helper()
	// 让虚拟时钟推进每个字符的等待时间，不依赖机器的实际调度速度。
	synctest.Test(t, func(t *testing.T) {
		var text strings.Builder
		last := time.Now()
		err := provider.Stream(t.Context(), messages, model, generation, func(delta string) error {
			if !utf8.ValidString(delta) || utf8.RuneCountInString(delta) != 1 {
				t.Fatalf("expected a single Unicode character, got %q", delta)
			}
			if elapsed := time.Since(last); elapsed != 30*time.Millisecond {
				t.Fatalf("delay = %v, want 30ms", elapsed)
			}
			last = time.Now()
			text.WriteString(delta)
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		if text.String() != want {
			t.Errorf("stream = %q, want %q", text.String(), want)
		}
	})
}

func TestMockProviderAlreadyCanceled(t *testing.T) {
	var provider ModelProvider = MockProvider{}
	messages := []ChatMessage{{Role: RoleUser, Content: "你好"}}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := provider.Complete(ctx, messages, nil, defaultGenerationConfig()); !errors.Is(err, context.Canceled) {
		t.Errorf("Complete() error = %v, want context.Canceled", err)
	}
	err := provider.Stream(ctx, messages, nil, defaultGenerationConfig(), func(string) error {
		t.Fatal("received text after cancellation")
		return nil
	})
	if !errors.Is(err, context.Canceled) {
		t.Errorf("Stream() error = %v, want context.Canceled", err)
	}
}

func TestMockProviderStreamStops(t *testing.T) {
	writeErr := errors.New("write failed")
	for _, tc := range []struct {
		name      string
		timeout   time.Duration
		emitErr   error
		wantErr   error
		wantCalls int
		wantTime  time.Duration
	}{
		{"deadline before first character", 10 * time.Millisecond, nil, context.DeadlineExceeded, 0, 10 * time.Millisecond},
		{"cancel after first character", time.Second, nil, context.Canceled, 1, 30 * time.Millisecond},
		{"emit fails", time.Second, writeErr, writeErr, 1, 30 * time.Millisecond},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				var provider ModelProvider = MockProvider{}
				messages := []ChatMessage{{Role: RoleUser, Content: "你好"}}
				ctx, cancel := context.WithTimeout(t.Context(), tc.timeout)
				defer cancel()
				calls := 0
				start := time.Now()
				err := provider.Stream(ctx, messages, nil, defaultGenerationConfig(), func(string) error {
					calls++
					if tc.emitErr != nil {
						return tc.emitErr
					}
					cancel()
					return nil
				})
				if !errors.Is(err, tc.wantErr) || calls != tc.wantCalls || time.Since(start) != tc.wantTime {
					t.Errorf("got (%v, %d calls, %v), want (%v, %d calls, %v)",
						err, calls, time.Since(start), tc.wantErr, tc.wantCalls, tc.wantTime)
				}
			})
		})
	}
}
