package evaluation

import (
	"testing"

	"mrolescope/internal/aimodel"
)

func testEvaluationModelRegistry(t testing.TB) *aimodel.Registry {
	t.Helper()
	registry, err := aimodel.ParseRegistry(`{
  "version":"v1",
  "profiles":[{"id":"plus-v1","version":"v1","provider":"qwen-compatible","model":"qwen-plus","capabilities":{"strict_schema":true,"tool_calling":true,"streaming_text":true,"non_streaming_text":true,"usage_reporting":true},"limits":{"max_input_tokens":10000,"max_output_tokens":5000},"pricing":{"version":"v1","input_nano_rmb_per_token":800,"output_nano_rmb_per_token":2000}}],
  "bindings":{"trend.classifier":"plus-v1","trend.query-route":"plus-v1","trend.cross-scope":"plus-v1","trend.cross-presentation":"plus-v1","trend.planning":"plus-v1","trend.finalization":"plus-v1","trend.draft-explanation":"plus-v1","trend.cross-insight":"plus-v1","trend.assistant-reply":"plus-v1","jd-analysis":"plus-v1"}
}`)
	if err != nil {
		t.Fatalf("ParseRegistry() error = %v", err)
	}
	return registry
}
