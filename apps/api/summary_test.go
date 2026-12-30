package main

import (
	"encoding/json"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/gin-gonic/gin/binding"
)

func TestSummaryRequest(t *testing.T) {
	for _, tc := range []struct {
		text  string
		valid bool
	}{
		{"结构化输出必须先经过 JSON 解析和业务 Schema 校验，才能进入后续业务流程。", true},
		{strings.Repeat("字", 9), false},
		{strings.Repeat("字", 10), true},
		{strings.Repeat("字", 10_000), true},
		{strings.Repeat("字", 10_001), false},
	} {
		err := binding.Validator.ValidateStruct(SummaryRequest{Text: tc.text})
		if (err == nil) != tc.valid {
			t.Errorf("text length %d: want valid=%t, got %v", utf8.RuneCountInString(tc.text), tc.valid, err)
		}
	}
}

func TestSummaryResult(t *testing.T) {
	for _, tc := range []struct {
		result SummaryResult
		valid  bool
	}{
		{SummaryResult{"结构化输出校验", "先解析 JSON，再校验业务 Schema。", []string{"JSON", "Schema"}}, true},
		{SummaryResult{"标题", "摘要", []string{"一"}}, true},
		{SummaryResult{"标题", "摘要", []string{"一", "二", "三", "四", "五"}}, true},
		{SummaryResult{"", "摘要", []string{"一"}}, false},
		{SummaryResult{"标题", "", []string{"一"}}, false},
		{SummaryResult{"标题", "摘要", nil}, false},
		{SummaryResult{"标题", "摘要", []string{}}, false},
		{SummaryResult{"标题", "摘要", []string{"一", ""}}, false},
		{SummaryResult{"标题", "摘要", []string{"一", "二", "三", "四", "五", "六"}}, false},
	} {
		if err := binding.Validator.ValidateStruct(tc.result); (err == nil) != tc.valid {
			t.Errorf("%+v: want valid=%t, got %v", tc.result, tc.valid, err)
		}
	}
}

func TestSummaryResponseJSON(t *testing.T) {
	resp := SummaryResponse{
		SchemaVersion: SummarySchemaVersion,
		Result:        SummaryResult{"结构化输出校验", "先解析 JSON，再校验业务 Schema。", []string{"JSON", "Schema"}},
		OutputTokens:  new(0),
	}
	data, err := json.Marshal(resp)
	if err != nil {
		t.Fatal(err)
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(data, &fields); err != nil {
		t.Fatal(err)
	}
	if string(fields["schema_version"]) != `"summary.v1"` ||
		string(fields["input_tokens"]) != "null" || string(fields["output_tokens"]) != "0" {
		t.Errorf("unexpected response: %s", data)
	}
}
