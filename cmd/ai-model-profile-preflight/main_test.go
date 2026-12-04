package main

import (
	"strings"
	"testing"
)

const reviewedRegistry = `{
  "version":"v1",
  "profiles":[{"id":"current-v1","version":"v1","provider":"qwen-compatible","model":"qwen-plus","capabilities":{"strict_schema":true,"tool_calling":true,"streaming_text":true,"non_streaming_text":true,"usage_reporting":true},"limits":{"max_input_tokens":10000,"max_output_tokens":5000},"pricing":{"version":"2026-12","input_nano_rmb_per_token":800,"output_nano_rmb_per_token":2000}}],
  "bindings":{"trend.classifier":"current-v1","trend.query-route":"current-v1","trend.cross-scope":"current-v1","trend.cross-presentation":"current-v1","trend.planning":"current-v1","trend.finalization":"current-v1","trend.draft-explanation":"current-v1","trend.cross-insight":"current-v1","trend.assistant-reply":"current-v1","jd-analysis":"current-v1"}
}`

func TestValidateRegistryRequiresEveryRuntimeRole(t *testing.T) {
	if err := validateRegistry(reviewedRegistry); err != nil {
		t.Fatal(err)
	}
	if err := validateRegistry(strings.Replace(reviewedRegistry, `,"jd-analysis":"current-v1"`, "", 1)); err == nil {
		t.Fatal("missing JD-analysis role was accepted")
	}
	if err := validateRegistry(strings.Replace(reviewedRegistry, `"tool_calling":true`, `"tool_calling":false`, 1)); err == nil {
		t.Fatal("incompatible planning role was accepted")
	}
}
