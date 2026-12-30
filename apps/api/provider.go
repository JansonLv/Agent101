package main

import "context"

// ProviderError 只携带可公开的错误码和说明，避免暴露密钥或上游响应原文。
type ProviderError struct {
	Code    string
	Message string
}

func (e *ProviderError) Error() string {
	return e.Message
}

// ModelProvider 接收按对话顺序排列的消息。model 为 nil 表示未指定模型。
// generation 已补齐默认值并通过校验，普通和流式调用使用相同的参数。
// 实现应将 ctx 传给耗时操作，发现取消或超时后停止并返回 ctx.Err()。
type ModelProvider interface {
	// Complete 一次返回完整回答、实际模型和可用的 Token 用量。
	// 仅在 err 为 nil 时使用返回的结果。
	Complete(ctx context.Context, messages []ChatMessage, model *string, generation GenerationConfig) (ProviderResult, error)

	// Stream 按顺序同步调用 emit，每次只传新增文本。正常结束返回 nil。
	// emit 返回错误时立即停止并返回该错误。方法返回后不再调用 emit。
	// 如果 emit 可能阻塞，调用方也应在回调中响应 ctx 的取消信号。
	Stream(ctx context.Context, messages []ChatMessage, model *string, generation GenerationConfig, emit func(string) error) error
}
