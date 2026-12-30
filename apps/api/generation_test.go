package main

import (
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"testing"
)

// 第 5 课用同一条消息检查生成参数、完整回复和流式回复。
func introRequest(t *testing.T, model *string) ChatRequest {
	t.Helper()
	req := ChatRequest{
		Messages: []ChatMessage{{Role: RoleUser, Content: "请用一句话介绍自己"}},
		Model:    model,
	}
	if err := req.Validate(); err != nil {
		t.Fatal(err)
	}
	return req
}

// 多轮用例还要检查适配器是否按顺序转发了最后一条消息之前的对话。
func introWithHistory(t *testing.T) ChatRequest {
	t.Helper()
	req := introRequest(t, nil)
	req.Messages = []ChatMessage{
		{Role: RoleSystem, Content: "请用中文回答。"},
		{Role: RoleUser, Content: "你能做什么？"},
		{Role: RoleAssistant, Content: "我能帮你整理笔记。"},
		req.Messages[0],
	}
	return req
}

func TestGenerationForwarding(t *testing.T) {
	const wantText = "Mock 回复：我收到了『请用一句话介绍自己』"
	req := introRequest(t, nil)
	messages, err := json.Marshal(req.Messages)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, extra string
		want        GenerationConfig
	}{
		{"old request", "", GenerationConfig{Temperature: 0.2, TopP: 1, MaxOutputTokens: 512}},
		{"empty object", `,"generation":{}`, GenerationConfig{Temperature: 0.2, TopP: 1, MaxOutputTokens: 512}},
		{"self introduction", `,"generation":{"max_output_tokens":128}`, GenerationConfig{Temperature: 0.2, TopP: 1, MaxOutputTokens: 128}},
		{"zero temperature", `,"model":null,"generation":{"temperature":0}`, GenerationConfig{Temperature: 0, TopP: 1, MaxOutputTokens: 512}},
		{"lower bounds", `,"generation":{"temperature":0,"top_p":0.01,"max_output_tokens":1}`, GenerationConfig{Temperature: 0, TopP: 0.01, MaxOutputTokens: 1}},
		{"upper bounds", `,"generation":{"temperature":2,"top_p":1,"max_output_tokens":8192}`, GenerationConfig{Temperature: 2, TopP: 1, MaxOutputTokens: 8192}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			provider := &recordingChatProvider{complete: MockProvider{}.Complete}
			body := `{"messages":` + string(messages) + tc.extra + "}"
			data := postChat(t, newHandlerWithProvider("test", provider), body, http.StatusOK)
			checkChatResponse(t, data, wantText, 9, 23)
			if provider.calls != 1 || provider.ctx != t.Context() || provider.model != nil || !slices.Equal(provider.messages, req.Messages) {
				t.Fatal("expected one Complete call with unchanged context, model and messages")
			}
			if provider.generation != tc.want {
				t.Fatalf("Complete generation = %+v, want %+v", provider.generation, tc.want)
			}
			t.Logf("Complete calls = %d, generation = %+v", provider.calls, provider.generation)
			checkMockStream(t, MockProvider{}, req.Messages, req.Model, provider.generation, wantText)
		})
	}
}

func TestGenerationModelLength(t *testing.T) {
	for _, n := range []int{1, 64} {
		model := strings.Repeat("模", n)
		body := `{"messages":[{"role":"user","content":"你好"}],"model":"` + model + `"}`
		provider := &recordingChatProvider{complete: MockProvider{}.Complete}
		postChat(t, newHandlerWithProvider("test", provider), body, http.StatusOK)
		if provider.calls != 1 || provider.model == nil || *provider.model != model {
			t.Errorf("expected one call with the original %d-character model", n)
		}
	}
}

func TestGenerationInvalid(t *testing.T) {
	const start = `{"messages":[{"role":"user","content":"你好"}],`
	for _, tc := range []struct {
		name, fields, field string
	}{
		{"null generation", `"generation":null`, "generation"},
		{"wrong generation type", `"generation":[]`, "generation"},
		{"null temperature", `"generation":{"temperature":null}`, "generation.temperature"},
		{"low temperature", `"generation":{"temperature":-0.1}`, "generation.temperature"},
		{"high temperature", `"generation":{"temperature":2.1}`, "generation.temperature"},
		{"wrong temperature type", `"generation":{"temperature":"0"}`, "generation.temperature"},
		{"null top_p", `"generation":{"top_p":null}`, "generation.top_p"},
		{"zero top_p", `"generation":{"top_p":0}`, "generation.top_p"},
		{"repeated top_p after null", `"generation":{"top_p":null,"top_p":0}`, "generation.top_p"},
		{"negative top_p", `"generation":{"top_p":-1}`, "generation.top_p"},
		{"high top_p", `"generation":{"top_p":1.01}`, "generation.top_p"},
		{"null limit", `"generation":{"max_output_tokens":null}`, "generation.max_output_tokens"},
		{"zero limit", `"generation":{"max_output_tokens":0}`, "generation.max_output_tokens"},
		{"all zeros", `"generation":{"temperature":0,"top_p":0,"max_output_tokens":0}`, "generation.top_p"},
		{"high limit", `"generation":{"max_output_tokens":8193}`, "generation.max_output_tokens"},
		{"fractional limit", `"generation":{"max_output_tokens":1.5}`, "generation.max_output_tokens"},
		{"empty model", `"model":""`, "model"},
		{"long model", `"model":"` + strings.Repeat("模", 65) + `"`, "model"},
		{"wrong model type", `"model":42`, "model"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			checkInvalidChatRequest(t, start+tc.fields+"}", tc.field)
		})
	}
}
