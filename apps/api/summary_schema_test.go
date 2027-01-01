package main

import (
	"encoding/json/v2"
	"reflect"
	"slices"
	"testing"
)

func TestSummaryResultJSONSchema(t *testing.T) {
	data := SummaryResultJSONSchema()
	var schema struct {
		Type                 string         `json:"type"`
		Required             []string       `json:"required"`
		AdditionalProperties *bool          `json:"additionalProperties"`
		Properties           map[string]any `json:"properties"`
	}
	if err := json.Unmarshal(data, &schema, json.RejectUnknownMembers(true)); err != nil {
		t.Fatal(err)
	}
	t.Logf("SummaryResult JSON Schema:\n%s", data)

	slices.Sort(schema.Required)
	if schema.Type != "object" || schema.AdditionalProperties == nil || *schema.AdditionalProperties ||
		!slices.Equal(schema.Required, []string{"keywords", "summary", "title"}) {
		t.Fatal("expected a closed object requiring title, summary and keywords")
	}

	nonEmptyString := map[string]any{"type": "string", "minLength": 1.0}
	want := map[string]any{
		"title":   nonEmptyString,
		"summary": nonEmptyString,
		"keywords": map[string]any{
			"type": "array", "minItems": 1.0, "maxItems": 5.0, "items": nonEmptyString,
		},
	}
	if !reflect.DeepEqual(schema.Properties, want) {
		t.Errorf("properties = %v, want %v", schema.Properties, want)
	}
}
