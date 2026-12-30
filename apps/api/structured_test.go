package main

import (
	"errors"
	"reflect"
	"testing"
)

func TestParseSummary(t *testing.T) {
	for _, tc := range []struct {
		raw  string
		want SummaryResult
	}{
		{
			`{"title":"测试","summary":"这是一个有效摘要","keywords":["测试"]}`,
			SummaryResult{"测试", "这是一个有效摘要", []string{"测试"}},
		},
		{
			` {"title":"标题","summary":"第一行\n第二行","keywords":["一","二","三","四","五"]} `,
			SummaryResult{"标题", "第一行\n第二行", []string{"一", "二", "三", "四", "五"}},
		},
	} {
		got, err := ParseSummary(tc.raw)
		if err != nil || !reflect.DeepEqual(got, tc.want) {
			t.Errorf("ParseSummary(%q) = (%+v, %v), want (%+v, nil)", tc.raw, got, err, tc.want)
		}
	}
}

func TestParseSummaryRejectsInvalidOutput(t *testing.T) {
	const (
		invalidJSON = "model did not return valid JSON"
		wrongShape  = "model JSON does not match SummaryResult"
		valid       = `{"title":"标题","summary":"摘要","keywords":["测试"]}`
	)
	for _, tc := range []struct{ name, raw, want string }{
		{"empty text", "", invalidJSON},
		{"not JSON", "not json", invalidJSON},
		{"truncated", `{"title":"标题"`, invalidJSON},
		{"wrong type then truncated", `{"title":42,`, invalidJSON},
		{"trailing explanation", valid + " 以上是摘要", invalidJSON},
		{"multiple values", valid + valid, invalidJSON},
		{"duplicate field", `{"title":"甲","title":"乙","summary":"摘要","keywords":["测试"]}`, invalidJSON},
		{"null", "null", wrongShape},
		{"missing fields", `{"title":"只有标题"}`, wrongShape},
		{"extra field", `{"title":"标题","summary":"摘要","keywords":["测试"],"debug":true}`, wrongShape},
		{"wrong case", `{"Title":"标题","summary":"摘要","keywords":["测试"]}`, wrongShape},
		{"wrong type", `{"title":"标题","summary":"摘要","keywords":"测试"}`, wrongShape},
		{"wrong keyword type", `{"title":"标题","summary":"摘要","keywords":[42]}`, wrongShape},
		{"empty summary", `{"title":"标题","summary":"","keywords":["测试"]}`, wrongShape},
		{"empty keyword", `{"title":"标题","summary":"摘要","keywords":[""]}`, wrongShape},
		{"no keywords", `{"title":"标题","summary":"摘要","keywords":[]}`, wrongShape},
		{"too many keywords", `{"title":"标题","summary":"摘要","keywords":["1","2","3","4","5","6"]}`, wrongShape},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := ParseSummary(tc.raw)
			var problem *StructuredOutputError
			if !errors.As(err, &problem) || err.Error() != tc.want {
				t.Fatalf("got %T %v, want StructuredOutputError %q", err, err, tc.want)
			}
			if errors.Unwrap(problem) == nil {
				t.Error("missing underlying error")
			}
			if !reflect.DeepEqual(got, SummaryResult{}) {
				t.Errorf("unexpected partial result: %+v", got)
			}
		})
	}
}
