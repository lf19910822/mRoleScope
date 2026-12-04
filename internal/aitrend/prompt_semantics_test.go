package aitrend

import (
	"encoding/json"
	"os"
	"slices"
	"strings"
	"testing"

	"mrolescope/internal/aitrend/promptsource"
)

func TestEmbeddedDimensionSemanticsMatchesDocumentSource(t *testing.T) {
	document, err := os.ReadFile("../../Docs/开发指导/AI评测/提示词库/AI趋势智能体提示词-v2.md")
	if err != nil {
		t.Fatalf("read prompt document: %v", err)
	}
	fragment, err := promptsource.ExtractDimensionSemanticsV1(string(document))
	if err != nil {
		t.Fatalf("extract dimension semantics: %v", err)
	}
	if count := strings.Count(string(document), fragment.Text); count != 1 {
		t.Fatalf("dimension source text occurs %d times in v2 document, want 1", count)
	}
	if got := DimensionSemanticsV1(); got != fragment.Text {
		t.Fatalf("embedded dimension semantics is stale or differs from v2 source\nembedded: %q\nsource: %q", got, fragment.Text)
	}
}

func TestDimensionSemanticsIsComposedOnlyForDimensionDecisionRoles(t *testing.T) {
	fragment := DimensionSemanticsV1()
	for name, prompt := range map[string]string{
		"query route":       queryRoutePromptV1,
		"cross scope":       crossScopePromptV1,
		"planning/finalize": IntentPromptV1(),
	} {
		t.Run(name, func(t *testing.T) {
			if count := strings.Count(prompt, fragment); count != 1 {
				t.Fatalf("shared fragment count = %d, want 1", count)
			}
			if strings.Contains(prompt, dimensionSemanticsInclude) {
				t.Fatalf("unresolved include marker in prompt: %s", prompt)
			}
		})
	}
	if !strings.Contains(queryRoutePromptV1, "route 只能是 ordinary 或 cross") || !strings.Contains(queryRoutePromptV1, "不要调用工具") || strings.Contains(queryRoutePromptV1, "query_current_job_statistics") {
		t.Fatalf("query route role rules changed: %s", queryRoutePromptV1)
	}
	if !strings.Contains(crossScopePromptV1, "filters 是 1 至 4 个筛选角色") || !strings.Contains(IntentPromptV1(), "list_available_categories") {
		t.Fatal("scope or planning role rules were lost")
	}
	for name, prompt := range map[string]string{
		"service classifier": serviceModePromptV1,
		"draft explanation":  intentExplanationPrompt,
		"cross insight":      crossInsightPromptV1,
		"assistant reply":    assistantReplyPrompt,
		"base context":       AgentContextV1(),
	} {
		t.Run(name, func(t *testing.T) {
			if strings.Contains(prompt, fragment) {
				t.Fatalf("non-dimension role received shared fragment: %s", prompt)
			}
		})
	}
}

func TestDimensionSemanticsMatchesStrictSchemaAndTrendDraftContract(t *testing.T) {
	document, err := os.ReadFile("../../Docs/开发指导/AI评测/提示词库/AI趋势智能体提示词-v2.md")
	if err != nil {
		t.Fatalf("read prompt document: %v", err)
	}
	fragment, err := promptsource.ExtractDimensionSemanticsV1(string(document))
	if err != nil {
		t.Fatalf("extract dimension semantics: %v", err)
	}
	want := fragment.Dimensions
	if got := stringDimensions(SupportedTrendDimensionsV1()); !slices.Equal(got, want) {
		t.Fatalf("trend-Draft dimensions = %v, want source dimensions %v", got, want)
	}
	for _, definition := range []string{"filter", "grouping"} {
		if got := dimensionEnumFromSchema(t, qwenCrossScopeSchemaV1, definition); !slices.Equal(got, want) {
			t.Fatalf("cross-scope %s dimensions = %v, want source dimensions %v", definition, got, want)
		}
	}
}

func TestCrossPresentationPromptMatchesReviewedLibraryAndStrictSchema(t *testing.T) {
	document, err := os.ReadFile("../../Docs/开发指导/AI评测/提示词库/AI趋势智能体提示词-v2.md")
	if err != nil {
		t.Fatalf("read prompt document: %v", err)
	}
	for _, text := range []string{
		"`trend.cross-presentation`",
		"`ai-trend-cross-presentation-v1`",
		"不能选择具体值或改变统计事实",
		"不得输出任何具体值、标签、排名位置、统计数字",
	} {
		if !strings.Contains(string(document), text) {
			t.Fatalf("reviewed prompt library is missing %q", text)
		}
	}
	for _, text := range []string{
		"只能在这些 source_id 上分配 count",
		"不得输出任何具体值、标签、排名位置、统计数字",
		"所有 required 来源",
	} {
		if !strings.Contains(crossPresentationPromptV1, text) {
			t.Fatalf("runtime cross-presentation prompt is missing %q", text)
		}
	}
	var schema struct {
		Properties map[string]json.RawMessage `json:"properties"`
		Required   []string                   `json:"required"`
	}
	if err := json.Unmarshal(qwenCrossPresentationSchemaV1, &schema); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(schema.Required, []string{"contract_version", "allocations", "rationale"}) || schema.Properties["contract_version"] == nil || schema.Properties["allocations"] == nil || schema.Properties["rationale"] == nil {
		t.Fatalf("cross presentation strict schema = %#v", schema)
	}
}

func stringDimensions(dimensions []Dimension) []string {
	values := make([]string, len(dimensions))
	for index, dimension := range dimensions {
		values[index] = string(dimension)
	}
	return values
}

func dimensionEnumFromSchema(t *testing.T, schema []byte, definition string) []string {
	t.Helper()
	var decoded struct {
		Definitions map[string]struct {
			Properties map[string]struct {
				Enum []string `json:"enum"`
			} `json:"properties"`
		} `json:"$defs"`
	}
	if err := json.Unmarshal(schema, &decoded); err != nil {
		t.Fatal(err)
	}
	values := decoded.Definitions[definition].Properties["dimension"].Enum
	if len(values) == 0 {
		t.Fatalf("schema definition %q has no dimension enum", definition)
	}
	return values
}
