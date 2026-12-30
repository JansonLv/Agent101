package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"io"
)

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
