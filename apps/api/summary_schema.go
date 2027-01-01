package main

// SummaryResultJSONSchema 描述模型应返回的三个字段，收到答复后仍由 ParseSummary 校验。
func SummaryResultJSONSchema() []byte {
	return []byte(`{
  "type": "object",
  "required": ["title", "summary", "keywords"],
  "additionalProperties": false,
  "properties": {
    "title": {"type": "string", "minLength": 1},
    "summary": {"type": "string", "minLength": 1},
    "keywords": {
      "type": "array", "minItems": 1, "maxItems": 5,
      "items": {"type": "string", "minLength": 1}
    }
  }
}`)
}
