package jdanalysis

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"mrolescope/internal/aimodel"
)

const jdAnalysisModelProfileRegistryJSON = `{
  "version":"v1",
  "profiles":[{
    "id":"jd-v1","version":"v1","provider":"qwen-compatible","model":"qwen-next",
    "capabilities":{"strict_schema":true,"tool_calling":false,"streaming_text":false,"non_streaming_text":true,"usage_reporting":true},
    "limits":{"max_input_tokens":9000,"max_output_tokens":4000},
    "pricing":{"version":"2026-12","input_nano_rmb_per_token":700,"output_nano_rmb_per_token":1800}
  }],
  "bindings":{"jd-analysis":"jd-v1"}
}`

func TestResolveJDAnalysisModelProfileRequiresApprovedCapabilities(t *testing.T) {
	registry, err := aimodel.ParseRegistry(jdAnalysisModelProfileRegistryJSON)
	if err != nil {
		t.Fatal(err)
	}
	profile, err := ResolveJDAnalysisModelProfile(registry)
	if err != nil {
		t.Fatal(err)
	}
	if profile.ID != "jd-v1" || profile.Model != "qwen-next" {
		t.Fatalf("profile = %#v", profile)
	}
}

func TestResolveJDAnalysisModelProfileRejectsMissingOrIncompatibleBinding(t *testing.T) {
	for _, raw := range []string{
		`{"version":"v1","profiles":[{"id":"jd-v1","version":"v1","provider":"qwen-compatible","model":"qwen-next","capabilities":{"strict_schema":true,"tool_calling":false,"streaming_text":false,"non_streaming_text":true,"usage_reporting":true},"limits":{"max_input_tokens":9000,"max_output_tokens":4000},"pricing":{"version":"2026-12","input_nano_rmb_per_token":700,"output_nano_rmb_per_token":1800}}],"bindings":{"trend.classifier":"jd-v1"}}`,
		`{"version":"v1","profiles":[{"id":"jd-v1","version":"v1","provider":"qwen-compatible","model":"qwen-next","capabilities":{"strict_schema":true,"tool_calling":false,"streaming_text":false,"non_streaming_text":true,"usage_reporting":false},"limits":{"max_input_tokens":9000,"max_output_tokens":4000},"pricing":{"version":"2026-12","input_nano_rmb_per_token":700,"output_nano_rmb_per_token":1800}}],"bindings":{"jd-analysis":"jd-v1"}}`,
	} {
		registry, err := aimodel.ParseRegistry(raw)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := ResolveJDAnalysisModelProfile(registry); err == nil || !strings.Contains(err.Error(), "JD-analysis") {
			t.Fatalf("ResolveJDAnalysisModelProfile() error = %v", err)
		}
	}
}

func TestProfileDerivedControlledCandidateFreezesIdentityAndAccounting(t *testing.T) {
	registry, err := aimodel.ParseRegistry(jdAnalysisModelProfileRegistryJSON)
	if err != nil {
		t.Fatal(err)
	}
	profile, err := ResolveJDAnalysisModelProfile(registry)
	if err != nil {
		t.Fatal(err)
	}
	request, err := QwenRequestProfileForModelProfile("llm-mrolescope", profile)
	if err != nil {
		t.Fatal(err)
	}
	pricing, err := AITrialPricingProfileForModelProfile(profile)
	if err != nil {
		t.Fatal(err)
	}
	input := controlledAIConfigurationInputForModelProfile("technology-configuration-id", request, pricing, profile, controlledAIInputContractSHA256(), AIControlledConfigurationCreator)
	if input.Model != "qwen-next" || input.ModelProfileID != profile.ID || input.ModelProfileVersion != profile.Version || input.ModelProfileSHA256 != profile.SHA256 {
		t.Fatalf("candidate did not freeze profile identity: %#v", input)
	}
	if pricing.MaxInputTokens != profile.MaxInputTokens || pricing.MaxOutputTokens != profile.MaxOutputTokens || pricing.SHA256() != input.PricingProfileSHA256 {
		t.Fatalf("candidate did not freeze profile accounting: %#v", pricing)
	}
	if !validCandidateAIConfigurationInput(input) {
		t.Fatal("profile-derived candidate rejected")
	}
	input.ModelProfileVersion = ""
	if validCandidateAIConfigurationInput(input) {
		t.Fatal("partial profile identity accepted")
	}
}

func TestApprovedNonPlusProfileBuildsJDRequestAndIncompatibleProfileStopsBeforeSend(t *testing.T) {
	registry, err := aimodel.ParseRegistry(jdAnalysisModelProfileRegistryJSON)
	if err != nil {
		t.Fatal(err)
	}
	profile, err := ResolveJDAnalysisModelProfile(registry)
	if err != nil {
		t.Fatal(err)
	}
	requests := 0
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		requests++
		var payload struct {
			Model     string `json:"model"`
			MaxTokens int    `json:"max_tokens"`
		}
		if err := json.NewDecoder(request.Body).Decode(&payload); err != nil {
			t.Fatal(err)
		}
		if payload.Model != "qwen-next" || payload.MaxTokens != 4000 {
			t.Fatalf("profile request = %#v, want qwen-next/4000", payload)
		}
		writer.Header().Set("Content-Type", "application/json")
		_, _ = writer.Write([]byte(`{"choices":[{"finish_reason":"stop","message":{"content":"{\"response_schema_version\":\"ai-jd-result-v4\"}"}}],"usage":{"prompt_tokens":12,"completion_tokens":8,"total_tokens":20}}`))
	}))
	defer server.Close()

	requestProfile, err := QwenRequestProfileForModelProfile("llm-mrolescope", profile)
	if err != nil {
		t.Fatal(err)
	}
	client, err := newQwenClientForEndpoint("test-key", server.Client(), requestProfile, server.URL)
	if err != nil {
		t.Fatal(err)
	}
	input := syntheticSemanticModelInput(t)
	input.responseContract.responseSchemaVersion = AIResponseSchemaVersionV4
	input.systemPrompt = AISystemPromptV4()
	if _, err := client.Analyze(context.Background(), input); err != nil {
		t.Fatalf("Analyze() error = %v", err)
	}
	if requests != 1 {
		t.Fatalf("provider requests = %d, want 1", requests)
	}

	incompatible := profile
	incompatible.Capabilities.StrictSchema = false
	if _, err := NewQwenClientForModelProfile("test-key", server.Client(), "llm-mrolescope", incompatible); err == nil {
		t.Fatal("incompatible profile constructed a JD client")
	}
	if requests != 1 {
		t.Fatalf("incompatible profile reached provider: requests = %d", requests)
	}
}
