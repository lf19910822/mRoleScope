package aitrend

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"mrolescope/internal/aimodel"
)

const testTrendProfileRegistryJSON = `{
  "version":"v1",
  "profiles":[
    {"id":"plus-v1","version":"v1","provider":"qwen-compatible","model":"qwen-plus","capabilities":{"strict_schema":true,"tool_calling":true,"streaming_text":true,"non_streaming_text":true,"usage_reporting":true},"limits":{"max_input_tokens":10000,"max_output_tokens":5000},"pricing":{"version":"v1","input_nano_rmb_per_token":800,"output_nano_rmb_per_token":2000}},
    {"id":"flash-v1","version":"v1","provider":"qwen-compatible","model":"qwen3.7-flash","capabilities":{"strict_schema":true,"tool_calling":true,"streaming_text":true,"non_streaming_text":true,"usage_reporting":true},"limits":{"max_input_tokens":10000,"max_output_tokens":5000},"pricing":{"version":"v1","input_nano_rmb_per_token":100,"output_nano_rmb_per_token":500}}
  ],
  "bindings":{"trend.classifier":"plus-v1","trend.query-route":"plus-v1","trend.cross-scope":"plus-v1","trend.cross-presentation":"plus-v1","trend.planning":"plus-v1","trend.finalization":"plus-v1","trend.draft-explanation":"plus-v1","trend.cross-insight":"plus-v1","trend.assistant-reply":"plus-v1","jd-analysis":"plus-v1"}
}`

func testTrendProfileRegistry(t testing.TB) *aimodel.Registry {
	t.Helper()
	registry, err := aimodel.ParseRegistry(testTrendProfileRegistryJSON)
	if err != nil {
		t.Fatalf("ParseRegistry() error = %v", err)
	}
	return registry
}

func testQwenIntentProvider(t testing.TB, server *httptest.Server) *QwenIntentProvider {
	t.Helper()
	return &QwenIntentProvider{apiKey: "test-key", endpoint: server.URL, httpClient: server.Client(), models: testTrendProfileRegistry(t)}
}

func TestQwenIntentProviderResolvesEveryTrendRoleBinding(t *testing.T) {
	roles := []struct {
		role         aimodel.Role
		requirements []aimodel.Requirement
	}{
		{aimodel.RoleTrendClassifier, []aimodel.Requirement{aimodel.RequireStrictSchema, aimodel.RequireNonStreamingText}},
		{aimodel.RoleTrendQueryRoute, []aimodel.Requirement{aimodel.RequireStrictSchema, aimodel.RequireNonStreamingText}},
		{aimodel.RoleTrendCrossScope, []aimodel.Requirement{aimodel.RequireStrictSchema, aimodel.RequireNonStreamingText}},
		{aimodel.RoleTrendCrossPresentation, []aimodel.Requirement{aimodel.RequireStrictSchema, aimodel.RequireNonStreamingText}},
		{aimodel.RoleTrendPlanning, []aimodel.Requirement{aimodel.RequireToolCalling, aimodel.RequireNonStreamingText}},
		{aimodel.RoleTrendFinalization, []aimodel.Requirement{aimodel.RequireStrictSchema, aimodel.RequireNonStreamingText}},
		{aimodel.RoleTrendDraftExplanation, []aimodel.Requirement{aimodel.RequireStrictSchema, aimodel.RequireNonStreamingText}},
		{aimodel.RoleTrendCrossInsight, []aimodel.Requirement{aimodel.RequireStrictSchema, aimodel.RequireNonStreamingText}},
		{aimodel.RoleTrendAssistantReply, []aimodel.Requirement{aimodel.RequireStreamingText}},
	}
	profiles := make([]string, 0, len(roles))
	bindings := make([]string, 0, len(roles)+1)
	wantModels := make(map[aimodel.Role]string, len(roles))
	for index, role := range roles {
		profileID := fmt.Sprintf("profile-%d", index+1)
		modelID := fmt.Sprintf("tested-model-%d", index+1)
		profiles = append(profiles, fmt.Sprintf(`{"id":%q,"version":"v1","provider":"qwen-compatible","model":%q,"capabilities":{"strict_schema":true,"tool_calling":true,"streaming_text":true,"non_streaming_text":true,"usage_reporting":true},"limits":{"max_input_tokens":1000,"max_output_tokens":%d},"pricing":{"version":"v1","input_nano_rmb_per_token":1,"output_nano_rmb_per_token":1}}`, profileID, modelID, 100+index))
		bindings = append(bindings, fmt.Sprintf("%q:%q", role.role, profileID))
		wantModels[role.role] = modelID
	}
	bindings = append(bindings, `"jd-analysis":"profile-1"`)
	registry, err := aimodel.ParseRegistry(`{"version":"v1","profiles":[` + strings.Join(profiles, ",") + `],"bindings":{` + strings.Join(bindings, ",") + `}}`)
	if err != nil {
		t.Fatalf("ParseRegistry() error = %v", err)
	}
	provider := &QwenIntentProvider{models: registry}
	for index, testCase := range roles {
		t.Run(string(testCase.role), func(t *testing.T) {
			profile, maxTokens, err := provider.profileFor(context.Background(), testCase.role, 5000, testCase.requirements...)
			if err != nil {
				t.Fatalf("profileFor() error = %v", err)
			}
			if profile.Model != wantModels[testCase.role] || maxTokens != 100+index {
				t.Fatalf("profileFor() = (%q, %d), want (%q, %d)", profile.Model, maxTokens, wantModels[testCase.role], 100+index)
			}
		})
	}
}

