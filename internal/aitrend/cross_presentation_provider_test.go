package aitrend

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"mrolescope/internal/aimodel"
)

func TestQwenCrossPresentationUsesStrictNonStreamingRoleAndAuditsProfile(t *testing.T) {
	plan := CrossPresentationPlan{Capacity: MaxCurves, Sources: []PresentationSource{
		{ID: "direct-backend", Kind: PresentationSourceDirect, Available: 1, Required: true, Order: 0},
		{ID: "technology-ranking", Kind: PresentationSourceRanking, Available: 6, Required: true, Order: 1},
		{ID: "project-ranking", Kind: PresentationSourceRanking, Available: 6, Required: true, Order: 2},
	}}
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		var body struct {
			Model          string                  `json:"model"`
			Stream         bool                    `json:"stream"`
			Tools          []qwenTool              `json:"tools"`
			ResponseFormat qwenTrendResponseFormat `json:"response_format"`
		}
		if err := json.NewDecoder(request.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		if body.Model != "qwen-plus" || body.Stream || len(body.Tools) != 0 || body.ResponseFormat.JSONSchema == nil || !body.ResponseFormat.JSONSchema.Strict || body.ResponseFormat.JSONSchema.Name != CrossPresentationContractVersionV1 {
			t.Fatalf("presentation transport contract = %#v", body)
		}
		writeQwenResponse(writer, map[string]any{"content": `{"contract_version":"ai-trend-cross-presentation-v1","allocations":[{"source_id":"direct-backend","count":1},{"source_id":"technology-ranking","count":4},{"source_id":"project-ranking","count":3}],"rationale":"优先保留明确范围，并为两个明确分组保留代表性趋势。"}`}, 11, 7)
	}))
	defer server.Close()
	provider := testQwenIntentProvider(t, server)
	collector := &debugEventCollector{}
	decision, input, output, err := provider.DecideCrossPresentationUsage(withDebugTrace(context.Background(), collector), "后端岗位主要用了哪些技术和哪些项目", plan)
	if err != nil || input != 11 || output != 7 || len(decision.Allocations) != 3 {
		t.Fatalf("decision=%#v usage=(%d,%d) err=%v", decision, input, output, err)
	}
	if len(collector.events) != 2 {
		t.Fatalf("debug events = %#v", collector.events)
	}
	for _, event := range collector.events {
		if event.ModelProfileID != "plus-v1" || event.ModelProfileVersion != "v1" || event.ModelProfileModel != "qwen-plus" || len(event.ModelProfileSHA256) != 64 {
			t.Fatalf("presentation debug profile = %#v", event)
		}
	}
}

func TestTrendModelRegistryFailsClosedWithoutPresentationBinding(t *testing.T) {
	raw := strings.Replace(testTrendProfileRegistryJSON, `,"trend.cross-presentation":"plus-v1"`, "", 1)
	registry, err := aimodel.ParseRegistry(raw)
	if err != nil {
		t.Fatal(err)
	}
	if err := ValidateTrendModelRegistry(registry); err == nil || !strings.Contains(err.Error(), "trend.cross-presentation") {
		t.Fatalf("missing presentation binding did not fail closed: %v", err)
	}
}
