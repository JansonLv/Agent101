package main

import (
	"context"
	"crypto/rand"
	"time"
)

// ChatService 组织一次完整的模型调用，并记录调用编号和耗时。
type ChatService struct {
	provider ModelProvider
}

func NewChatService(provider ModelProvider) *ChatService {
	return &ChatService{provider: provider}
}

// Chat 接收已校验的请求，模型选择和用量统计交给 Provider。
func (s *ChatService) Chat(ctx context.Context, req ChatRequest) (ChatResponse, error) {
	started := time.Now()
	result, err := s.provider.Complete(ctx, req.Messages, req.Model, req.generationConfig())
	latencyMS := time.Since(started).Milliseconds()
	if err != nil {
		return ChatResponse{}, err
	}

	return ChatResponse{
		RunID:        rand.Text(),
		Text:         result.Text,
		Model:        result.Model,
		InputTokens:  result.InputTokens,
		OutputTokens: result.OutputTokens,
		LatencyMS:    latencyMS,
	}, nil
}

// Summarize 接收已校验的原文，只调用一次 Provider，结果通过校验后才组装响应。
func (s *ChatService) Summarize(ctx context.Context, req SummaryRequest) (SummaryResponse, error) {
	started := time.Now()
	registry, err := NewPromptRegistry(summaryPromptV1())
	if err != nil {
		return SummaryResponse{}, err
	}
	prompt, err := registry.Render("summary.basic", "1.0.0", map[string]string{
		"source_text": req.Text,
	})
	if err != nil {
		return SummaryResponse{}, err
	}

	reply, err := s.provider.Complete(ctx, prompt.Messages, nil, defaultGenerationConfig())
	if err != nil {
		return SummaryResponse{}, err
	}
	result, err := ParseSummary(reply.Text)
	if err != nil {
		return SummaryResponse{}, err
	}
	latencyMS := time.Since(started).Milliseconds()

	return SummaryResponse{
		RunID:         rand.Text(),
		SchemaVersion: SummarySchemaVersion,
		Result:        result,
		Model:         reply.Model,
		PromptID:      prompt.PromptID,
		PromptVersion: prompt.Version,
		InputTokens:   reply.InputTokens,
		OutputTokens:  reply.OutputTokens,
		LatencyMS:     latencyMS,
	}, nil
}
