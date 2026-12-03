package main

import (
	"net/http"
	"strings"
	"testing"

	"mrolescope/internal/aitrend"
	"mrolescope/internal/config"
)

const apiTrendRegistryJSON = `{
  "version":"v1",
  "profiles":[{"id":"trend-v1","version":"v1","provider":"qwen-compatible","model":"qwen-next","capabilities":{"strict_schema":true,"tool_calling":true,"streaming_text":true,"non_streaming_text":true,"usage_reporting":true},"limits":{"max_input_tokens":10000,"max_output_tokens":5000},"pricing":{"version":"2026-12","input_nano_rmb_per_token":700,"output_nano_rmb_per_token":1800}}],
  "bindings":{"trend.classifier":"trend-v1","trend.query-route":"trend-v1","trend.cross-scope":"trend-v1","trend.planning":"trend-v1","trend.finalization":"trend-v1","trend.draft-explanation":"trend-v1","trend.cross-insight":"trend-v1","trend.assistant-reply":"trend-v1","jd-analysis":"trend-v1"}
}`

func TestNewTrendIntentProviderValidatesRegistryBeforeAnyRequest(t *testing.T) {
	cfg := config.Config{
		TrendAIAPIKey:       "synthetic-key",
		TrendAIWorkspaceID:  "llm-mrolescope",
		AIModelRegistryJSON: apiTrendRegistryJSON,
	}
	provider, err := newTrendIntentProvider(cfg, &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
		t.Fatal("provider request during startup validation")
		return nil, nil
	})})
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := any(provider).(*aitrend.QwenIntentProvider); !ok {
		t.Fatalf("provider = %T", provider)
	}

	cfg.AIModelRegistryJSON = strings.Replace(cfg.AIModelRegistryJSON, `,"trend.planning":"trend-v1"`, "", 1)
	if _, err := newTrendIntentProvider(cfg, http.DefaultClient); err == nil {
		t.Fatal("missing planning binding was accepted")
	}
	cfg.AIModelRegistryJSON = strings.Replace(apiTrendRegistryJSON, `"tool_calling":true`, `"tool_calling":false`, 1)
	if _, err := newTrendIntentProvider(cfg, &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
		t.Fatal("incompatible role binding made a provider request")
		return nil, nil
	})}); err == nil {
		t.Fatal("tool-incompatible planning binding was accepted")
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (function roundTripFunc) RoundTrip(request *http.Request) (*http.Response, error) {
	return function(request)
}
