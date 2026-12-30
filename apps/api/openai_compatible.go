package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
)

// OpenAICompatibleProvider 将网关的聊天请求转换为 Chat Completions 请求。
type OpenAICompatibleProvider struct {
	endpoint     string
	apiKey       string
	defaultModel string
	client       *http.Client
}

func NewOpenAICompatibleProvider(settings Settings) *OpenAICompatibleProvider {
	return &OpenAICompatibleProvider{
		endpoint:     strings.TrimRight(settings.BaseURL, "/") + "/chat/completions",
		apiKey:       settings.APIKey,
		defaultModel: settings.ModelName,
		client: &http.Client{
			Timeout: settings.Timeout,
			// 只向配置的地址发一次请求，不随重定向转发对话或凭据。
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
	}
}

type completionRequest struct {
	Model       string        `json:"model"`
	Messages    []ChatMessage `json:"messages"`
	Temperature float64       `json:"temperature"`
	TopP        float64       `json:"top_p"`
	MaxTokens   int           `json:"max_tokens"`
	Stream      bool          `json:"stream"`
}

func (p *OpenAICompatibleProvider) payload(messages []ChatMessage, model *string, generation GenerationConfig, stream bool) completionRequest {
	selected := p.defaultModel
	if model != nil && *model != "" {
		selected = *model
	}
	return completionRequest{
		Model:       selected,
		Messages:    messages,
		Temperature: generation.Temperature,
		TopP:        generation.TopP,
		MaxTokens:   generation.MaxOutputTokens,
		Stream:      stream,
	}
}

// send 检查 HTTP 状态，成功时由调用方读取并关闭响应体。
func (p *OpenAICompatibleProvider) send(ctx context.Context, payload completionRequest) (*http.Response, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, p.endpoint, bytes.NewReader(body))
	if err != nil {
		return nil, providerIOError(ctx, err)
	}
	req.Header.Set("Authorization", "Bearer "+p.apiKey)
	req.Header.Set("Content-Type", "application/json")
	resp, err := p.client.Do(req)
	if err != nil {
		return nil, providerIOError(ctx, err)
	}
	if err := ctx.Err(); err != nil {
		resp.Body.Close()
		return nil, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		resp.Body.Close()
		return nil, &ProviderError{
			Code:    "provider_http_error",
			Message: fmt.Sprintf("模型服务返回 HTTP %d", resp.StatusCode),
		}
	}
	return resp, nil
}

func providerIOError(ctx context.Context, err error) error {
	// 调用方的截止时间与模型服务自身的超时要分开处理。
	if ctxErr := ctx.Err(); ctxErr != nil {
		return ctxErr
	}
	var netErr net.Error
	if errors.As(err, &netErr) && netErr.Timeout() {
		return &ProviderError{Code: "provider_timeout", Message: "模型服务响应超时"}
	}
	return &ProviderError{Code: "provider_network_error", Message: "无法连接模型服务"}
}

// Complete 一次读取完整的 JSON 响应，从第一个候选中取出回答。
func (p *OpenAICompatibleProvider) Complete(ctx context.Context, messages []ChatMessage, model *string, generation GenerationConfig) (ProviderResult, error) {
	payload := p.payload(messages, model, generation, false)
	resp, err := p.send(ctx, payload)
	if err != nil {
		return ProviderResult{}, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return ProviderResult{}, providerIOError(ctx, err)
	}
	if err := ctx.Err(); err != nil {
		return ProviderResult{}, err
	}
	return parseCompletion(body, payload.Model)
}

// Stream 按兼容服务的单行 data: 格式读取增量，接收方处理完一段才继续读。
func (p *OpenAICompatibleProvider) Stream(ctx context.Context, messages []ChatMessage, model *string, generation GenerationConfig, emit func(string) error) error {
	payload := p.payload(messages, model, generation, true)
	resp, err := p.send(ctx, payload)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	reader := bufio.NewReader(resp.Body)
	for ctx.Err() == nil {
		line, err := reader.ReadBytes('\n')
		if err != nil && err != io.EOF {
			return providerIOError(ctx, err)
		}
		// 正常读到 EOF 时仍可能有最后一行没有换行符。
		if len(line) == 0 || ctx.Err() != nil {
			break
		}
		data, ok := bytes.CutPrefix(line, []byte("data:"))
		if !ok {
			continue
		}
		data = bytes.TrimSpace(data)
		if bytes.Equal(data, []byte("[DONE]")) {
			break
		}
		text, err := parseStreamDelta(data)
		if err != nil {
			return &ProviderError{Code: "invalid_provider_response", Message: "模型服务返回了无法识别的数据"}
		}
		if text == "" {
			continue
		}
		if err := emit(text); err != nil {
			return err
		}
	}
	return ctx.Err()
}

func parseCompletion(body []byte, selectedModel string) (ProviderResult, error) {
	var response struct {
		Model   any               `json:"model"`
		Choices []json.RawMessage `json:"choices"`
		Usage   json.RawMessage   `json:"usage"`
	}
	// 只要求第一个候选能提供文本，其他候选可能使用不同的内容格式。
	var first struct {
		Message struct {
			Content *string `json:"content"`
		} `json:"message"`
	}
	if json.Unmarshal(body, &response) != nil || len(response.Choices) == 0 ||
		json.Unmarshal(response.Choices[0], &first) != nil || first.Message.Content == nil {
		return ProviderResult{}, &ProviderError{Code: "invalid_provider_response", Message: "模型服务返回了无法识别的数据"}
	}
	model, _ := response.Model.(string)
	if model == "" {
		model = selectedModel
	}
	result := ProviderResult{Text: *first.Message.Content, Model: model}
	var usage map[string]json.RawMessage
	if len(response.Usage) > 0 && json.Unmarshal(response.Usage, &usage) == nil {
		result.InputTokens = tokenCount(usage["prompt_tokens"])
		result.OutputTokens = tokenCount(usage["completion_tokens"])
	}
	return result, nil
}

// 两项用量独立解析，缺失或格式不符表示未知，保留明确返回的 0。
func tokenCount(raw json.RawMessage) *int {
	var count *int
	if len(raw) == 0 || json.Unmarshal(raw, &count) != nil {
		return nil
	}
	return count
}

func parseStreamDelta(data []byte) (string, error) {
	var chunk struct {
		Choices []json.RawMessage `json:"choices"`
	}
	if err := json.Unmarshal(data, &chunk); err != nil {
		return "", err
	}
	// 统计事件可能没有候选项。有候选项时只读取第一项的新增文本。
	if len(chunk.Choices) == 0 {
		return "", nil
	}
	var first struct {
		Delta struct {
			Content any `json:"content"`
		} `json:"delta"`
	}
	if err := json.Unmarshal(chunk.Choices[0], &first); err != nil {
		return "", err
	}
	text, _ := first.Delta.Content.(string)
	return text, nil
}