func TestQwenIntentProviderSendsEachTrendTurnToItsRoleProfile(t *testing.T) {
	roles := []aimodel.Role{
		aimodel.RoleTrendClassifier,
		aimodel.RoleTrendQueryRoute,
		aimodel.RoleTrendCrossScope,
		aimodel.RoleTrendCrossPresentation,
		aimodel.RoleTrendPlanning,
		aimodel.RoleTrendFinalization,
		aimodel.RoleTrendDraftExplanation,
		aimodel.RoleTrendCrossInsight,
		aimodel.RoleTrendAssistantReply,
	}
	profiles := make([]string, 0, len(roles))
	bindings := make([]string, 0, len(roles)+1)
	wantModels := make([]string, 0, len(roles))
	for index, role := range roles {
		profileID := fmt.Sprintf("role-profile-%d", index+1)
		modelID := fmt.Sprintf("role-model-%d", index+1)
		profiles = append(profiles, fmt.Sprintf(`{"id":%q,"version":"v1","provider":"qwen-compatible","model":%q,"capabilities":{"strict_schema":true,"tool_calling":true,"streaming_text":true,"non_streaming_text":true,"usage_reporting":true},"limits":{"max_input_tokens":1000,"max_output_tokens":%d},"pricing":{"version":"v1","input_nano_rmb_per_token":1,"output_nano_rmb_per_token":1}}`, profileID, modelID, 100+index))
		bindings = append(bindings, fmt.Sprintf("%q:%q", role, profileID))
		wantModels = append(wantModels, modelID)
	}
	bindings = append(bindings, `"jd-analysis":"role-profile-1"`)
	registry, err := aimodel.ParseRegistry(`{"version":"v1","profiles":[` + strings.Join(profiles, ",") + `],"bindings":{` + strings.Join(bindings, ",") + `}}`)
	if err != nil {
		t.Fatalf("ParseRegistry() error = %v", err)
	}
	var gotModels []string
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		var body struct {
			Model          string                  `json:"model"`
			MaxTokens      int                     `json:"max_tokens"`
			Stream         bool                    `json:"stream"`
			Tools          []qwenTool              `json:"tools"`
			ResponseFormat qwenTrendResponseFormat `json:"response_format"`
		}
		if err := json.NewDecoder(request.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		gotModels = append(gotModels, body.Model)
		if body.MaxTokens < 1 || body.MaxTokens > 108 {
			t.Fatalf("request max_tokens=%d is outside resolved profile limits", body.MaxTokens)
		}
		if body.Stream {
			writer.Header().Set("Content-Type", "text/event-stream")
			_, _ = writer.Write([]byte("data: {\"choices\":[{\"delta\":{\"content\":\"你好\"}}]}\n\ndata: [DONE]\n\n"))
			return
		}
		switch {
		case len(body.Tools) > 0:
			writeQwenResponse(writer, map[string]any{"tool_calls": []any{map[string]any{"id": "call", "type": "function", "function": map[string]string{"name": string(ToolListAvailableValues), "arguments": `{"dimension":"technology"}`}}}}, 1, 1)
		case body.ResponseFormat.JSONSchema == nil:
			t.Fatal("non-streaming request omitted its established structured or tool contract")
		case body.ResponseFormat.JSONSchema.Name == ServiceModeContractVersionV1:
			writeQwenResponse(writer, map[string]any{"content": `{"contract_version":"ai-trend-service-mode-v1","service_tags":["trend"]}`}, 1, 1)
		case body.ResponseFormat.JSONSchema.Name == QueryRouteContractVersionV1:
			writeQwenResponse(writer, map[string]any{"content": `{"contract_version":"ai-trend-query-route-v1","route":"ordinary"}`}, 1, 1)
		case body.ResponseFormat.JSONSchema.Name == CrossScopeContractVersionV1:
			writeQwenResponse(writer, map[string]any{"content": `{"contract_version":"ai-trend-cross-scope-v1","sub_queries":[{"filters":[{"dimension":"job_family","user_term":"后台","role":"include"}],"group_by":{"dimension":"technology","user_term":"技术"}}]}`}, 1, 1)
		case body.ResponseFormat.JSONSchema.Name == CrossPresentationContractVersionV1:
			writeQwenResponse(writer, map[string]any{"content": `{"contract_version":"ai-trend-cross-presentation-v1","allocations":[{"source_id":"source","count":1}],"rationale":"保留已确认趋势。"}`}, 1, 1)
		case body.ResponseFormat.JSONSchema.Name == "ai-trend-explanation-v1":
			writeQwenResponse(writer, map[string]any{"content": `{"explanation":"已按趋势选择。"}`}, 1, 1)
		case body.ResponseFormat.JSONSchema.Name == "ai-current-cross-insights-v1":
			writeQwenResponse(writer, map[string]any{"content": `{"insights":[]}`}, 1, 1)
		case body.ResponseFormat.JSONSchema.Name == AgentContractVersionV1:
			writeQwenResponse(writer, map[string]any{"content": `{"contract_version":"ai-trend-agent-v1","response_modes":["guidance"]}`}, 1, 1)
		default:
			t.Fatalf("unexpected structured schema %q", body.ResponseFormat.JSONSchema.Name)
		}
	}))
	defer server.Close()
	provider := &QwenIntentProvider{apiKey: "test-key", endpoint: server.URL, httpClient: server.Client(), models: registry}
	query := "后台岗位主要用了哪些技术？"
	if _, _, _, err := provider.ClassifyServiceModes(context.Background(), query); err != nil {
		t.Fatal(err)
	}
	if _, err := provider.DecideQueryRoute(context.Background(), query, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := provider.DecideCrossScope(context.Background(), query); err != nil {
		t.Fatal(err)
	}
	if _, err := provider.DecideCrossPresentation(context.Background(), query, CrossPresentationPlan{Sources: []PresentationSource{{ID: "source", Kind: PresentationSourceDirect, Available: 1, Required: true}}}); err != nil {
		t.Fatal(err)
	}
	if _, err := provider.PlanTrendTools(context.Background(), query, nil, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := provider.FinalizeAgent(context.Background(), query, nil, nil); err != nil {
		t.Fatal(err)
	}
	if _, _, _, err := provider.ExplainDraftUsage(context.Background(), query, DraftExplanationContext{}); err != nil {
		t.Fatal(err)
	}
	if _, _, _, err := provider.SelectCrossInsights(context.Background(), json.RawMessage(`{"facts":[]}`)); err != nil {
		t.Fatal(err)
	}
	if _, _, err := provider.StreamAssistantMessage(context.Background(), AssistantReplyContext{Query: query, ResponseModes: []ResponseMode{ResponseModeGuidance}}, func(string) error { return nil }); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(gotModels, wantModels) {
		t.Fatalf("models=%#v want=%#v", gotModels, wantModels)
	}
}

func TestQwenQueryShapeTurnsKeepStrictSchemasAndNoTools(t *testing.T) {
	want := []struct {
		schema string
		prompt string
		body   string
	}{
		{QueryRouteContractVersionV1, queryRoutePromptV1, `{"contract_version":"ai-trend-query-route-v1","route":"ordinary"}`},
		{CrossScopeContractVersionV1, crossScopePromptV1, `{"contract_version":"ai-trend-cross-scope-v1","sub_queries":[{"filters":[{"dimension":"job_family","user_term":"后台","role":"include"}],"group_by":{"dimension":"technology","user_term":"技术"}}]}`},
	}
	requests := 0
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if requests >= len(want) {
			t.Fatal("unexpected query-shape request")
		}
		var body struct {
			Messages       []qwenTrendMessage      `json:"messages"`
			Tools          []qwenTool              `json:"tools"`
			ResponseFormat qwenTrendResponseFormat `json:"response_format"`
		}
		if err := json.NewDecoder(request.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		current := want[requests]
		requests++
		if len(body.Tools) != 0 || body.ResponseFormat.JSONSchema == nil || !body.ResponseFormat.JSONSchema.Strict || body.ResponseFormat.JSONSchema.Name != current.schema {
			t.Fatalf("query-shape transport contract = %#v", body)
		}
		if len(body.Messages) != 2 || body.Messages[0].Role != "system" || body.Messages[0].Content != current.prompt || strings.Count(body.Messages[0].Content, DimensionSemanticsV1()) != 1 {
			t.Fatalf("query-shape system message = %#v", body.Messages)
		}
		writeQwenResponse(writer, map[string]any{"content": current.body}, 1, 1)
	}))
	defer server.Close()
	provider := testQwenIntentProvider(t, server)
	if _, err := provider.DecideQueryRoute(context.Background(), "后台岗位主要用了哪些技术？", nil); err != nil {
		t.Fatal(err)
	}
	if _, err := provider.DecideCrossScope(context.Background(), "后台岗位主要用了哪些技术？"); err != nil {
		t.Fatal(err)
	}
	if requests != len(want) {
		t.Fatalf("requests = %d, want %d", requests, len(want))
	}
}
