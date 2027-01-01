package main

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

// MockProvider 在本地模拟普通聊天和结构化摘要，无需配置或密钥。
type MockProvider struct{}

// Complete 根据系统消息选择回复格式，模拟结果不受生成参数影响。
func (MockProvider) Complete(ctx context.Context, messages []ChatMessage, model *string, _ GenerationConfig) (ProviderResult, error) {
	if err := ctx.Err(); err != nil {
		return ProviderResult{}, err
	}

	var lastUserMessage string
	for i := len(messages) - 1; i >= 0; i-- {
		if messages[i].Role == RoleUser {
			lastUserMessage = messages[i].Content
			break
		}
	}

	modelName := "mock-1"
	if model != nil && *model != "" {
		modelName = *model
	}

	// 只认系统消息中的任务标记，避免把用户原文当成指令。
	isSummary := slices.ContainsFunc(messages, func(msg ChatMessage) bool {
		return msg.Role == RoleSystem && strings.Contains(msg.Content, "TASK: summarize_json")
	})
	var text string
	if isSummary {
		chars := []rune(lastUserMessage)
		data, err := json.Marshal(SummaryResult{
			Title:    "Mock 摘要",
			Summary:  string(chars[:min(80, len(chars))]),
			Keywords: []string{"mock", "summary"},
		})
		if err != nil {
			return ProviderResult{}, err
		}
		text = string(data)
	} else {
		text = "Mock 回复：我收到了『" + lastUserMessage + "』"
	}

	// 用 Unicode 字符数模拟用量，不能用于真实计费。
	return ProviderResult{
		Text:         text,
		Model:        modelName,
		InputTokens:  new(utf8.RuneCountInString(lastUserMessage)),
		OutputTokens: new(utf8.RuneCountInString(text)),
	}, nil
}

func (p MockProvider) Stream(ctx context.Context, messages []ChatMessage, model *string, generation GenerationConfig, emit func(string) error) error {
	result, err := p.Complete(ctx, messages, model, generation)
	if err != nil {
		return err
	}
	for _, char := range result.Text {
		select {
		case <-ctx.Done():
		case <-time.After(30 * time.Millisecond):
		}
		// 即使计时结束和取消同时发生，也先检查取消再发出字符。
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := emit(string(char)); err != nil {
			return err
		}
	}
	return ctx.Err()
}
