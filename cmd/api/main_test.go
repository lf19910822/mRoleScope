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
  "bindings":{"trend.classifier":"trend-v1","trend.query-route":"trend-v1","trend.cross-scope":"trend-v1","trend.cross-presentation":"trend-v1","trend.planning":"trend-v1","trend.finalization":"trend-v1","trend.draft-explanation":"trend-v1","trend.cross-insight":"trend-v1","trend.assistant-reply":"trend-v1","jd-analysis":"trend-v1"}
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

func TestNewTrendIntentProviderRejectsInvalidQueryShapeBindingsBeforeAnyRequest(t *testing.T) {
	noRequestClient := &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
		t.Fatal("provider request during startup validation")
		return nil, nil
	})}
	for name, registry := range map[string]string{
		"missing route binding": strings.Replace(apiTrendRegistryJSON, `,"trend.query-route":"trend-v1"`, "", 1),
		"missing scope binding": strings.Replace(apiTrendRegistryJSON, `,"trend.cross-scope":"trend-v1"`, "", 1),
		"route lacks strict schema": strings.Replace(
			strings.Replace(apiTrendRegistryJSON,
				`],"bindings"`,
				`,{"id":"query-shape-bad","version":"v1","provider":"qwen-compatible","model":"qwen-next-bad","capabilities":{"strict_schema":false,"tool_calling":true,"streaming_text":true,"non_streaming_text":true,"usage_reporting":true},"limits":{"max_input_tokens":10000,"max_output_tokens":5000},"pricing":{"version":"2026-12","input_nano_rmb_per_token":700,"output_nano_rmb_per_token":1800}}],"bindings"`, 1),
			`"trend.query-route":"trend-v1"`, `"trend.query-route":"query-shape-bad"`, 1),
		"scope lacks strict schema": strings.Replace(
			strings.Replace(apiTrendRegistryJSON,
				`],"bindings"`,
				`,{"id":"query-shape-bad","version":"v1","provider":"qwen-compatible","model":"qwen-next-bad","capabilities":{"strict_schema":false,"tool_calling":true,"streaming_text":true,"non_streaming_text":true,"usage_reporting":true},"limits":{"max_input_tokens":10000,"max_output_tokens":5000},"pricing":{"version":"2026-12","input_nano_rmb_per_token":700,"output_nano_rmb_per_token":1800}}],"bindings"`, 1),
			`"trend.cross-scope":"trend-v1"`, `"trend.cross-scope":"query-shape-bad"`, 1),
	} {
		t.Run(name, func(t *testing.T) {
			cfg := config.Config{
				TrendAIAPIKey:       "synthetic-key",
				TrendAIWorkspaceID:  "llm-mrolescope",
				AIModelRegistryJSON: registry,
			}
			if _, err := newTrendIntentProvider(cfg, noRequestClient); err == nil {
				t.Fatal("invalid query-shape binding was accepted")
			}
		})
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (function roundTripFunc) RoundTrip(request *http.Request) (*http.Response, error) {
	return function(request)
}
