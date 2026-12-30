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
