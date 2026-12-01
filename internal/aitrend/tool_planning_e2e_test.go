package aitrend

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"mrolescope/internal/jdserving"
)

func toolIntentJSON(id string, dimension Dimension, expressions []string, limit int) []byte {
	data, _ := json.Marshal(Intent{
		ContractVersion: ContractVersionV1,
		SubQueries: []SubQuery{{
			ID: id, Dimension: dimension, Expressions: expressions,
			Ranking: RankingIntent{Metric: MetricAverageDailyActiveJobs, Order: OrderDescending, Limit: limit},
		}},
		TimeRange: TimeRange{Kind: RangeMonth},
		Output:    OutputIntent{SeriesMetric: SeriesMetricDailyActiveJobs, ChartType: ChartTypeLine},
	})
	return data
}

func runToolScenario(t *testing.T, provider *scriptedToolProvider, options jdserving.FilterOptionsResponse, summary jdserving.TrendSummaryReader, query string) (*Draft, []string) {
	t.Helper()
	runner, err := NewTrendRunner(provider, runnerOptionsReader{options: options}, summary, nil)
	if err != nil {
		t.Fatal(err)
	}
	var draft *Draft
	tools := make([]string, 0)
	if err := runner.Run(context.Background(), query, func(event StreamEvent) error {
		if event.Type == StreamEventDraft {
			draft = event.Draft
		}
		if event.Type == StreamEventOperation && event.Status == StreamRunning && event.Tool != string(ToolAnalyzeIntent) {
			tools = append(tools, event.Tool)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	return draft, tools
}

func languageOptions() jdserving.FilterOptionsResponse {
	return jdserving.FilterOptionsResponse{TechnologyKeywords: []jdserving.TechnologyKeywordFilterOption{
		{Category: jdserving.FilterOption{Value: "programming-languages", Label: "编程语言"}, Value: "cpp", Label: "C++"},
		{Category: jdserving.FilterOption{Value: "programming-languages", Label: "编程语言"}, Value: "python", Label: "Python"},
		{Category: jdserving.FilterOption{Value: "programming-languages", Label: "编程语言"}, Value: "go", Label: "Go"},
		{Category: jdserving.FilterOption{Value: "game-engines", Label: "游戏引擎"}, Value: "unreal-engine", Label: "Unreal Engine"},
	}}
}

func TestTrendToolPlanningScopeScenarios(t *testing.T) {
	t.Run("explicit values skip category discovery", func(t *testing.T) {
		provider := &scriptedToolProvider{turns: []scriptedToolTurn{
			{ToolCalls: []ToolCall{
				{ID: "summary", Name: ToolBatchTrendSummary, Params: []byte(`[{"dimension":"technology","value":"go","range":"month"},{"dimension":"technology","value":"python","range":"month"}]`)},
			}},
			{Intent: toolIntentJSON("explicit", DimensionTechnology, []string{"go", "python"}, 2)},
		}}
		draft, tools := runToolScenario(t, provider, languageOptions(), languageSummaryReader{}, "比较 Go 和 Python")
		if draft == nil || len(draft.Curves) != 2 || containsTool(tools, string(ToolListTechnologyCategories)) {
			t.Fatalf("draft=%#v tools=%v", draft, tools)
		}
	})

	t.Run("unrestricted technology uses whole dimension", func(t *testing.T) {
		provider := &scriptedToolProvider{turns: []scriptedToolTurn{
			{ToolCalls: []ToolCall{
				{ID: "values", Name: ToolListAvailableValues, Params: []byte(`{"dimension":"technology"}`)},
			}},
			{ToolCalls: []ToolCall{
				{ID: "summary", Name: ToolBatchTrendSummary, Params: []byte(`[{"dimension":"technology","value":"cpp","range":"month"},{"dimension":"technology","value":"python","range":"month"},{"dimension":"technology","value":"go","range":"month"},{"dimension":"technology","value":"unreal-engine","range":"month"}]`)},
			}},
			{Intent: toolIntentJSON("all-tech", DimensionTechnology, []string{"*"}, 8)},
		}}
		draft, tools := runToolScenario(t, provider, languageOptions(), languageSummaryReader{}, "哪些技术关键词？")
		if draft == nil || len(draft.Curves) != 4 || !containsTool(tools, string(ToolListAvailableValues)) {
			t.Fatalf("draft=%#v tools=%v", draft, tools)
		}
	})

	t.Run("unknown category remains unresolved", func(t *testing.T) {
		provider := &scriptedToolProvider{turns: []scriptedToolTurn{
			{ToolCalls: []ToolCall{
				{ID: "unknown", Name: ToolListCategoryValues, Params: []byte(`{"category":"量子数据库"}`)},
			}},
			{Intent: toolIntentJSON("unknown", DimensionTechnology, []string{"量子数据库"}, 1)},
		}}
		runner, err := NewTrendRunner(provider, runnerOptionsReader{options: languageOptions()}, languageSummaryReader{}, nil)
		if err != nil {
			t.Fatal(err)
		}
		if err := runner.Run(context.Background(), "哪些量子数据库？", func(StreamEvent) error { return nil }); err == nil {
			t.Fatal("missing trend evidence unexpectedly produced a successful draft")
		}
	})

	t.Run("database category excludes languages", func(t *testing.T) {
		options := languageOptions()
		options.TechnologyKeywords = append(options.TechnologyKeywords,
			jdserving.TechnologyKeywordFilterOption{Category: jdserving.FilterOption{Value: "databases-and-storage", Label: "数据库与存储"}, Value: "mysql", Label: "MySQL"},
		)
		provider := &scriptedToolProvider{turns: []scriptedToolTurn{
			{ToolCalls: []ToolCall{
				{ID: "categories", Name: ToolListTechnologyCategories, Params: []byte(`{}`)},
			}},
			{ToolCalls: []ToolCall{
				{ID: "database-values", Name: ToolListCategoryValues, Params: []byte(`{"category":"数据库与存储"}`)},
			}},
			{ToolCalls: []ToolCall{
				{ID: "summary", Name: ToolBatchTrendSummary, Params: []byte(`[{"dimension":"technology","value":"mysql","range":"month"}]`)},
			}},
			{Intent: toolIntentJSON("database", DimensionTechnology, []string{"mysql"}, 8)},
		}}
		draft, _ := runToolScenario(t, provider, options, languageSummaryReader{}, "哪些数据库正在被使用？")
		if draft == nil || len(draft.Curves) != 1 || draft.Curves[0].Condition.Value != "mysql" {
			t.Fatalf("database draft=%#v", draft)
		}
	})

	t.Run("backend batch failure keeps successful result", func(t *testing.T) {
		options := jdserving.FilterOptionsResponse{Projects: []jdserving.FilterOption{{Value: "good", Label: "Good"}, {Value: "bad", Label: "Bad"}}}
		provider := &scriptedToolProvider{turns: []scriptedToolTurn{
			{ToolCalls: []ToolCall{
				{ID: "summary", Name: ToolBatchTrendSummary, Params: []byte(`[{"dimension":"project","value":"good","range":"month"},{"dimension":"project","value":"bad","range":"month"}]`)},
			}},
			{Intent: toolIntentJSON("projects", DimensionProject, []string{"good", "bad"}, 8)},
		}}
		draft, tools := runToolScenario(t, provider, options, partialBatchSummaryReader{}, "哪些项目的岗位最多？")
		if draft == nil || draft.Status != DraftPartial || len(draft.Curves) != 1 || draft.Curves[0].Condition.Value != "good" || !containsTool(tools, string(ToolBatchTrendSummary)) {
			t.Fatalf("partial draft=%#v tools=%v", draft, tools)
		}
	})
}

func TestTrendRunnerRankedProjectsCanDirectlyBuildDraft(t *testing.T) {
	options := jdserving.FilterOptionsResponse{Projects: []jdserving.FilterOption{
		{Value: "alpha", Label: "Alpha"},
		{Value: "beta", Label: "Beta"},
		{Value: "gamma", Label: "Gamma"},
	}}
	provider := &scriptedToolProvider{turns: []scriptedToolTurn{
		{ToolCalls: []ToolCall{{
			ID:     "project-rank",
			Name:   ToolRankTrendValues,
			Params: []byte(`{"dimension":"project","range":"month","metric":"avg_daily_active_jobs","limit":8,"sub_query_id":"proj_top8_monthly"}`),
		}}},
		{Intent: toolIntentJSON("proj_top8_monthly", DimensionProject, []string{"*"}, 8)},
	}}
	runner, err := NewTrendRunner(provider, runnerOptionsReader{options: options}, runnerProjectSummaryReader{}, nil)
	if err != nil {
		t.Fatal(err)
	}

	var draft *Draft
	tools := make([]string, 0)
	err = runner.Run(context.Background(), "哪些项目的岗位最多？", func(event StreamEvent) error {
		if event.Type == StreamEventDraft {
			draft = event.Draft
		}
		if event.Type == StreamEventOperation && event.Status == StreamRunning && event.Tool != string(ToolAnalyzeIntent) {
			tools = append(tools, event.Tool)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("ranked projects should build a draft without a redundant summary call: %v", err)
	}
	if draft == nil || len(draft.Curves) != 3 {
		t.Fatalf("draft = %#v", draft)
	}
	for index, value := range []string{"alpha", "beta", "gamma"} {
		if draft.Curves[index].Condition.Value != value {
			t.Fatalf("curve %d = %#v, want value %q", index, draft.Curves[index], value)
		}
	}
	if !containsTool(tools, string(ToolRankTrendValues)) || !containsTool(tools, string(ToolBatchValidateDraft)) || containsTool(tools, string(ToolBatchTrendSummary)) {
		t.Fatalf("tools = %v", tools)
	}
}

func TestTrendRunnerRankedProjectsIgnoresUnrelatedSecondaryOption(t *testing.T) {
	options := jdserving.FilterOptionsResponse{Projects: []jdserving.FilterOption{
		{Value: "alpha", Label: "Alpha"},
		{Value: "beta", Label: "Beta"},
		{Value: "gamma", Label: "Gamma"},
	}}
	includeSecondary := true
	final, err := json.Marshal(Intent{
		ContractVersion: ContractVersionV1,
		SubQueries: []SubQuery{{
			ID:               "proj_top8_monthly",
			Dimension:        DimensionProject,
			Expressions:      []string{"*"},
			IncludeSecondary: &includeSecondary,
			Ranking:          RankingIntent{Metric: MetricAverageDailyActiveJobs, Order: OrderDescending, Limit: 8},
		}},
		TimeRange: TimeRange{Kind: RangeMonth},
		Output:    OutputIntent{SeriesMetric: SeriesMetricDailyActiveJobs, ChartType: ChartTypeLine},
	})
	if err != nil {
		t.Fatal(err)
	}
	provider := &scriptedToolProvider{turns: []scriptedToolTurn{
		{ToolCalls: []ToolCall{{
			ID:     "project-rank",
			Name:   ToolRankTrendValues,
			Params: []byte(`{"dimension":"project","range":"month","metric":"avg_daily_active_jobs","limit":8,"sub_query_id":"proj_top8_monthly"}`),
		}}},
		{Intent: final},
	}}
	runner, err := NewTrendRunner(provider, runnerOptionsReader{options: options}, runnerProjectSummaryReader{}, nil)
	if err != nil {
		t.Fatal(err)
	}

	var draft *Draft
	tools := make([]string, 0)
	err = runner.Run(context.Background(), "哪些项目的岗位最多？", func(event StreamEvent) error {
		if event.Type == StreamEventDraft {
			draft = event.Draft
		}
		if event.Type == StreamEventOperation && event.Status == StreamRunning && event.Tool != string(ToolAnalyzeIntent) {
			tools = append(tools, event.Tool)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("ranked projects should ignore the unrelated secondary-family option: %v", err)
	}
	if draft == nil || len(draft.Curves) != 3 || draft.Curves[0].Condition.Value != "alpha" {
		t.Fatalf("draft = %#v", draft)
	}
	if !containsTool(tools, string(ToolRankTrendValues)) || containsTool(tools, string(ToolBatchTrendSummary)) {
		t.Fatalf("tools = %v", tools)
	}
}

func TestTrendRunnerRankedProjectsIgnoresRedundantToolSubQueryID(t *testing.T) {
	options := jdserving.FilterOptionsResponse{Projects: []jdserving.FilterOption{
		{Value: "alpha", Label: "Alpha"},
		{Value: "beta", Label: "Beta"},
		{Value: "gamma", Label: "Gamma"},
	}}
	final := []byte(`{"contract_version":"ai-trend-draft-v1","sub_queries":[{"id":"proj_top8_monthly","sub_query_id":"proj_top8_monthly","dimension":"project","expressions":["*"],"ranking":{"metric":"avg_daily_active_jobs","order":"desc","limit":8}}],"time_range":{"kind":"month"},"output":{"series_metric":"daily_active_jobs","chart_type":"line"}}`)
	provider := &scriptedToolProvider{turns: []scriptedToolTurn{
		{ToolCalls: []ToolCall{{
			ID:     "project-rank",
			Name:   ToolRankTrendValues,
			Params: []byte(`{"dimension":"project","range":"month","metric":"avg_daily_active_jobs","limit":8,"sub_query_id":"proj_top8_monthly"}`),
		}}},
		{Intent: final},
	}}
	runner, err := NewTrendRunner(provider, runnerOptionsReader{options: options}, runnerProjectSummaryReader{}, nil)
	if err != nil {
		t.Fatal(err)
	}

	var draft *Draft
	err = runner.Run(context.Background(), "哪些项目的岗位最多？", func(event StreamEvent) error {
		if event.Type == StreamEventDraft {
			draft = event.Draft
		}
		return nil
	})
	if err != nil {
		t.Fatalf("ranked projects should ignore a redundant tool sub-query id: %v", err)
	}
	if draft == nil || len(draft.Curves) != 3 || draft.Curves[0].Condition.Value != "alpha" {
		t.Fatalf("draft = %#v", draft)
	}
}

func TestTrendRunnerRankedProjectsNormalizesRankToolFieldAliases(t *testing.T) {
	options := jdserving.FilterOptionsResponse{Projects: []jdserving.FilterOption{
		{Value: "alpha", Label: "Alpha"},
		{Value: "beta", Label: "Beta"},
		{Value: "gamma", Label: "Gamma"},
	}}
	final := []byte(`{"contract_version":"ai-trend-draft-v1","sub_queries":[{"id":"proj_top8_monthly","dimension":"project","expressions":["*"],"metric":"avg_daily_active_jobs","time_range":"month","ranking":{"order":"desc","limit":8}}],"time_range":{"kind":"month"},"output":{"series_metric":"daily_active_jobs","chart_type":"line"}}`)
	provider := &scriptedToolProvider{turns: []scriptedToolTurn{
		{ToolCalls: []ToolCall{{
			ID:     "project-rank",
			Name:   ToolRankTrendValues,
			Params: []byte(`{"dimension":"project","range":"month","metric":"avg_daily_active_jobs","limit":8,"sub_query_id":"proj_top8_monthly"}`),
		}}},
		{Intent: final},
	}}
	runner, err := NewTrendRunner(provider, runnerOptionsReader{options: options}, runnerProjectSummaryReader{}, nil)
	if err != nil {
		t.Fatal(err)
	}

	var draft *Draft
	err = runner.Run(context.Background(), "哪些项目的岗位最多？", func(event StreamEvent) error {
		if event.Type == StreamEventDraft {
			draft = event.Draft
		}
		return nil
	})
	if err != nil {
		t.Fatalf("ranked projects should normalize rank tool field aliases: %v", err)
	}
	if draft == nil || len(draft.Curves) != 3 || draft.Curves[0].Condition.Value != "alpha" {
		t.Fatalf("draft = %#v", draft)
	}
}

func TestTrendRunnerDebugTraceIncludesIntentDraftAndToolExchange(t *testing.T) {
	provider := &scriptedToolProvider{turns: []scriptedToolTurn{
		{ToolCalls: []ToolCall{{ID: "summary", Name: ToolBatchTrendSummary, Params: []byte(`[{"dimension":"technology","value":"go","range":"month"}]`)}}},
		{Intent: toolIntentJSON("debug", DimensionTechnology, []string{"go"}, 1)},
	}}
	runner, err := NewTrendRunner(provider, runnerOptionsReader{options: languageOptions()}, languageSummaryReader{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	collector := &debugEventCollector{}
	if err := runner.RunDebug(context.Background(), "比较 Go", func(StreamEvent) error { return nil }, collector); err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for _, event := range collector.events {
		seen[event.Type] = true
	}
	for _, required := range []string{DebugEventStream, DebugEventToolCall, DebugEventToolResult, DebugEventFinalIntent, DebugEventDraft, DebugEventTerminal} {
		if !seen[required] {
			t.Fatalf("debug trace missing %q: %#v", required, collector.events)
		}
	}
}

func TestTrendRunnerDebugDatabaseQuestionPlansBeforeFinalDelivery(t *testing.T) {
	options := languageOptions()
	options.TechnologyKeywords = append(options.TechnologyKeywords,
		jdserving.TechnologyKeywordFilterOption{Category: jdserving.FilterOption{Value: "databases-and-storage", Label: "数据库与存储"}, Value: "mysql", Label: "MySQL"},
	)
	provider := &runnerClassifierProvider{
		tags: []ServiceTag{ServiceTagTrend},
		turns: []scriptedToolTurn{
			{ToolCalls: []ToolCall{{ID: "database-summary", Name: ToolBatchTrendSummary, Params: []byte(`[{"dimension":"technology","value":"mysql","range":"month"}]`)}}},
			{Intent: toolIntentJSON("databases", DimensionTechnology, []string{"mysql"}, 1)},
		},
	}
	runner, err := NewTrendRunner(provider, runnerOptionsReader{options: options}, runnerSummaryReader{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	collector := &debugEventCollector{}
	if err := runner.RunDebug(context.Background(), "哪些数据库正在被使用？", func(StreamEvent) error { return nil }, collector); err != nil {
		t.Fatal(err)
	}

	classification, planningEvidence, finalDelivery := -1, -1, -1
	for index, event := range collector.events {
		if event.Type == DebugEventStream && event.Stream != nil && event.Stream.Tool == string(ToolClassifyServiceModes) && event.Stream.Status == StreamCompleted {
			classification = index
		}
		if event.Type == DebugEventToolResult && event.Phase == AgentTurnPhasePlanning && event.Tool == string(ToolBatchTrendSummary) && event.Status == string(StreamCompleted) {
			planningEvidence = index
		}
		if event.Type == DebugEventFinalIntent && event.Phase == AgentTurnPhaseFinalDelivery {
			finalDelivery = index
		}
	}
	if classification < 0 || planningEvidence < 0 || finalDelivery < 0 {
		t.Fatalf("debug trace is missing classification, planning evidence, or final delivery: %#v", collector.events)
	}
	if classification >= planningEvidence || planningEvidence >= finalDelivery {
		t.Fatalf("debug trace order must be classification -> planning evidence -> final delivery: %#v", collector.events)
	}
}

func containsTool(tools []string, wanted string) bool {
	for _, tool := range tools {
		if strings.TrimSpace(tool) == wanted {
			return true
		}
	}
	return false
}
