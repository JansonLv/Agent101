package main

import "fmt"

const (
	RoleSystem    = "system"
	RoleUser      = "user"
	RoleAssistant = "assistant"
)

// ChatMessage 表示对话中的一条消息，包括历史回答。
type ChatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

// ChatRequest 按对话顺序携带消息。Model 为 nil 时由服务选择模型。
type ChatRequest struct {
	Messages []ChatMessage `json:"messages"`
	Model    *string       `json:"model,omitempty"`
}

// Validate 在解码后检查消息，保留正文中的空格和换行。
func (r ChatRequest) Validate() error {
	if len(r.Messages) == 0 {
		return fmt.Errorf("messages must contain at least one message")
	}
	for i, message := range r.Messages {
		switch message.Role {
		case RoleSystem, RoleUser, RoleAssistant:
		default:
			return fmt.Errorf("messages[%d].role must be system, user or assistant", i)
		}
		if message.Content == "" {
			return fmt.Errorf("messages[%d].content must not be empty", i)
		}
	}
	return nil
}

// ProviderResult 是模型侧返回的内部结果。用量为 nil 表示未知，0 表示已知为零。
type ProviderResult struct {
	Text         string
	Model        string
	InputTokens  *int
	OutputTokens *int
}

// ChatResponse 是对外响应，包含网关记录的调用编号和耗时。
type ChatResponse struct {
	RunID        string `json:"run_id"`
	Text         string `json:"text"`
	Model        string `json:"model"`
	InputTokens  *int   `json:"input_tokens"`
	OutputTokens *int   `json:"output_tokens"`
	LatencyMS    int64  `json:"latency_ms"`
}
