package main

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"

	"mrolescope/internal/aitrend"
	"mrolescope/internal/aitrend/evaluation"
)

const evaluationRegistryJSON = `{"version":"v1","profiles":[{"id":"plus-v1","version":"v1","provider":"qwen-compatible","model":"qwen-plus","capabilities":{"strict_schema":true,"tool_calling":true,"streaming_text":true,"non_streaming_text":true,"usage_reporting":true},"limits":{"max_input_tokens":10000,"max_output_tokens":5000},"pricing":{"version":"v1","input_nano_rmb_per_token":800,"output_nano_rmb_per_token":2000}}],"bindings":{"trend.classifier":"plus-v1","trend.query-route":"plus-v1","trend.cross-scope":"plus-v1","trend.cross-presentation":"plus-v1","trend.planning":"plus-v1","trend.finalization":"plus-v1","trend.draft-explanation":"plus-v1","trend.cross-insight":"plus-v1","trend.assistant-reply":"plus-v1","jd-analysis":"plus-v1"}}`

const evaluationAlternativeRegistryJSON = `{"version":"v1","profiles":[{"id":"next-v1","version":"v2","provider":"qwen-compatible","model":"qwen-next","capabilities":{"strict_schema":true,"tool_calling":true,"streaming_text":true,"non_streaming_text":true,"usage_reporting":true},"limits":{"max_input_tokens":9000,"max_output_tokens":4000},"pricing":{"version":"v2","input_nano_rmb_per_token":700,"output_nano_rmb_per_token":1800}}],"bindings":{"trend.classifier":"next-v1","trend.query-route":"next-v1","trend.cross-scope":"next-v1","trend.cross-presentation":"next-v1","trend.planning":"next-v1","trend.finalization":"next-v1","trend.draft-explanation":"next-v1","trend.cross-insight":"next-v1","trend.assistant-reply":"next-v1","jd-analysis":"next-v1"}}`

func TestNewEvaluationProviderDefaultsToFixture(t *testing.T) {
	provider, err := newEvaluationProvider("", "", evaluation.Case{ID: "G01"}, http.DefaultClient, func(string) (string, bool) {
		t.Fatal("fixture mode read credentials")
		return "", false
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := provider.(*fixtureProvider); !ok {
		t.Fatalf("provider = %T, want fixtureProvider", provider)
	}
}

func TestNewEvaluationProviderRejectsUnknownMode(t *testing.T) {
	_, err := newEvaluationProvider("unknown", "", evaluation.Case{}, http.DefaultClient, func(string) (string, bool) { return "", false })
	if err == nil || !strings.Contains(err.Error(), "unknown evaluation provider") {
		t.Fatalf("unknown provider error = %v", err)
	}
}

func TestNewEvaluationProviderQwenRequiresCredentialsBeforeNetwork(t *testing.T) {
	requests := 0
	client := &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
		requests++
		return nil, nil
	})}
	secret := "must-not-leak"
	_, err := newEvaluationProvider("qwen", "plus-v1", evaluation.Case{}, client, func(name string) (string, bool) {
		if name == "MROLESCOPE_QWEN_API_KEY" {
			return secret, true
		}
		if name == "MROLESCOPE_AI_MODEL_REGISTRY_JSON" {
			return evaluationRegistryJSON, true
		}
		return "", false
	})
	if err == nil {
		t.Fatal("missing workspace was accepted")
	}
	if requests != 0 {
		t.Fatalf("requests = %d, want 0", requests)
	}
	if strings.Contains(err.Error(), secret) {
		t.Fatalf("credential leaked in error: %v", err)
	}
	contractErr, ok := err.(*aitrend.ContractError)
	if !ok || contractErr.Code != aitrend.ErrorConfigurationFailure {
		t.Fatalf("error = %#v, want configuration failure", err)
	}
}

