package main

import (
	"encoding/json"
	"reflect"
	"slices"
	"strings"
	"testing"
)

func TestChatRequestHistory(t *testing.T) {
	const body = `{"messages":[
		{"role":"system","content":"只依据原文作答。"},
		{"role":"user","content":"订单接口会移除哪个字段？"},
		{"role":"assistant","content":"buyer_name"},
		{"role":"user","content":" 那订单导出会受影响吗？\n"}
	]}`
	var req ChatRequest
	if err := json.Unmarshal([]byte(body), &req); err != nil {
		t.Fatal(err)
	}
	if err := req.Validate(); err != nil {
		t.Fatal(err)
	}
	want := []ChatMessage{
		{Role: "system", Content: "只依据原文作答。"},
		{Role: "user", Content: "订单接口会移除哪个字段？"},
		{Role: "assistant", Content: "buyer_name"},
		{Role: "user", Content: " 那订单导出会受影响吗？\n"},
	}
	if !slices.Equal(req.Messages, want) || req.Model != nil {
		t.Fatalf("unexpected request: %+v", req)
	}
}

func TestChatRequestModel(t *testing.T) {
	for _, tc := range []struct {
		body string
		want *string
	}{
		{`{"messages":[{"role":"user","content":"你好"}],"model":null}`, nil},
		{`{"messages":[{"role":"user","content":"你好"}],"model":"demo-a"}`, new("demo-a")},
	} {
		var req ChatRequest
		if err := json.Unmarshal([]byte(tc.body), &req); err != nil {
			t.Fatal(err)
		}
		if err := req.Validate(); err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(req.Model, tc.want) {
			t.Errorf("model not preserved for %s", tc.body)
		}
	}
}

func TestChatRequestMinimumContent(t *testing.T) {
	req := ChatRequest{Messages: []ChatMessage{{Role: "system", Content: " "}}}
	if err := req.Validate(); err != nil {
		t.Fatalf("a single space meets the one-character minimum: %v", err)
	}
}

func TestChatRequestRejectsInvalidMessages(t *testing.T) {
	for _, tc := range []struct {
		name  string
		body  string
		field string
	}{
		{"missing messages", `{}`, "messages"},
		{"null messages", `{"messages":null}`, "messages"},
		{"empty messages", `{"messages":[]}`, "messages"},
		{"missing role", `{"messages":[{"content":"你好"}]}`, "messages[0].role"},
		{"wrong case", `{"messages":[{"role":"User","content":"你好"}]}`, "messages[0].role"},
		{"unknown role", `{"messages":[{"role":"user","content":"你好"},{"role":"tool","content":"结果"}]}`, "messages[1].role"},
		{"missing content", `{"messages":[{"role":"system"}]}`, "messages[0].content"},
		{"empty content", `{"messages":[{"role":"user","content":"你好"},{"role":"assistant","content":""}]}`, "messages[1].content"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var req ChatRequest
			if err := json.Unmarshal([]byte(tc.body), &req); err != nil {
				t.Fatal(err)
			}
			if err := req.Validate(); err == nil || !strings.Contains(err.Error(), tc.field) {
				t.Errorf("Validate() = %v, want error identifying %s", err, tc.field)
			}
		})
	}
}

func TestChatResponseJSON(t *testing.T) {
	for _, tc := range []struct {
		name                  string
		input, output         *int
		wantInput, wantOutput any
	}{
		{"unknown", nil, nil, nil, nil},
		{"zero input", new(0), nil, float64(0), nil},
		{"zero output", nil, new(0), nil, float64(0)},
		{"known", new(80), new(24), float64(80), float64(24)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			result := ProviderResult{
				Text: "公告未列出受影响的调用方。", Model: "demo-a",
				InputTokens: tc.input, OutputTokens: tc.output,
			}
			resp := ChatResponse{
				RunID: "run-demo-01", LatencyMS: 360,
				Text: result.Text, Model: result.Model,
				InputTokens: result.InputTokens, OutputTokens: result.OutputTokens,
			}
			data, err := json.Marshal(resp)
			if err != nil {
				t.Fatal(err)
			}
			var got map[string]any
			if err := json.Unmarshal(data, &got); err != nil {
				t.Fatal(err)
			}
			want := map[string]any{
				"run_id":        "run-demo-01",
				"text":          "公告未列出受影响的调用方。",
				"model":         "demo-a",
				"input_tokens":  tc.wantInput,
				"output_tokens": tc.wantOutput,
				"latency_ms":    float64(360),
			}
			if !reflect.DeepEqual(got, want) {
				t.Errorf("got %s, want %v", data, want)
			}
		})
	}
}
