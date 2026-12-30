package main

const SummarySchemaVersion = "summary.v1"

// SummaryRequest 是用户提交的原文。
type SummaryRequest struct {
	Text string `json:"text" binding:"min=10,max=10000"`
}

// SummaryResult 是模型需要返回的摘要内容。
type SummaryResult struct {
	Title    string   `json:"title" binding:"required"`
	Summary  string   `json:"summary" binding:"required"`
	Keywords []string `json:"keywords" binding:"min=1,max=5,dive,required"`
}

// SummaryResponse 由网关补充调用信息。用量未知时为 nil，已知为零时指向 0。
type SummaryResponse struct {
	RunID         string        `json:"run_id"`
	SchemaVersion string        `json:"schema_version"`
	Result        SummaryResult `json:"result"`
	Model         string        `json:"model"`
	PromptID      string        `json:"prompt_id"`
	PromptVersion string        `json:"prompt_version"`
	InputTokens   *int          `json:"input_tokens"`
	OutputTokens  *int          `json:"output_tokens"`
	LatencyMS     int64         `json:"latency_ms"`
}