func TestNewEvaluationProviderQwenBuildsProductionProvider(t *testing.T) {
	provider, err := newEvaluationProvider("qwen", "plus-v1", evaluation.Case{}, http.DefaultClient, func(name string) (string, bool) {
		switch name {
		case "MROLESCOPE_QWEN_API_KEY":
			return "synthetic-key", true
		case "MROLESCOPE_QWEN_WORKSPACE_ID":
			return "llm-mrolescope", true
		case "MROLESCOPE_AI_MODEL_REGISTRY_JSON":
			return evaluationRegistryJSON, true
		default:
			return "", false
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := provider.(*aitrend.QwenIntentProvider); !ok {
		t.Fatalf("provider = %T, want QwenIntentProvider", provider)
	}
}

func TestEvaluationVersionMetadataDistinguishesProviders(t *testing.T) {
	if got := evaluationModelName("fixture"); got != "fixture-provider" {
		t.Fatalf("fixture model = %q", got)
	}
	if got := evaluationProviderName("fixture"); got != "offline-fixture" {
		t.Fatalf("fixture provider = %q", got)
	}
	if got := evaluationModelName("qwen"); got != "" {
		t.Fatalf("qwen model default = %q", got)
	}
	if got := evaluationProviderName("qwen"); got != "qwen" {
		t.Fatalf("qwen provider = %q", got)
	}
}

func TestValidateEvaluationProviderConfigurationFailsBeforeRun(t *testing.T) {
	err := validateEvaluationProviderConfiguration("qwen", "", http.DefaultClient, func(string) (string, bool) { return "", false })
	if err == nil {
		t.Fatal("missing qwen configuration was accepted")
	}
	if contractErr, ok := err.(*aitrend.ContractError); !ok || contractErr.Code != aitrend.ErrorConfigurationFailure {
		t.Fatalf("configuration error = %#v", err)
	}
}

func TestNewEvaluationProviderRejectsRawOrIncompatibleProfileBeforeNetwork(t *testing.T) {
	requests := 0
	client := &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
		requests++
		return nil, nil
	})}
	lookup := func(name string) (string, bool) {
		switch name {
		case "MROLESCOPE_QWEN_API_KEY":
			return "synthetic-key", true
		case "MROLESCOPE_QWEN_WORKSPACE_ID":
			return "llm-mrolescope", true
		case "MROLESCOPE_AI_MODEL_REGISTRY_JSON":
			return evaluationRegistryJSON, true
		default:
			return "", false
		}
	}
	for _, profileID := range []string{"qwen-plus", "https://untrusted.example"} {
		if _, err := newEvaluationProvider("qwen", profileID, evaluation.Case{}, client, lookup); err == nil {
			t.Fatalf("raw profile selector %q was accepted", profileID)
		}
	}
	incompatible := strings.Replace(evaluationRegistryJSON, `"tool_calling":true`, `"tool_calling":false`, 1)
	if _, err := newEvaluationProvider("qwen", "plus-v1", evaluation.Case{}, client, func(name string) (string, bool) {
		if name == "MROLESCOPE_AI_MODEL_REGISTRY_JSON" {
			return incompatible, true
		}
		return lookup(name)
	}); err == nil {
		t.Fatal("incompatible evaluation profile was accepted")
	}
	if requests != 0 {
		t.Fatalf("invalid profiles sent %d provider requests", requests)
	}
}

func TestEvaluationProviderUsesSelectedProfileAndDoesNotFallbackAfterContractFailure(t *testing.T) {
	requests := 0
	models := make([]string, 0, 1)
	client := &http.Client{Transport: roundTripFunc(func(request *http.Request) (*http.Response, error) {
		requests++
		var payload struct {
			Model string `json:"model"`
		}
		if err := json.NewDecoder(request.Body).Decode(&payload); err != nil {
			return nil, err
		}
		models = append(models, payload.Model)
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     http.Header{"Content-Type": []string{"application/json"}},
			Body:       io.NopCloser(strings.NewReader(`{"choices":[{"message":{"content":"not-a-contract"}}],"usage":{"prompt_tokens":1,"completion_tokens":1,"total_tokens":2}}`)),
		}, nil
	})}
	provider, err := newEvaluationProvider("qwen", "next-v1", evaluation.Case{}, client, func(name string) (string, bool) {
		switch name {
		case "MROLESCOPE_QWEN_API_KEY":
			return "synthetic-key", true
		case "MROLESCOPE_QWEN_WORKSPACE_ID":
			return "llm-mrolescope", true
		case "MROLESCOPE_AI_MODEL_REGISTRY_JSON":
			return evaluationAlternativeRegistryJSON, true
		default:
			return "", false
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	classifier, ok := provider.(interface {
		ClassifyServiceModes(context.Context, string) (aitrend.ServiceModeClassification, int, int, error)
	})
	if !ok {
		t.Fatalf("provider %T has no classifier", provider)
	}
	if _, _, _, err := classifier.ClassifyServiceModes(context.Background(), "测试问题"); err == nil {
		t.Fatal("invalid selected-profile contract was accepted")
	}
	if requests != 1 || len(models) != 1 || models[0] != "qwen-next" {
		t.Fatalf("profile calls = requests:%d models:%#v, want one qwen-next call", requests, models)
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (function roundTripFunc) RoundTrip(request *http.Request) (*http.Response, error) {
	return function(request)
}
