package main

import (
	"encoding/json"
	"fmt"
	"unicode/utf8"
)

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

// GenerationConfig 是传给 Provider 的生成参数，字段名沿用网关协议。
type GenerationConfig struct {
	Temperature     float64 `json:"temperature"`
	TopP            float64 `json:"top_p"`
	MaxOutputTokens int     `json:"max_output_tokens"`
}

func defaultGenerationConfig() GenerationConfig {
	return GenerationConfig{Temperature: 0.2, TopP: 1, MaxOutputTokens: 512}
}

// ChatRequest 按对话顺序携带消息。Model 为 nil 时由服务选择模型。
type ChatRequest struct {
	Messages   []ChatMessage     `json:"messages"`
	Model      *string           `json:"model,omitempty"`
	Generation *GenerationConfig `json:"generation,omitempty"`
}

// 直接用 Go 构造的请求也可以省略整组参数。
func (r ChatRequest) generationConfig() GenerationConfig {
	if r.Generation == nil {
		return defaultGenerationConfig()
	}
	return *r.Generation
}

type invalidChatField string

func (field invalidChatField) Error() string {
	return string(field) + " has an invalid value"
}

// UnmarshalJSON 预填默认值。省略时保留默认值，显式 0 会覆盖它，null 则清空指针。
func (r *ChatRequest) UnmarshalJSON(data []byte) error {
	type generationInput struct {
		Temperature     *float64 `json:"temperature"`
		TopP            *float64 `json:"top_p"`
		MaxOutputTokens *int     `json:"max_output_tokens"`
	}
	var input struct {
		Messages   []ChatMessage    `json:"messages"`
		Model      *string          `json:"model"`
		Generation *generationInput `json:"generation"`
	}
	defaults := defaultGenerationConfig()
	input.Generation = &generationInput{
		Temperature:     &defaults.Temperature,
		TopP:            &defaults.TopP,
		MaxOutputTokens: &defaults.MaxOutputTokens,
	}
	if err := json.Unmarshal(data, &input); err != nil {
		if e, ok := err.(*json.UnmarshalTypeError); ok && e.Field != "" {
			return invalidChatField(e.Field)
		}
		return err
	}
	g := input.Generation
	switch {
	case g == nil:
		return invalidChatField("generation")
	case g.Temperature == nil:
		return invalidChatField("generation.temperature")
	case g.TopP == nil:
		return invalidChatField("generation.top_p")
	case g.MaxOutputTokens == nil:
		return invalidChatField("generation.max_output_tokens")
	}
	// 重复字段可能让解码器重新分配指针，取解码结束时的值。
	*r = ChatRequest{
		Messages: input.Messages,
		Model:    input.Model,
		Generation: &GenerationConfig{
			Temperature:     *g.Temperature,
			TopP:            *g.TopP,
			MaxOutputTokens: *g.MaxOutputTokens,
		},
	}
	return nil
}

// Validate 在解码后检查消息、模型名和生成参数，保留正文中的空格和换行。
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
	if r.Model != nil && (*r.Model == "" || utf8.RuneCountInString(*r.Model) > 64) {
		return fmt.Errorf("model must contain 1 to 64 characters")
	}
	g := r.generationConfig()
	if !(g.Temperature >= 0 && g.Temperature <= 2) {
		return fmt.Errorf("generation.temperature must be between 0 and 2")
	}
	if !(g.TopP > 0 && g.TopP <= 1) {
		return fmt.Errorf("generation.top_p must be greater than 0 and at most 1")
	}
	if g.MaxOutputTokens < 1 || g.MaxOutputTokens > 8192 {
		return fmt.Errorf("generation.max_output_tokens must be between 1 and 8192")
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
