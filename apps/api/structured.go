package main

import (
	"encoding/json/jsontext"
	"encoding/json/v2"

	"github.com/gin-gonic/gin/binding"
)

// StructuredOutputError 对外只返回固定说明，保留原始错误供排查。
type StructuredOutputError struct {
	Message string
	cause   error
}

func (e *StructuredOutputError) Error() string { return e.Message }
func (e *StructuredOutputError) Unwrap() error { return e.cause }

// ParseSummary 只接受一份符合 SummaryResult 约束的 JSON，失败时不返回部分结果。
func ParseSummary(rawText string) (SummaryResult, error) {
	raw := jsontext.Value(rawText)
	var result SummaryResult
	err := json.Unmarshal(raw, &result, json.RejectUnknownMembers(true))
	if err == nil {
		err = binding.Validator.ValidateStruct(result)
	}
	if err != nil {
		// 解码可能因字段类型提前失败，出错时再检查整段文本的语法。
		message := "model JSON does not match SummaryResult"
		if !raw.IsValid() {
			message = "model did not return valid JSON"
		}
		return SummaryResult{}, &StructuredOutputError{Message: message, cause: err}
	}
	return result, nil
}
