package aitrend

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"mrolescope/internal/jdserving"
)

type runnerOptionsReader struct {
	options jdserving.FilterOptionsResponse
}

type failingRunnerOptionsReader struct{}

func (failingRunnerOptionsReader) ListFilterOptions(context.Context) (jdserving.FilterOptionsResponse, error) {
	return jdserving.FilterOptionsResponse{}, fmt.Errorf("options backend unavailable")
}

func (reader runnerOptionsReader) ListFilterOptions(context.Context) (jdserving.FilterOptionsResponse, error) {
	return reader.options, nil
}

type runnerSummaryReader struct{}

func (runnerSummaryReader) ReadTrendSummary(_ context.Context, query jdserving.TrendQuery) (jdserving.TrendSummary, error) {
	counts := map[string]int{"redis": 12, "mysql": 8, "postgresql": 4}
	count := counts[query.Condition.Value]
	average := float64(count)
	return jdserving.TrendSummary{
		Curve:                  jdserving.TrendCurve{Dimension: jdserving.TrendDimensionTechnology, Value: query.Condition.Value, Label: strings.ToUpper(query.Condition.Value)},
		AverageDailyActiveJobs: &average,
		PeriodEndActiveJobs:    &count,
		ValidObservationDays:   1,
	}, nil
}

func TestTrendRunnerGuidanceOnlyDoesNotBuildDraft(t *testing.T) {
	provider := &runnerClassifierProvider{tags: []ServiceTag{ServiceTagGuidance}}
	runner, err := NewTrendRunner(provider, runnerOptionsReader{}, runnerSummaryReader{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	var events []StreamEvent
	if err := runner.Run(context.Background(), "你好", func(event StreamEvent) error {
		events = append(events, event)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	for _, event := range events {
		if event.Type == StreamEventDraft {
			t.Fatalf("guidance-only request emitted Draft: %#v", events)
		}
	}
	foundMessage, foundSuccess := false, false
	for _, event := range events {
		if event.Type == StreamEventAssistant && event.Status == StreamRunning && event.Delta != "" {
			foundMessage = true
		}
		if event.Type == StreamEventDone && event.Status == StreamSuccess {
			foundSuccess = true
		}
	}
	if !foundMessage || !foundSuccess {
		t.Fatalf("guidance events = %#v", events)
	}
}

func TestTrendRunnerGuidanceClassificationSkipsAccidentalTrendToolResult(t *testing.T) {
	provider := &runnerClassifierProvider{tags: []ServiceTag{ServiceTagGuidance}}
	runner, err := NewTrendRunner(provider, runnerOptionsReader{}, runnerSummaryReader{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	var events []StreamEvent
	if err := runner.Run(context.Background(), "你好", func(event StreamEvent) error {
		events = append(events, event)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	foundTool, foundDraft, foundSuccess := false, false, false
	for _, event := range events {
		if event.Type == StreamEventOperation && event.Tool == string(ToolListAvailableValues) {
			foundTool = true
		}
		if event.Type == StreamEventDraft {
			foundDraft = true
		}
		if event.Type == StreamEventDone && event.Status == StreamSuccess {
			foundSuccess = true
		}
	}
	if foundTool || foundDraft || !foundSuccess {
		t.Fatalf("guidance accidental-tool events = %#v", events)
	}
}

type runnerProjectSummaryReader struct{}

func (runnerProjectSummaryReader) ReadTrendSummary(_ context.Context, query jdserving.TrendQuery) (jdserving.TrendSummary, error) {
	counts := map[string]float64{"alpha": 30, "beta": 20, "gamma": 10}
	average := counts[query.Condition.Value]
	return jdserving.TrendSummary{
		Curve:                  jdserving.TrendCurve{Dimension: jdserving.TrendDimensionProject, Value: query.Condition.Value, Label: query.Condition.Value},
		AverageDailyActiveJobs: &average,
		ValidObservationDays:   1,
	}, nil
}

type languageSummaryReader struct{}

func (languageSummaryReader) ReadTrendSummary(_ context.Context, query jdserving.TrendQuery) (jdserving.TrendSummary, error) {
	counts := map[string]float64{"cpp": 30, "python": 20, "go": 10, "unreal-engine": 40}
	average := counts[query.Condition.Value]
	return jdserving.TrendSummary{
		Curve:                  jdserving.TrendCurve{Dimension: jdserving.TrendDimensionTechnology, Value: query.Condition.Value, Label: query.Condition.Value},
		AverageDailyActiveJobs: &average,
		ValidObservationDays:   1,
	}, nil
}

type databaseCategorySummaryReader struct{}

func (databaseCategorySummaryReader) ReadTrendSummary(_ context.Context, query jdserving.TrendQuery) (jdserving.TrendSummary, error) {
	values := map[string]float64{
		"alluxio": 2, "clickhouse": 1, "milvus": 0.64, "mongodb": 6,
		"mysql": 9.12, "postgresql": 2.64, "redis": 10.12, "starrocks": 1.44,
		"tidb": 8.5, "tikv": 7.5,
	}
	average := values[query.Condition.Value]
	return jdserving.TrendSummary{
		Curve:                  jdserving.TrendCurve{Dimension: jdserving.TrendDimensionTechnology, Value: query.Condition.Value, Label: query.Condition.Value},
		AverageDailyActiveJobs: &average,
		ValidObservationDays:   1,
	}, nil
}

func TestTrendRunnerCompletesCategorySummaryBatchesBeforeRanking(t *testing.T) {
	values := []jdserving.TechnologyKeywordFilterOption{
		{Category: jdserving.FilterOption{Value: "databases-and-storage", Label: "数据库与存储"}, Value: "alluxio", Label: "Alluxio"},
		{Category: jdserving.FilterOption{Value: "databases-and-storage", Label: "数据库与存储"}, Value: "clickhouse", Label: "ClickHouse"},
		{Category: jdserving.FilterOption{Value: "databases-and-storage", Label: "数据库与存储"}, Value: "milvus", Label: "Milvus"},
		{Category: jdserving.FilterOption{Value: "databases-and-storage", Label: "数据库与存储"}, Value: "mongodb", Label: "MongoDB"},
		{Category: jdserving.FilterOption{Value: "databases-and-storage", Label: "数据库与存储"}, Value: "mysql", Label: "MySQL"},
		{Category: jdserving.FilterOption{Value: "databases-and-storage", Label: "数据库与存储"}, Value: "postgresql", Label: "PostgreSQL"},
		{Category: jdserving.FilterOption{Value: "databases-and-storage", Label: "数据库与存储"}, Value: "redis", Label: "Redis"},
		{Category: jdserving.FilterOption{Value: "databases-and-storage", Label: "数据库与存储"}, Value: "starrocks", Label: "StarRocks"},
		{Category: jdserving.FilterOption{Value: "databases-and-storage", Label: "数据库与存储"}, Value: "tidb", Label: "TiDB"},
		{Category: jdserving.FilterOption{Value: "databases-and-storage", Label: "数据库与存储"}, Value: "tikv", Label: "TiKV"},
	}
	options := jdserving.FilterOptionsResponse{TechnologyKeywords: values}
	allValues := []string{"alluxio", "clickhouse", "milvus", "mongodb", "mysql", "postgresql", "redis", "starrocks", "tidb", "tikv"}
	firstBatch, _ := json.Marshal(func() []map[string]any {
		result := make([]map[string]any, 0, 8)
		for _, value := range allValues[:8] {
			result = append(result, map[string]any{"dimension": "technology", "value": value, "range": "month"})
		}
		return result
	}())
	// Simulate the production failure: the model returned all formal values but
	// incorrectly treated the plural question as top-one.
	intent := toolIntentJSON("databases", DimensionTechnology, allValues, 1)
	provider := &scriptedToolProvider{turns: []scriptedToolTurn{
		{ToolCalls: []ToolCall{{ID: "summary", Name: ToolBatchTrendSummary, Params: firstBatch}}},
		{Intent: intent},
	}}
	runner, err := NewTrendRunner(provider, runnerOptionsReader{options: options}, databaseCategorySummaryReader{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	var draft *Draft
	var summaryCalls int
	if err := runner.Run(context.Background(), "哪些数据库正在被使用？", func(event StreamEvent) error {
		if event.Type == StreamEventDraft {
			draft = event.Draft
		}
		if event.Type == StreamEventOperation && event.Status == StreamRunning && event.Tool == string(ToolBatchTrendSummary) {
			summaryCalls++
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if draft == nil || len(draft.Curves) != 8 || summaryCalls != 2 {
		t.Fatalf("draft=%#v summaryCalls=%d", draft, summaryCalls)
	}
	want := []string{"redis", "mysql", "tidb", "tikv", "mongodb", "postgresql", "alluxio", "starrocks"}
	for index, value := range want {
		if draft.Curves[index].Condition.Value != value {
			t.Fatalf("curve[%d]=%q want %q; draft=%#v", index, draft.Curves[index].Condition.Value, value, draft)
		}
	}
}

func TestTrendRunnerUsesModelCategoryDiscoveryAndRankingLimit(t *testing.T) {
	options := jdserving.FilterOptionsResponse{TechnologyKeywords: []jdserving.TechnologyKeywordFilterOption{
		{Category: jdserving.FilterOption{Value: "programming-languages", Label: "编程语言"}, Value: "cpp", Label: "C++"},
		{Category: jdserving.FilterOption{Value: "programming-languages", Label: "编程语言"}, Value: "python", Label: "Python"},
		{Category: jdserving.FilterOption{Value: "programming-languages", Label: "编程语言"}, Value: "go", Label: "Go"},
		{Category: jdserving.FilterOption{Value: "game-engines", Label: "游戏引擎"}, Value: "unreal-engine", Label: "Unreal Engine"},
	}}
	finalIntent := []byte(`{"contract_version":"ai-trend-draft-v1","sub_queries":[{"id":"languages","dimension":"technology","expressions":["cpp","python","go"],"ranking":{"metric":"avg_daily_active_jobs","order":"desc","limit":1}}],"time_range":{"kind":"month"},"output":{"series_metric":"daily_active_jobs","chart_type":"line"}}`)
	provider := &scriptedToolProvider{turns: []scriptedToolTurn{
		{ToolCalls: []ToolCall{{ID: "categories", Name: ToolListTechnologyCategories, Params: []byte(`{}`)}}, InputTokens: 2, OutputTokens: 2},
		{ToolCalls: []ToolCall{{ID: "language-values", Name: ToolListCategoryValues, Params: []byte(`{"category":"编程语言"}`)}}, InputTokens: 2, OutputTokens: 2},
		{ToolCalls: []ToolCall{{ID: "language-summary", Name: ToolBatchTrendSummary, Params: []byte(`[{"dimension":"technology","value":"cpp","range":"month"},{"dimension":"technology","value":"python","range":"month"},{"dimension":"technology","value":"go","range":"month"}]`)}}, InputTokens: 2, OutputTokens: 2},
		{Intent: finalIntent, InputTokens: 2, OutputTokens: 2},
	}}
	runner, err := NewTrendRunner(provider, runnerOptionsReader{options: options}, languageSummaryReader{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	var draft *Draft
	if err := runner.Run(context.Background(), "使用最多的编程语言是什么", func(event StreamEvent) error {
		if event.Type == StreamEventDraft {
			draft = event.Draft
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if draft == nil || len(draft.Curves) != 1 || draft.Curves[0].Condition.Value != "cpp" {
		t.Fatalf("draft = %#v", draft)
	}
}

type wideGlobalSummaryReader struct{}

func (wideGlobalSummaryReader) ReadTrendSummary(_ context.Context, query jdserving.TrendQuery) (jdserving.TrendSummary, error) {
	var index int
	if len(query.Condition.Value) >= len("tech-") {
		_, _ = fmt.Sscanf(query.Condition.Value, "tech-%d", &index)
	}
	score := float64(index)
	return jdserving.TrendSummary{
		Curve:                  jdserving.TrendCurve{Dimension: jdserving.TrendDimensionTechnology, Value: query.Condition.Value, Label: query.Condition.Value},
		AverageDailyActiveJobs: &score,
		ValidObservationDays:   1,
	}, nil
}

func TestTrendRunnerGlobalRankingIncludesValuesBeyondCandidateBound(t *testing.T) {
	options := jdserving.FilterOptionsResponse{TechnologyKeywords: make([]jdserving.TechnologyKeywordFilterOption, 101)}
	for index := range options.TechnologyKeywords {
		value := fmt.Sprintf("tech-%03d", index)
		options.TechnologyKeywords[index] = jdserving.TechnologyKeywordFilterOption{Category: jdserving.FilterOption{Value: "synthetic", Label: "合成类别"}, Value: value, Label: value}
	}
	intent := Intent{ContractVersion: ContractVersionV1, SubQueries: []SubQuery{{ID: "all-tech", Dimension: DimensionTechnology, Expressions: []string{"*"}, Ranking: RankingIntent{Metric: MetricAverageDailyActiveJobs, Order: OrderDescending, Limit: 1}}}, TimeRange: TimeRange{Kind: RangeAll}, Output: OutputIntent{SeriesMetric: SeriesMetricDailyActiveJobs, ChartType: ChartTypeLine}}
	runner, err := NewTrendRunner(runnerIntentProvider{intent: intent}, runnerOptionsReader{options: options}, wideGlobalSummaryReader{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	var draft *Draft
	var events []StreamEvent
	if err := runner.Run(context.Background(), "使用最多的技术关键词是什么？", func(event StreamEvent) error {
		events = append(events, event)
		if event.Type == StreamEventDraft {
			draft = event.Draft
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if draft == nil || len(draft.Curves) != 1 || draft.Curves[0].Condition.Value != "tech-100" {
		t.Fatalf("global ranking draft = %#v, events=%#v, want tech-100", draft, events)
	}
}

func TestTrendRunnerRanksCompleteCategoryBeyondModelCandidateBound(t *testing.T) {
	for _, test := range []struct {
		count       int
		wantFirst   string
		wantPartial bool
	}{{125, "tech-124", false}, {170, "tech-135", true}} {
		t.Run(fmt.Sprintf("%d-values", test.count), func(t *testing.T) {
			options := jdserving.FilterOptionsResponse{TechnologyKeywords: make([]jdserving.TechnologyKeywordFilterOption, test.count)}
			for index := range options.TechnologyKeywords {
				value := fmt.Sprintf("tech-%03d", index)
				options.TechnologyKeywords[index] = jdserving.TechnologyKeywordFilterOption{Category: jdserving.FilterOption{Value: "synthetic", Label: "合成类别"}, Value: value, Label: value}
			}
			intent := Intent{ContractVersion: ContractVersionV1, SubQueries: []SubQuery{{ID: "category", Dimension: DimensionTechnology, Expressions: []string{"synthetic"}, Ranking: RankingIntent{Metric: MetricAverageDailyActiveJobs, Order: OrderDescending, Limit: 1}}}, TimeRange: TimeRange{Kind: RangeAll}, Output: OutputIntent{SeriesMetric: SeriesMetricDailyActiveJobs, ChartType: ChartTypeLine}}
			runner, err := NewTrendRunner(runnerIntentProvider{intent: intent}, runnerOptionsReader{options: options}, wideGlobalSummaryReader{}, nil)
			if err != nil {
				t.Fatal(err)
			}
			var draft *Draft
			var reply string
			if err := runner.Run(context.Background(), "使用最多的合成类别技术是什么", func(event StreamEvent) error {
				if event.Type == StreamEventDraft {
					draft = event.Draft
				}
				reply += event.Delta
				return nil
			}); err != nil {
				t.Fatal(err)
			}
			if draft == nil || len(draft.Curves) != 1 || draft.Curves[0].Condition.Value != test.wantFirst {
				t.Fatalf("category ranking = %#v, want first %q", draft, test.wantFirst)
			}
			if test.wantPartial && (draft.Status != DraftPartial || !strings.Contains(reply, "排名不完整")) {
				t.Fatalf("budget exhaustion was not disclosed: draft=%#v reply=%q", draft, reply)
			}
			if !test.wantPartial && draft.Status != DraftComplete {
				t.Fatalf("complete category was marked partial: %#v", draft)
			}
		})
	}
}

func TestTrendRunnerIgnoresGlobalTopResultsForCategoryRanking(t *testing.T) {
	options := jdserving.FilterOptionsResponse{TechnologyKeywords: make([]jdserving.TechnologyKeywordFilterOption, 0, 11)}
	for index := 0; index < 10; index++ {
		value := fmt.Sprintf("tech-%03d", index)
		options.TechnologyKeywords = append(options.TechnologyKeywords, jdserving.TechnologyKeywordFilterOption{Category: jdserving.FilterOption{Value: "synthetic", Label: "合成类别"}, Value: value, Label: value})
	}
	options.TechnologyKeywords = append(options.TechnologyKeywords, jdserving.TechnologyKeywordFilterOption{Category: jdserving.FilterOption{Value: "other-category", Label: "其他类别"}, Value: "tech-999", Label: "tech-999"})
	provider := &scriptedToolProvider{turns: []scriptedToolTurn{
		{ToolCalls: []ToolCall{{ID: "global", Name: ToolRankTrendValues, Params: json.RawMessage(`{"dimension":"technology","range":"all","metric":"avg_daily_active_jobs","limit":1,"sub_query_id":"category"}`)}}},
		{ToolCalls: []ToolCall{{ID: "summary", Name: ToolBatchTrendSummary, Params: json.RawMessage(`[{"dimension":"technology","value":"tech-000","range":"all"}]`)}}},
		{Intent: json.RawMessage(`{"contract_version":"ai-trend-draft-v1","sub_queries":[{"id":"category","dimension":"technology","expressions":["synthetic"],"ranking":{"metric":"avg_daily_active_jobs","order":"desc","limit":1}}],"time_range":{"kind":"all"},"output":{"series_metric":"daily_active_jobs","chart_type":"line"}}`)},
	}}
	runner, err := NewTrendRunner(provider, runnerOptionsReader{options: options}, wideGlobalSummaryReader{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	var draft *Draft
	if err := runner.Run(context.Background(), "使用最多的合成类别技术是什么", func(event StreamEvent) error {
		if event.Type == StreamEventDraft {
			draft = event.Draft
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if draft == nil || len(draft.Curves) != 1 || draft.Curves[0].Condition.Value != "tech-009" {
		t.Fatalf("category ranking used global top rather than full category: %#v", draft)
	}
}

func TestTrendRunnerRestoresWholeCategoryWhenModelSelectsOneMember(t *testing.T) {
	options := jdserving.FilterOptionsResponse{TechnologyKeywords: make([]jdserving.TechnologyKeywordFilterOption, 10)}
	for index := range options.TechnologyKeywords {
		value := fmt.Sprintf("tech-%03d", index)
		options.TechnologyKeywords[index] = jdserving.TechnologyKeywordFilterOption{Category: jdserving.FilterOption{Value: "synthetic", Label: "合成类别"}, Value: value, Label: value}
	}
	provider := &scriptedToolProvider{turns: []scriptedToolTurn{
		{ToolCalls: []ToolCall{{ID: "summary", Name: ToolBatchTrendSummary, Params: json.RawMessage(`[{"dimension":"technology","value":"tech-000","range":"all"}]`)}}},
		{Intent: json.RawMessage(`{"contract_version":"ai-trend-draft-v1","sub_queries":[{"id":"category","dimension":"technology","expressions":["tech-000"],"ranking":{"metric":"avg_daily_active_jobs","order":"desc","limit":1}}],"time_range":{"kind":"all"},"output":{"series_metric":"daily_active_jobs","chart_type":"line"}}`)},
	}}
	runner, err := NewTrendRunner(provider, runnerOptionsReader{options: options}, wideGlobalSummaryReader{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	var draft *Draft
	if err := runner.Run(context.Background(), "使用最多的合成类别技术是什么", func(event StreamEvent) error {
		if event.Type == StreamEventDraft {
			draft = event.Draft
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if draft == nil || len(draft.Curves) != 1 || draft.Curves[0].Condition.Value != "tech-009" {
		t.Fatalf("model's one-member subset replaced the full user category: %#v", draft)
	}
}

type runnerIntentProvider struct {
	intent Intent
}

func (provider runnerIntentProvider) AnalyzeIntent(context.Context, string, *ContractError) ([]byte, error) {
	return json.Marshal(provider.intent)
}

type runnerClassifierProvider struct {
	tags              []ServiceTag
	classificationErr error
	classifyCalls     int
	queryRouteCalls   int
	crossScopeCalls   int
	queryShapeStages  []string
	queryRoutes       []QueryRouteDecision
	crossScopes       []CrossScopeProposal
	crossScopeErr     error
	crossScopeErrors  []error
	routeUsage        tokenUsage
	scopeUsage        tokenUsage
	pendingScope      *CrossScopeProposal

	// queryShape* remains a fixture adapter for the pre-split scenarios. It
	// is converted to the new route/scope seam before reaching the Runner.
	queryShapeCalls  int
	queryShapeErr    error
	queryShapeErrors []error
	queryShapes      []QueryShapeDecision
	queryShapeFixes  []*QueryShapeCorrection
	analyzeCalls     int
	turns            []scriptedToolTurn
	turnCalls        int
}

type tokenUsage struct {
	input  int
	output int
}

func (provider *runnerClassifierProvider) AnalyzeIntent(context.Context, string, *ContractError) ([]byte, error) {
	provider.analyzeCalls++
	return []byte(`{"contract_version":"ai-trend-agent-v1","response_modes":["trend"]}`), nil
}

func (provider *runnerClassifierProvider) ClassifyServiceModes(context.Context, string) (ServiceModeClassification, int, int, error) {
	provider.classifyCalls++
	if provider.classificationErr != nil {
		return ServiceModeClassification{}, 7, 3, provider.classificationErr
	}
	return ServiceModeClassification{ContractVersion: ServiceModeContractVersionV1, ServiceTags: append([]ServiceTag(nil), provider.tags...)}, 7, 3, nil
}

func (provider *runnerClassifierProvider) DecideQueryRoute(_ context.Context, query string, correction *QueryShapeCorrection) (QueryRouteDecision, error) {
	provider.queryRouteCalls++
	provider.queryShapeCalls++
	provider.queryShapeStages = append(provider.queryShapeStages, "route")
	provider.queryShapeFixes = append(provider.queryShapeFixes, correction)
	if len(provider.queryShapeErrors) > 0 {
		err := provider.queryShapeErrors[0]
		provider.queryShapeErrors = provider.queryShapeErrors[1:]
		if err != nil {
			return QueryRouteDecision{}, err
		}
	}
	if provider.queryShapeErr != nil {
		return QueryRouteDecision{}, provider.queryShapeErr
	}
	if len(provider.queryRoutes) > 0 {
		decision := provider.queryRoutes[0]
		provider.queryRoutes = provider.queryRoutes[1:]
		return decision, nil
	}
	if len(provider.queryShapes) > 0 {
		decision := provider.queryShapes[0]
		provider.queryShapes = provider.queryShapes[1:]
		if err := ValidateQueryShapeDecision(decision, query); err != nil {
			return QueryRouteDecision{}, err
		}
		if !queryShapeRequestsCross(decision) {
			return QueryRouteDecision{ContractVersion: QueryRouteContractVersionV1, Route: QueryRouteOrdinary}, nil
		}
		proposal := CrossScopeProposal{ContractVersion: CrossScopeContractVersionV1, SubQueries: make([]CrossScopeSubQuery, 0, len(decision.SubQueries))}
		for _, subQuery := range decision.SubQueries {
			if subQuery.Kind != QueryShapeCross {
				continue
			}
			proposal.SubQueries = append(proposal.SubQueries, CrossScopeSubQuery{Filters: subQuery.Filters, GroupBy: subQuery.GroupBy})
		}
		provider.pendingScope = &proposal
		return QueryRouteDecision{ContractVersion: QueryRouteContractVersionV1, Route: QueryRouteCross}, nil
	}
	return QueryRouteDecision{ContractVersion: QueryRouteContractVersionV1, Route: QueryRouteOrdinary}, nil
}

func (provider *runnerClassifierProvider) DecideQueryRouteUsage(ctx context.Context, query string, correction *QueryShapeCorrection) (QueryRouteDecision, int, int, error) {
	decision, err := provider.DecideQueryRoute(ctx, query, correction)
	return decision, provider.routeUsage.input, provider.routeUsage.output, err
}

func (provider *runnerClassifierProvider) DecideCrossScope(_ context.Context, _ string) (CrossScopeProposal, error) {
	provider.crossScopeCalls++
	provider.queryShapeStages = append(provider.queryShapeStages, "scope")
	if len(provider.crossScopeErrors) > 0 {
		err := provider.crossScopeErrors[0]
		provider.crossScopeErrors = provider.crossScopeErrors[1:]
		if err != nil {
			return CrossScopeProposal{}, err
		}
	}
	if provider.crossScopeErr != nil {
		return CrossScopeProposal{}, provider.crossScopeErr
	}
	if len(provider.crossScopes) > 0 {
		proposal := provider.crossScopes[0]
		provider.crossScopes = provider.crossScopes[1:]
		return proposal, nil
	}
	if provider.pendingScope != nil {
		proposal := *provider.pendingScope
		provider.pendingScope = nil
		return proposal, nil
	}
	return CrossScopeProposal{}, fmt.Errorf("classifier provider has no cross scope")
}

func (provider *runnerClassifierProvider) DecideCrossScopeUsage(ctx context.Context, query string) (CrossScopeProposal, int, int, error) {
	proposal, err := provider.DecideCrossScope(ctx, query)
	return proposal, provider.scopeUsage.input, provider.scopeUsage.output, err
}

type runnerQueryShapeUsageProvider struct {
	*runnerClassifierProvider
	inputTokens  int
	outputTokens int
}

func (provider *runnerQueryShapeUsageProvider) DecideQueryRouteUsage(ctx context.Context, query string, correction *QueryShapeCorrection) (QueryRouteDecision, int, int, error) {
	decision, err := provider.runnerClassifierProvider.DecideQueryRoute(ctx, query, correction)
	return decision, provider.inputTokens, provider.outputTokens, err
}

func (provider *runnerQueryShapeUsageProvider) DecideCrossScopeUsage(ctx context.Context, query string) (CrossScopeProposal, int, int, error) {
	proposal, err := provider.runnerClassifierProvider.DecideCrossScope(ctx, query)
	return proposal, provider.inputTokens, provider.outputTokens, err
}

func (provider *runnerClassifierProvider) nextTurn() (scriptedToolTurn, error) {
	provider.turnCalls++
	if len(provider.turns) == 0 {
		return scriptedToolTurn{}, fmt.Errorf("classifier provider exhausted")
	}
	turn := provider.turns[0]
	provider.turns = provider.turns[1:]
	return turn, nil
}

func (provider *runnerClassifierProvider) PlanTrendTools(context.Context, string, *ContractError, []ToolConversation) (ToolPlanningTurn, error) {
	turn, err := provider.nextTurn()
	if err != nil {
		return ToolPlanningTurn{}, err
	}
	if len(turn.Intent) > 0 || len(turn.ToolCalls) == 0 {
		return ToolPlanningTurn{InputTokens: turn.InputTokens, OutputTokens: turn.OutputTokens}, planningContractError(ErrorInvalidCombination, "model_response", "classifier fixture planning response is invalid")
	}
	return ToolPlanningTurn{ToolCalls: turn.ToolCalls, InputTokens: turn.InputTokens, OutputTokens: turn.OutputTokens}, nil
}

func (provider *runnerClassifierProvider) FinalizeAgent(context.Context, string, *ContractError, []ToolConversation) (FinalAgentTurn, error) {
	turn, err := provider.nextTurn()
	if err != nil {
		return FinalAgentTurn{}, err
	}
	if len(turn.ToolCalls) > 0 || len(turn.Intent) == 0 {
		return FinalAgentTurn{InputTokens: turn.InputTokens, OutputTokens: turn.OutputTokens}, finalDeliveryContractError(ErrorInvalidCombination, "model_response", "classifier fixture final response is invalid")
	}
	return FinalAgentTurn{Intent: turn.Intent, InputTokens: turn.InputTokens, OutputTokens: turn.OutputTokens}, nil
}

func TestTrendRunnerClassificationFailuresFallbackToGuidanceWithoutTools(t *testing.T) {
	tests := []struct {
		name string
		err  error
	}{
		{name: "timeout", err: context.DeadlineExceeded},
		{name: "provider", err: &ContractError{Code: ErrorProviderFailure, Message: "provider unavailable"}},
		{name: "invalid json", err: &ContractError{Code: ErrorInvalidJSON, Message: "invalid classification"}},
		{name: "unknown tag", err: &ContractError{Code: ErrorInvalidEnum, Field: "service_tags", Message: "unknown tag"}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			provider := &runnerClassifierProvider{classificationErr: test.err}
			runner, err := NewTrendRunner(provider, runnerOptionsReader{}, runnerSummaryReader{}, nil)
			if err != nil {
				t.Fatal(err)
			}
			var events []StreamEvent
			var stats TrendRunStats
			runner.StatsSink = func(value TrendRunStats) { stats = value }
			if err := runner.Run(context.Background(), "你好", func(event StreamEvent) error {
				events = append(events, event)
				return nil
			}); err != nil {
				t.Fatal(err)
			}
			if provider.classifyCalls != 1 || provider.analyzeCalls != 0 {
				t.Fatalf("provider calls = classify:%d analyze:%d", provider.classifyCalls, provider.analyzeCalls)
			}
			for _, event := range events {
				if event.Type == StreamEventOperation && event.Tool != string(ToolClassifyServiceModes) {
					t.Fatalf("classification fallback entered downstream operation: %#v", events)
				}
				if event.Type == StreamEventDraft {
					t.Fatalf("classification fallback emitted draft: %#v", events)
				}
			}
			if stats.ClassificationStatus != "failed" || len(stats.ServiceTags) != 1 || stats.ServiceTags[0] != ServiceTagGuidance || stats.ClassificationInput != 7 || stats.ClassificationOutput != 3 {
				t.Fatalf("classification stats = %#v", stats)
			}
			if len(events) == 0 || events[len(events)-1].Type != StreamEventDone || events[len(events)-1].Status != StreamSuccess {
				t.Fatalf("classification fallback events = %#v", events)
			}
		})
	}
}

func TestTrendRunnerGuidanceClassificationSkipsTrendFlow(t *testing.T) {
	provider := &runnerClassifierProvider{tags: []ServiceTag{ServiceTagGuidance}}
	runner, err := NewTrendRunner(provider, runnerOptionsReader{}, runnerSummaryReader{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	var events []StreamEvent
	if err := runner.Run(context.Background(), "怎么使用趋势看板？", func(event StreamEvent) error {
		events = append(events, event)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if provider.classifyCalls != 1 || provider.analyzeCalls != 0 {
		t.Fatalf("provider calls = classify:%d analyze:%d", provider.classifyCalls, provider.analyzeCalls)
	}
	for _, event := range events {
		if event.Type == StreamEventOperation && event.Tool != string(ToolClassifyServiceModes) && event.Tool != string(ToolExplainDraft) {
			t.Fatalf("guidance classification entered trend flow: %#v", events)
		}
	}
}

func TestTrendRunnerClassifiesBeforeServingOptions(t *testing.T) {
	provider := &runnerClassifierProvider{tags: []ServiceTag{ServiceTagGuidance}}
	runner, err := NewTrendRunner(provider, failingRunnerOptionsReader{}, runnerSummaryReader{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	var events []StreamEvent
	if err := runner.Run(context.Background(), "你好", func(event StreamEvent) error {
		events = append(events, event)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if provider.classifyCalls != 1 || len(events) < 2 || events[0].Tool != string(ToolClassifyServiceModes) || events[0].Status != StreamRunning {
		t.Fatalf("classification did not precede options lookup: calls=%d events=%#v", provider.classifyCalls, events)
	}
}

func TestTrendRunnerRunsClassificationOnceBeforeTrendTools(t *testing.T) {
	intent := Intent{ContractVersion: ContractVersionV1, SubQueries: []SubQuery{{ID: "projects", Dimension: DimensionTechnology, Expressions: []string{"redis"}, Ranking: RankingIntent{Metric: MetricAverageDailyActiveJobs, Order: OrderDescending, Limit: 1}}}, TimeRange: TimeRange{Kind: RangeMonth}, Output: OutputIntent{SeriesMetric: SeriesMetricDailyActiveJobs, ChartType: ChartTypeLine}}
	intentJSON, err := json.Marshal(intent)
	if err != nil {
		t.Fatal(err)
	}
	provider := &runnerClassifierProvider{
		tags: []ServiceTag{ServiceTagTrend},
		turns: []scriptedToolTurn{
			{ToolCalls: []ToolCall{{ID: "summary", Name: ToolBatchTrendSummary, Params: []byte(`[{"dimension":"technology","value":"redis","range":"month"}]`)}}, InputTokens: 2, OutputTokens: 1},
			{Intent: intentJSON, InputTokens: 2, OutputTokens: 1},
		},
	}
	runner, err := NewTrendRunner(provider, runnerOptionsReader{}, runnerSummaryReader{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	var stats TrendRunStats
	runner.StatsSink = func(value TrendRunStats) { stats = value }
	var events []StreamEvent
	if err := runner.Run(context.Background(), "哪些技术的岗位最多？", func(event StreamEvent) error {
		events = append(events, event)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if provider.classifyCalls != 1 || provider.queryShapeCalls != 1 || provider.turnCalls != 2 {
		t.Fatalf("provider calls = classify:%d query-shape:%d turns:%d", provider.classifyCalls, provider.queryShapeCalls, provider.turnCalls)
	}
	if stats.ToolCalls != 1 || stats.ClassificationStatus != "completed" || stats.ClassificationInput != 7 || stats.ClassificationOutput != 3 || len(stats.ServiceTags) != 1 || stats.ServiceTags[0] != ServiceTagTrend {
		t.Fatalf("run stats = %#v", stats)
	}
	if len(events) < 2 || events[0].Type != StreamEventOperation || events[0].Tool != string(ToolClassifyServiceModes) || events[0].Status != StreamRunning || events[1].Tool != string(ToolClassifyServiceModes) || events[1].Status != StreamCompleted {
		t.Fatalf("classification events = %#v", events)
	}
}

type runnerClassifierWithoutQueryShape struct{}

func (runnerClassifierWithoutQueryShape) AnalyzeIntent(context.Context, string, *ContractError) ([]byte, error) {
	return []byte(`{"contract_version":"ai-trend-agent-v1","response_modes":["trend"]}`), nil
}

func (runnerClassifierWithoutQueryShape) ClassifyServiceModes(context.Context, string) (ServiceModeClassification, int, int, error) {
	return ServiceModeClassification{ContractVersion: ServiceModeContractVersionV1, ServiceTags: []ServiceTag{ServiceTagTrend}}, 0, 0, nil
}

func (runnerClassifierWithoutQueryShape) PlanTrendTools(context.Context, string, *ContractError, []ToolConversation) (ToolPlanningTurn, error) {
	return ToolPlanningTurn{}, nil
}

func (runnerClassifierWithoutQueryShape) FinalizeAgent(context.Context, string, *ContractError, []ToolConversation) (FinalAgentTurn, error) {
	return FinalAgentTurn{}, nil
}

func TestTrendRunnerQueryShapeIsRequiredForClassifiedTrendProvider(t *testing.T) {
	_, err := NewTrendRunner(runnerClassifierWithoutQueryShape{}, runnerOptionsReader{}, runnerSummaryReader{}, nil)
	contractErr, ok := err.(*ContractError)
	if !ok || contractErr.Code != ErrorConfigurationFailure {
		t.Fatalf("err = %#v", err)
	}
}

func TestTrendRunnerQueryRouteAndCrossScopeProviderSeam(t *testing.T) {
	t.Run("ordinary route never requests scope", func(t *testing.T) {
		intent := Intent{ContractVersion: ContractVersionV1, SubQueries: []SubQuery{{
			ID: "cpp", Dimension: DimensionTechnology, Expressions: []string{"cpp"},
			Ranking: RankingIntent{Metric: MetricAverageDailyActiveJobs, Order: OrderDescending, Limit: 1},
		}}, TimeRange: TimeRange{Kind: RangeMonth}, Output: OutputIntent{SeriesMetric: SeriesMetricDailyActiveJobs, ChartType: ChartTypeLine}}
		intentJSON, err := json.Marshal(intent)
		if err != nil {
			t.Fatal(err)
		}
		provider := &runnerClassifierProvider{
			tags:        []ServiceTag{ServiceTagTrend},
			queryRoutes: []QueryRouteDecision{{ContractVersion: QueryRouteContractVersionV1, Route: QueryRouteOrdinary}},
			routeUsage:  tokenUsage{input: 11, output: 5},
			turns: []scriptedToolTurn{
				{ToolCalls: []ToolCall{{ID: "summary", Name: ToolBatchTrendSummary, Params: []byte(`[{"dimension":"technology","value":"cpp","range":"month"}]`)}}},
				{Intent: intentJSON},
			},
		}
		var stats TrendRunStats
		runner, err := NewTrendRunner(provider, runnerOptionsReader{}, runnerSummaryReader{}, nil)
		if err != nil {
			t.Fatal(err)
		}
		runner.StatsSink = func(value TrendRunStats) { stats = value }
		if err := runner.Run(context.Background(), "C++ 的岗位数量趋势", func(StreamEvent) error { return nil }); err != nil {
			t.Fatal(err)
		}
		if provider.queryRouteCalls != 1 || provider.crossScopeCalls != 0 || !slices.Equal(provider.queryShapeStages, []string{"route"}) {
			t.Fatalf("query-shape provider stages = %#v route=%d scope=%d", provider.queryShapeStages, provider.queryRouteCalls, provider.crossScopeCalls)
		}
		if stats.InputTokens != 18 || stats.OutputTokens != 8 {
			t.Fatalf("route token accounting = %d/%d", stats.InputTokens, stats.OutputTokens)
		}
	})

	t.Run("cross route selects scope after route and retains both usages", func(t *testing.T) {
		snapshot := crossTestSnapshot()
		reader := &fakeCrossBatchReader{results: []jdserving.CrossStatisticsResult{{
			Total:  2,
			Groups: []jdserving.CrossStatisticsGroup{{Value: "python", Label: "Python", Count: 2}},
		}}}
		provider := &runnerClassifierProvider{
			tags:        []ServiceTag{ServiceTagTrend},
			queryRoutes: []QueryRouteDecision{{ContractVersion: QueryRouteContractVersionV1, Route: QueryRouteCross}},
			crossScopes: []CrossScopeProposal{{
				ContractVersion: CrossScopeContractVersionV1,
				SubQueries: []CrossScopeSubQuery{{
					Filters: []QueryShapeFilter{{Dimension: DimensionJobFamily, UserTerm: "后台", Role: QueryShapeInclude}},
					GroupBy: &QueryShapeGrouping{Dimension: DimensionTechnology, UserTerm: "主要用了哪些技术"},
				}},
			}},
			routeUsage: tokenUsage{input: 11, output: 5},
			scopeUsage: tokenUsage{input: 13, output: 7},
		}
		var stats TrendRunStats
		runner, err := NewTrendRunner(provider, crossRunnerOptions{options: snapshot.options, reader: reader}, crossRunnerSummary{}, nil)
		if err != nil {
			t.Fatal(err)
		}
		runner.StatsSink = func(value TrendRunStats) { stats = value }
		if err := runner.Run(context.Background(), "后台岗位主要用了哪些技术？", func(StreamEvent) error { return nil }); err != nil {
			t.Fatal(err)
		}
		if provider.queryRouteCalls != 1 || provider.crossScopeCalls != 1 || !slices.Equal(provider.queryShapeStages, []string{"route", "scope"}) {
			t.Fatalf("query-shape provider stages = %#v route=%d scope=%d", provider.queryShapeStages, provider.queryRouteCalls, provider.crossScopeCalls)
		}
		if stats.InputTokens != 31 || stats.OutputTokens != 15 {
			t.Fatalf("route/scope token accounting = %d/%d", stats.InputTokens, stats.OutputTokens)
		}
	})
}

func TestTrendRunnerQueryRouteAndCrossScopeTransitions(t *testing.T) {
	validScope := func(groupTerm string) CrossScopeProposal {
		return CrossScopeProposal{ContractVersion: CrossScopeContractVersionV1, SubQueries: []CrossScopeSubQuery{{
			Filters: []QueryShapeFilter{{Dimension: DimensionJobFamily, UserTerm: "后台", Role: QueryShapeInclude}},
			GroupBy: &QueryShapeGrouping{Dimension: DimensionTechnology, UserTerm: groupTerm},
		}}}
	}
	crossReader := func() *fakeCrossBatchReader {
		return &fakeCrossBatchReader{results: []jdserving.CrossStatisticsResult{{
			Total:  2,
			Groups: []jdserving.CrossStatisticsGroup{{Value: "python", Label: "Python", Count: 2}},
		}}}
	}

	t.Run("ordinary route continues ordinary planning", func(t *testing.T) {
		intent := Intent{ContractVersion: ContractVersionV1, SubQueries: []SubQuery{{
			ID: "cpp", Dimension: DimensionTechnology, Expressions: []string{"cpp"},
			Ranking: RankingIntent{Metric: MetricAverageDailyActiveJobs, Order: OrderDescending, Limit: 1},
		}}, TimeRange: TimeRange{Kind: RangeMonth}, Output: OutputIntent{SeriesMetric: SeriesMetricDailyActiveJobs, ChartType: ChartTypeLine}}
		intentJSON, err := json.Marshal(intent)
		if err != nil {
			t.Fatal(err)
		}
		provider := &runnerClassifierProvider{
			tags:        []ServiceTag{ServiceTagTrend},
			queryRoutes: []QueryRouteDecision{{ContractVersion: QueryRouteContractVersionV1, Route: QueryRouteOrdinary}},
			turns: []scriptedToolTurn{
				{ToolCalls: []ToolCall{{ID: "summary", Name: ToolBatchTrendSummary, Params: []byte(`[{"dimension":"technology","value":"cpp","range":"month"}]`)}}},
				{Intent: intentJSON},
			},
		}
		runner, err := NewTrendRunner(provider, runnerOptionsReader{}, runnerSummaryReader{}, nil)
		if err != nil {
			t.Fatal(err)
		}
		if err := runner.Run(context.Background(), "C++ 的岗位数量趋势", func(StreamEvent) error { return nil }); err != nil {
			t.Fatal(err)
		}
		if provider.queryRouteCalls != 1 || provider.crossScopeCalls != 0 || provider.turnCalls != 2 {
			t.Fatalf("ordinary route calls=%d scope=%d planner=%d", provider.queryRouteCalls, provider.crossScopeCalls, provider.turnCalls)
		}
	})

	t.Run("direct cross route obtains semantic scope", func(t *testing.T) {
		snapshot := crossTestSnapshot()
		reader := crossReader()
		provider := &runnerClassifierProvider{
			tags:        []ServiceTag{ServiceTagTrend},
			queryRoutes: []QueryRouteDecision{{ContractVersion: QueryRouteContractVersionV1, Route: QueryRouteCross}},
			crossScopes: []CrossScopeProposal{validScope("主要用了哪些技术")},
		}
		var stats TrendRunStats
		runner, err := NewTrendRunner(provider, crossRunnerOptions{options: snapshot.options, reader: reader}, crossRunnerSummary{}, nil)
		if err != nil {
			t.Fatal(err)
		}
		runner.StatsSink = func(value TrendRunStats) { stats = value }
		if err := runner.Run(context.Background(), "后台岗位主要用了哪些技术？", func(StreamEvent) error { return nil }); err != nil {
			t.Fatal(err)
		}
		if provider.queryRouteCalls != 1 || provider.crossScopeCalls != 1 || provider.turnCalls != 0 || stats.QueryShapeRoute != QueryShapeRouteAICross {
			t.Fatalf("direct cross calls=%d/%d planner=%d stats=%#v", provider.queryRouteCalls, provider.crossScopeCalls, provider.turnCalls, stats)
		}
	})

	t.Run("corrected route obtains semantic scope", func(t *testing.T) {
		snapshot := crossTestSnapshot()
		reader := crossReader()
		provider := &runnerClassifierProvider{
			tags: []ServiceTag{ServiceTagTrend},
			queryRoutes: []QueryRouteDecision{
				{ContractVersion: QueryRouteContractVersionV1, Route: QueryRouteOrdinary},
				{ContractVersion: QueryRouteContractVersionV1, Route: QueryRouteCross},
			},
			crossScopes: []CrossScopeProposal{validScope("主要用了哪些技术")},
		}
		var stats TrendRunStats
		runner, err := NewTrendRunner(provider, crossRunnerOptions{options: snapshot.options, reader: reader}, crossRunnerSummary{}, nil)
		if err != nil {
			t.Fatal(err)
		}
		runner.StatsSink = func(value TrendRunStats) { stats = value }
		if err := runner.Run(context.Background(), "后台岗位主要用了哪些技术？", func(StreamEvent) error { return nil }); err != nil {
			t.Fatal(err)
		}
		if provider.queryRouteCalls != 2 || provider.crossScopeCalls != 1 || stats.QueryShapeRoute != QueryShapeRouteRecheckedAICross || stats.QueryShapeCorrectionStatus != QueryShapeCorrectionAccepted {
			t.Fatalf("corrected cross calls=%d/%d stats=%#v", provider.queryRouteCalls, provider.crossScopeCalls, stats)
		}
	})

	t.Run("invalid scope uses high confidence fallback without another route call", func(t *testing.T) {
		snapshot := crossTestSnapshot()
		reader := crossReader()
		provider := &runnerClassifierProvider{
			tags:        []ServiceTag{ServiceTagTrend},
			queryRoutes: []QueryRouteDecision{{ContractVersion: QueryRouteContractVersionV1, Route: QueryRouteCross}},
			crossScopes: []CrossScopeProposal{{ContractVersion: CrossScopeContractVersionV1}},
		}
		var stats TrendRunStats
		runner, err := NewTrendRunner(provider, crossRunnerOptions{options: snapshot.options, reader: reader}, crossRunnerSummary{}, nil)
		if err != nil {
			t.Fatal(err)
		}
		runner.StatsSink = func(value TrendRunStats) { stats = value }
		if err := runner.Run(context.Background(), "后台岗位主要用了哪些技术？", func(StreamEvent) error { return nil }); err != nil {
			t.Fatal(err)
		}
		if provider.queryRouteCalls != 1 || provider.crossScopeCalls != 1 || stats.QueryShapeRoute != QueryShapeRouteApplicationFallback || stats.QueryShapeCorrectionStatus != QueryShapeCorrectionNotNeeded {
			t.Fatalf("invalid scope fallback calls=%d/%d stats=%#v", provider.queryRouteCalls, provider.crossScopeCalls, stats)
		}
	})

	t.Run("invalid scope without complete fallback never broadens to global ranking", func(t *testing.T) {
		snapshot := crossTestSnapshot()
		reader := crossReader()
		provider := &runnerClassifierProvider{
			tags:        []ServiceTag{ServiceTagTrend},
			queryRoutes: []QueryRouteDecision{{ContractVersion: QueryRouteContractVersionV1, Route: QueryRouteCross}},
			crossScopes: []CrossScopeProposal{{
				ContractVersion: CrossScopeContractVersionV1,
				SubQueries: []CrossScopeSubQuery{{
					Filters: []QueryShapeFilter{{Dimension: DimensionJobFamily, UserTerm: "量子", Role: QueryShapeInclude}},
					GroupBy: &QueryShapeGrouping{Dimension: DimensionTechnology, UserTerm: "哪些技术"},
				}},
			}},
		}
		runner, err := NewTrendRunner(provider, crossRunnerOptions{options: snapshot.options, reader: reader}, crossRunnerSummary{}, nil)
		if err != nil {
			t.Fatal(err)
		}
		err = runner.Run(context.Background(), "量子岗位哪些技术最多？", func(StreamEvent) error { return nil })
		if err == nil || provider.queryRouteCalls != 1 || provider.crossScopeCalls != 1 || provider.turnCalls != 0 || len(reader.queries) != 0 {
			t.Fatalf("invalid scope broadened: err=%v calls=%d/%d planner=%d stats=%#v", err, provider.queryRouteCalls, provider.crossScopeCalls, provider.turnCalls, reader.queries)
		}
	})
}

func TestTrendRunnerKeepsSameDimensionComparisonsOnOrdinaryPath(t *testing.T) {
	snapshot := crossTestSnapshot()
	snapshot.options.Projects = append(snapshot.options.Projects, jdserving.FilterOption{Value: "bravo", Label: "Beta"})
	for _, test := range []struct {
		name        string
		query       string
		dimension   Dimension
		expressions []string
		params      string
	}{
		{
			name:        "technology values",
			query:       "比较 Go 和 Python 的岗位数量趋势",
			dimension:   DimensionTechnology,
			expressions: []string{"go", "python"},
			params:      `[{"dimension":"technology","value":"go","range":"month"},{"dimension":"technology","value":"python","range":"month"}]`,
		},
		{
			name:        "project values",
			query:       "比较 Alpha 和 Beta 项目的岗位数量趋势",
			dimension:   DimensionProject,
			expressions: []string{"alpha", "bravo"},
			params:      `[{"dimension":"project","value":"alpha","range":"month"},{"dimension":"project","value":"bravo","range":"month"}]`,
		},
		{
			name:        "location values",
			query:       "上海和北京的岗位数量趋势",
			dimension:   DimensionLocation,
			expressions: []string{"上海", "北京"},
			params:      `[{"dimension":"location","value":"上海","range":"month"},{"dimension":"location","value":"北京","range":"month"}]`,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			reader := &fakeCrossBatchReader{}
			provider := &runnerClassifierProvider{
				tags:        []ServiceTag{ServiceTagTrend},
				queryRoutes: []QueryRouteDecision{{ContractVersion: QueryRouteContractVersionV1, Route: QueryRouteOrdinary}},
				turns: []scriptedToolTurn{
					{ToolCalls: []ToolCall{{ID: "summary", Name: ToolBatchTrendSummary, Params: []byte(test.params)}}},
					{Intent: toolIntentJSON("comparison", test.dimension, test.expressions, len(test.expressions))},
				},
			}
			var stats TrendRunStats
			runner, err := NewTrendRunner(provider, crossRunnerOptions{options: snapshot.options, reader: reader}, crossRunnerSummary{}, nil)
			if err != nil {
				t.Fatal(err)
			}
			runner.StatsSink = func(value TrendRunStats) { stats = value }
			if err := runner.Run(context.Background(), test.query, func(StreamEvent) error { return nil }); err != nil {
				t.Fatal(err)
			}
			if provider.queryRouteCalls != 1 || provider.crossScopeCalls != 0 || provider.turnCalls != 2 || len(reader.queries) != 0 {
				t.Fatalf("ordinary comparison entered cross path: route=%d scope=%d planner=%d statistics=%#v", provider.queryRouteCalls, provider.crossScopeCalls, provider.turnCalls, reader.queries)
			}
			if stats.QueryShapeRoute != QueryShapeRouteOrdinary || stats.QueryShapeCorrectionStatus != QueryShapeCorrectionNotNeeded {
				t.Fatalf("ordinary comparison query-shape outcome = %#v", stats)
			}
		})
	}
}

func TestTrendRunnerRecoversInvalidCrossScopeForProvenOrdinaryComparison(t *testing.T) {
	snapshot := crossTestSnapshot()
	reader := &fakeCrossBatchReader{}
	provider := &runnerClassifierProvider{
		tags:        []ServiceTag{ServiceTagTrend},
		queryRoutes: []QueryRouteDecision{{ContractVersion: QueryRouteContractVersionV1, Route: QueryRouteCross}},
		crossScopes: []CrossScopeProposal{{ContractVersion: CrossScopeContractVersionV1}},
		turns: []scriptedToolTurn{
			{ToolCalls: []ToolCall{{ID: "summary", Name: ToolBatchTrendSummary, Params: []byte(`[{"dimension":"location","value":"上海","range":"month"},{"dimension":"location","value":"北京","range":"month"}]`)}}},
			{Intent: toolIntentJSON("locations", DimensionLocation, []string{"上海", "北京"}, 2)},
		},
	}
	var stats TrendRunStats
	runner, err := NewTrendRunner(provider, crossRunnerOptions{options: snapshot.options, reader: reader}, crossRunnerSummary{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	runner.StatsSink = func(value TrendRunStats) { stats = value }
	if err := runner.Run(context.Background(), "上海和北京的岗位数量趋势", func(StreamEvent) error { return nil }); err != nil {
		t.Fatal(err)
	}
	if provider.queryRouteCalls != 1 || provider.crossScopeCalls != 1 || provider.turnCalls != 2 || len(reader.queries) != 0 {
		t.Fatalf("invalid cross scope did not recover to ordinary planning: route=%d scope=%d planner=%d statistics=%#v", provider.queryRouteCalls, provider.crossScopeCalls, provider.turnCalls, reader.queries)
	}
	if stats.QueryShapeRoute != QueryShapeRouteOrdinary || stats.QueryShapeCorrectionStatus != QueryShapeCorrectionNotNeeded {
		t.Fatalf("invalid cross scope query-shape outcome = %#v", stats)
	}
}

func TestTrendRunnerRequestsQueryShapeBeforeRuleMissAndDeterministicCross(t *testing.T) {
	ordinaryIntent := Intent{ContractVersion: ContractVersionV1, SubQueries: []SubQuery{{ID: "technology", Dimension: DimensionTechnology, Expressions: []string{"redis"}, Ranking: RankingIntent{Metric: MetricAverageDailyActiveJobs, Order: OrderDescending, Limit: 1}}}, TimeRange: TimeRange{Kind: RangeMonth}, Output: OutputIntent{SeriesMetric: SeriesMetricDailyActiveJobs, ChartType: ChartTypeLine}}
	ordinaryJSON, err := json.Marshal(ordinaryIntent)
	if err != nil {
		t.Fatal(err)
	}
	t.Run("rule miss", func(t *testing.T) {
		provider := &runnerClassifierProvider{tags: []ServiceTag{ServiceTagTrend}, turns: []scriptedToolTurn{
			{ToolCalls: []ToolCall{
				{ID: "summary", Name: ToolBatchTrendSummary, Params: []byte(`[{"dimension":"technology","value":"redis","range":"month"}]`)},
			}},
			{Intent: ordinaryJSON},
		}}
		runner, err := NewTrendRunner(provider, runnerOptionsReader{}, runnerSummaryReader{}, nil)
		if err != nil {
			t.Fatal(err)
		}
		if err := runner.Run(context.Background(), "Redis 的岗位数量趋势", func(StreamEvent) error { return nil }); err != nil {
			t.Fatal(err)
		}
		if provider.queryShapeCalls != 1 {
			t.Fatalf("query-shape calls = %d", provider.queryShapeCalls)
		}
	})
	t.Run("deterministic cross", func(t *testing.T) {
		snapshot := crossTestSnapshot()
		reader := &fakeCrossBatchReader{results: []jdserving.CrossStatisticsResult{{Total: 2}, {Total: 2, Groups: []jdserving.CrossStatisticsGroup{{Value: "backend", Label: "后端", Count: 2}}}}}
		provider := &runnerClassifierProvider{
			tags: []ServiceTag{ServiceTagTrend},
			queryShapes: []QueryShapeDecision{{
				ContractVersion: QueryShapeContractVersionV1,
				SubQueries: []QueryShapeSubQuery{{
					ID: "engine-families", Kind: QueryShapeCross,
					Filters:           []QueryShapeFilter{{Dimension: DimensionTechnology, UserTerm: "游戏引擎", Role: QueryShapeInclude}},
					GroupBy:           &QueryShapeGrouping{Dimension: DimensionJobFamily, UserTerm: "哪些岗位族"},
					Statistic:         QueryShapeCurrentEffectiveJobs,
					Order:             OrderDescending,
					Limit:             8,
					IndependentCurves: true,
				}},
			}},
		}
		runner, err := NewTrendRunner(provider, crossRunnerOptions{options: snapshot.options, reader: reader}, crossRunnerSummary{}, nil)
		if err != nil {
			t.Fatal(err)
		}
		if err := runner.Run(context.Background(), "游戏引擎相关岗位中哪些岗位族最多？", func(StreamEvent) error { return nil }); err != nil {
			t.Fatal(err)
		}
		if provider.queryShapeCalls != 1 {
			t.Fatalf("query-shape calls = %d", provider.queryShapeCalls)
		}
	})
}

func TestTrendRunnerUsesValidatedAIQueryShapeForRuleMissedCrossStatistics(t *testing.T) {
	snapshot := crossTestSnapshot()
	reader := &fakeCrossBatchReader{results: []jdserving.CrossStatisticsResult{{
		Total: 7,
		Groups: []jdserving.CrossStatisticsGroup{
			{Value: "python", Label: "Python", Count: 5},
			{Value: "go", Label: "Go", Count: 2},
		},
	}}}
	provider := &runnerClassifierProvider{
		tags: []ServiceTag{ServiceTagTrend},
		queryShapes: []QueryShapeDecision{{
			ContractVersion: QueryShapeContractVersionV1,
			SubQueries: []QueryShapeSubQuery{{
				ID: "backend-technologies", Kind: QueryShapeCross,
				Filters:           []QueryShapeFilter{{Dimension: DimensionJobFamily, UserTerm: "后台", Role: QueryShapeInclude}},
				GroupBy:           &QueryShapeGrouping{Dimension: DimensionTechnology, UserTerm: "技术栈有什么常见项"},
				Statistic:         QueryShapeCurrentEffectiveJobs,
				Order:             OrderDescending,
				Limit:             8,
				IndependentCurves: true,
			}},
		}},
	}
	runner, err := NewTrendRunner(provider, crossRunnerOptions{options: snapshot.options, reader: reader}, crossRunnerSummary{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	var events []StreamEvent
	if err := runner.Run(context.Background(), "后台岗位的技术栈有什么常见项？", func(event StreamEvent) error {
		events = append(events, event)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if provider.queryShapeCalls != 1 || provider.turnCalls != 0 {
		t.Fatalf("query-shape=%d ordinary planner turns=%d", provider.queryShapeCalls, provider.turnCalls)
	}
	if len(reader.queries) != 1 || reader.queries[0].GroupBy != jdserving.TrendDimension(DimensionTechnology) || len(reader.queries[0].Conditions) != 1 || reader.queries[0].Conditions[0].Dimension != jdserving.TrendDimension(DimensionJobFamily) || len(reader.queries[0].Conditions[0].Values) != 1 || reader.queries[0].Conditions[0].Values[0] != "backend" {
		t.Fatalf("query-shape did not produce the scoped application query: %#v", reader.queries)
	}
	var reply strings.Builder
	var draft *Draft
	for _, event := range events {
		if event.Type == StreamEventAssistant {
			reply.WriteString(event.Delta)
		}
		if event.Type == StreamEventDraft && event.Draft != nil {
			draft = event.Draft
		}
		if event.Type == StreamEventOperation && event.Tool == string(ToolRankTrendValues) {
			t.Fatalf("rule-missed scoped request fell back to global ranking: %#v", events)
		}
	}
	if !strings.Contains(reply.String(), "当前有效岗位中") || !strings.Contains(reply.String(), "不表示交集或并集") {
		t.Fatalf("cross delivery does not distinguish current statistics and independent curves: %q", reply.String())
	}
	technologyCurves := 0
	if draft != nil {
		for _, curve := range draft.Curves {
			if curve.Condition.Dimension == DimensionTechnology {
				technologyCurves++
			}
		}
	}
	if draft == nil || draft.Status != DraftComplete || len(draft.Curves) > MaxCurves || technologyCurves != 2 {
		t.Fatalf("independent technology draft = %#v", draft)
	}
}

func TestTrendRunnerEndToEndQueryShapeCrossAndOrdinaryRequests(t *testing.T) {
	crossDecision := func(groupTerm string) QueryShapeDecision {
		return QueryShapeDecision{ContractVersion: QueryShapeContractVersionV1, SubQueries: []QueryShapeSubQuery{{
			ID:                "backend-technologies",
			Kind:              QueryShapeCross,
			Filters:           []QueryShapeFilter{{Dimension: DimensionJobFamily, UserTerm: "后台", Role: QueryShapeInclude}},
			GroupBy:           &QueryShapeGrouping{Dimension: DimensionTechnology, UserTerm: groupTerm},
			Statistic:         QueryShapeCurrentEffectiveJobs,
			Order:             OrderDescending,
			Limit:             8,
			IndependentCurves: true,
		}}}
	}

	for _, test := range []struct {
		name      string
		query     string
		groupTerm string
	}{
		{name: "mainly used", query: "后台岗位主要用了哪些技术？", groupTerm: "主要用了哪些技术"},
		{name: "commonly used", query: "后台岗位常用什么技术？", groupTerm: "常用什么技术"},
	} {
		t.Run(test.name, func(t *testing.T) {
			snapshot := crossTestSnapshot()
			reader := &fakeCrossBatchReader{results: []jdserving.CrossStatisticsResult{{
				Total: 7,
				Groups: []jdserving.CrossStatisticsGroup{
					{Value: "python", Label: "Python", Count: 5},
					{Value: "go", Label: "Go", Count: 2},
				},
			}}}
			provider := &runnerClassifierProvider{
				tags:        []ServiceTag{ServiceTagTrend},
				queryShapes: []QueryShapeDecision{crossDecision(test.groupTerm)},
			}
			runner, err := NewTrendRunner(provider, crossRunnerOptions{options: snapshot.options, reader: reader}, crossRunnerSummary{}, nil)
			if err != nil {
				t.Fatal(err)
			}

			var reply strings.Builder
			var draft *Draft
			var events []StreamEvent
			if err := runner.Run(context.Background(), test.query, func(event StreamEvent) error {
				events = append(events, event)
				if event.Type == StreamEventAssistant {
					reply.WriteString(event.Delta)
				}
				if event.Type == StreamEventDraft {
					draft = event.Draft
				}
				return nil
			}); err != nil {
				t.Fatal(err)
			}

			if provider.queryShapeCalls != 1 || provider.turnCalls != 0 {
				t.Fatalf("calls = query-shape:%d ordinary-planner:%d", provider.queryShapeCalls, provider.turnCalls)
			}
			if len(reader.queries) != 1 || reader.queries[0].GroupBy != jdserving.TrendDimension(DimensionTechnology) || len(reader.queries[0].Conditions) != 1 || reader.queries[0].Conditions[0].Dimension != jdserving.TrendDimension(DimensionJobFamily) || len(reader.queries[0].Conditions[0].Values) != 1 || reader.queries[0].Conditions[0].Values[0] != "backend" {
				t.Fatalf("scoped current-statistics query = %#v", reader.queries)
			}
			if !strings.Contains(reply.String(), "当前有效岗位中") || !strings.Contains(reply.String(), "不表示交集或并集") {
				t.Fatalf("cross delivery must distinguish current statistics and independent curves: %q", reply.String())
			}
			if draft == nil || draft.Status != DraftComplete || len(draft.Curves) == 0 {
				t.Fatalf("pending editable draft = %#v", draft)
			}
			technologyCurves := 0
			for _, curve := range draft.Curves {
				if !curve.Selected {
					t.Fatalf("pending draft curve was not selectable: %#v", curve)
				}
				if curve.Condition.Dimension == DimensionTechnology {
					technologyCurves++
				}
			}
			if technologyCurves == 0 || technologyCurves > 8 || len(draft.Curves) > MaxCurves {
				t.Fatalf("independent technology curves = %#v", draft.Curves)
			}
			for _, event := range events {
				if event.Type == StreamEventOperation && event.Tool == string(ToolRankTrendValues) {
					t.Fatalf("scoped cross route fell back to global ranking: %#v", events)
				}
			}
		})
	}

	t.Run("ordinary c plus plus trend", func(t *testing.T) {
		options := crossTestSnapshot().options
		options.TechnologyKeywords = append(options.TechnologyKeywords, jdserving.TechnologyKeywordFilterOption{
			Category: jdserving.FilterOption{Value: "programming-languages", Label: "编程语言"},
			Value:    "cpp",
			Label:    "C++",
		})
		intent := Intent{
			ContractVersion: ContractVersionV1,
			SubQueries: []SubQuery{{
				ID:          "cpp",
				Dimension:   DimensionTechnology,
				Expressions: []string{"cpp"},
				Ranking:     RankingIntent{Metric: MetricAverageDailyActiveJobs, Order: OrderDescending, Limit: 1},
			}},
			TimeRange: TimeRange{Kind: RangeMonth},
			Output:    OutputIntent{SeriesMetric: SeriesMetricDailyActiveJobs, ChartType: ChartTypeLine},
		}
		intentJSON, err := json.Marshal(intent)
		if err != nil {
			t.Fatal(err)
		}
		provider := &runnerClassifierProvider{
			tags: []ServiceTag{ServiceTagTrend},
			turns: []scriptedToolTurn{
				{
					ToolCalls: []ToolCall{{
						ID:     "summary",
						Name:   ToolBatchTrendSummary,
						Params: []byte(`[{"dimension":"technology","value":"cpp","range":"month"}]`),
					}},
				},
				{Intent: intentJSON},
			},
		}
		runner, err := NewTrendRunner(provider, runnerOptionsReader{options: options}, languageSummaryReader{}, nil)
		if err != nil {
			t.Fatal(err)
		}
		var draft *Draft
		var events []StreamEvent
		if err := runner.Run(context.Background(), "C++ 的岗位数量趋势", func(event StreamEvent) error {
			events = append(events, event)
			if event.Type == StreamEventDraft {
				draft = event.Draft
			}
			return nil
		}); err != nil {
			t.Fatal(err)
		}
		if provider.queryShapeCalls != 1 || provider.turnCalls != 2 {
			t.Fatalf("ordinary calls = query-shape:%d planner:%d", provider.queryShapeCalls, provider.turnCalls)
		}
		if draft == nil || len(draft.Curves) != 1 || draft.Curves[0].Condition.Dimension != DimensionTechnology || draft.Curves[0].Condition.Value != "cpp" {
			t.Fatalf("ordinary C++ draft = %#v", draft)
		}
		for _, event := range events {
			if event.Type == StreamEventOperation && event.Tool == string(ToolCrossStatistics) {
				t.Fatalf("ordinary trend invoked cross statistics: %#v", events)
			}
		}
	})
}

func TestTrendRunnerContinuesOrdinaryPlanningWhenQueryShapeIsUnavailable(t *testing.T) {
	options := crossTestSnapshot().options
	options.TechnologyKeywords = append(options.TechnologyKeywords, jdserving.TechnologyKeywordFilterOption{
		Category: jdserving.FilterOption{Value: "programming-languages", Label: "编程语言"}, Value: "cpp", Label: "C++",
	})
	intent := Intent{ContractVersion: ContractVersionV1, SubQueries: []SubQuery{{
		ID: "cpp", Dimension: DimensionTechnology, Expressions: []string{"cpp"},
		Ranking: RankingIntent{Metric: MetricAverageDailyActiveJobs, Order: OrderDescending, Limit: 1},
	}}, TimeRange: TimeRange{Kind: RangeMonth}, Output: OutputIntent{SeriesMetric: SeriesMetricDailyActiveJobs, ChartType: ChartTypeLine}}
	intentJSON, err := json.Marshal(intent)
	if err != nil {
		t.Fatal(err)
	}
	provider := &runnerClassifierProvider{
		tags:          []ServiceTag{ServiceTagTrend},
		queryShapeErr: errors.New("query shape provider unavailable"),
		turns: []scriptedToolTurn{
			{ToolCalls: []ToolCall{{ID: "summary", Name: ToolBatchTrendSummary, Params: []byte(`[{"dimension":"technology","value":"cpp","range":"month"}]`)}}},
			{Intent: intentJSON},
		},
	}
	runner, err := NewTrendRunner(provider, runnerOptionsReader{options: options}, languageSummaryReader{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	var stats TrendRunStats
	runner.StatsSink = func(value TrendRunStats) { stats = value }
	var events []StreamEvent
	if err := runner.Run(context.Background(), "C++ 的岗位数量趋势", func(event StreamEvent) error {
		events = append(events, event)
		return nil
	}); err != nil {
		t.Fatalf("ordinary trend was blocked by unavailable query shape: %v", err)
	}
	if provider.queryShapeCalls != 1 || provider.turnCalls != 2 {
		t.Fatalf("calls = query-shape:%d planner:%d", provider.queryShapeCalls, provider.turnCalls)
	}
	if stats.QueryShapeRoute != QueryShapeRouteUnavailable || stats.QueryShapeCorrectionStatus != QueryShapeCorrectionNotNeeded {
		t.Fatalf("query shape stats = %#v", stats)
	}
	for _, event := range events {
		if event.Type == StreamEventOperation && event.Tool == string(ToolCrossStatistics) {
			t.Fatalf("ordinary compatibility fallback invoked cross statistics: %#v", events)
		}
	}
}

func TestTrendRunnerControlledDebugQueryShapeAcceptance(t *testing.T) {
	backendTechnologyDecision := func(groupTerm string) QueryShapeDecision {
		return QueryShapeDecision{ContractVersion: QueryShapeContractVersionV1, SubQueries: []QueryShapeSubQuery{{
			ID:                "backend-technologies",
			Kind:              QueryShapeCross,
			Filters:           []QueryShapeFilter{{Dimension: DimensionJobFamily, UserTerm: "后台", Role: QueryShapeInclude}},
			GroupBy:           &QueryShapeGrouping{Dimension: DimensionTechnology, UserTerm: groupTerm},
			Statistic:         QueryShapeCurrentEffectiveJobs,
			Order:             OrderDescending,
			Limit:             8,
			IndependentCurves: true,
		}}}
	}
	assertBoundedQueryShapeTrace := func(t *testing.T, events []DebugTraceEvent, route QueryShapeRoute, correction QueryShapeCorrectionStatus, count int) {
		t.Helper()
		var shapeEvents []DebugTraceEvent
		for _, event := range events {
			if event.Type == DebugEventQueryShape {
				shapeEvents = append(shapeEvents, event)
			}
		}
		if len(shapeEvents) != count {
			t.Fatalf("query-shape debug events = %#v", shapeEvents)
		}
		terminal := shapeEvents[len(shapeEvents)-1]
		if terminal.Operation != "terminal" || terminal.QueryShapeRoute != route || terminal.QueryShapeCorrectionStatus != correction {
			t.Fatalf("query-shape debug terminal = %#v", terminal)
		}
		for _, event := range shapeEvents {
			data, err := json.Marshal(event)
			if err != nil {
				t.Fatal(err)
			}
			for _, forbidden := range []string{"后台", "主要用了哪些技术", "常用什么技术", "prompt", "evidence", "sql", `"backend"`} {
				if strings.Contains(strings.ToLower(string(data)), strings.ToLower(forbidden)) {
					t.Fatalf("query-shape debug event leaked %q: %s", forbidden, data)
				}
			}
		}
	}
	containsOperation := func(events []StreamEvent, tool ToolName) bool {
		for _, event := range events {
			if event.Type == StreamEventOperation && event.Tool == string(tool) {
				return true
			}
		}
		return false
	}

	for _, test := range []struct {
		name      string
		query     string
		groupTerm string
	}{
		{name: "mainly used", query: "后台岗位主要用了哪些技术？", groupTerm: "主要用了哪些技术"},
		{name: "commonly used", query: "后台岗位常用什么技术？", groupTerm: "常用什么技术"},
	} {
		t.Run(test.name, func(t *testing.T) {
			snapshot := crossTestSnapshot()
			reader := &fakeCrossBatchReader{results: []jdserving.CrossStatisticsResult{{
				Total:  2,
				Groups: []jdserving.CrossStatisticsGroup{{Value: "python", Label: "Python", Count: 2}},
			}}}
			provider := &runnerClassifierProvider{tags: []ServiceTag{ServiceTagTrend}, queryShapes: []QueryShapeDecision{backendTechnologyDecision(test.groupTerm)}}
			runner, err := NewTrendRunner(provider, crossRunnerOptions{options: snapshot.options, reader: reader}, crossRunnerSummary{}, nil)
			if err != nil {
				t.Fatal(err)
			}
			collector := &debugEventCollector{}
			var stream []StreamEvent
			if err := runner.RunDebug(context.Background(), test.query, func(event StreamEvent) error {
				stream = append(stream, event)
				return nil
			}, collector); err != nil {
				t.Fatal(err)
			}
			if provider.queryShapeCalls != 1 || provider.turnCalls != 0 || len(reader.queries) != 1 || containsOperation(stream, ToolRankTrendValues) {
				t.Fatalf("controlled cross run used a model ranking: query-shape:%d planner:%d statistics:%#v stream:%#v", provider.queryShapeCalls, provider.turnCalls, reader.queries, stream)
			}
			assertBoundedQueryShapeTrace(t, collector.events, QueryShapeRouteAICross, QueryShapeCorrectionNotNeeded, 5)
		})
	}

	t.Run("ordinary C++", func(t *testing.T) {
		options := crossTestSnapshot().options
		options.TechnologyKeywords = append(options.TechnologyKeywords, jdserving.TechnologyKeywordFilterOption{
			Category: jdserving.FilterOption{Value: "programming-languages", Label: "编程语言"}, Value: "cpp", Label: "C++",
		})
		intent := Intent{ContractVersion: ContractVersionV1, SubQueries: []SubQuery{{
			ID: "cpp", Dimension: DimensionTechnology, Expressions: []string{"cpp"},
			Ranking: RankingIntent{Metric: MetricAverageDailyActiveJobs, Order: OrderDescending, Limit: 1},
		}}, TimeRange: TimeRange{Kind: RangeMonth}, Output: OutputIntent{SeriesMetric: SeriesMetricDailyActiveJobs, ChartType: ChartTypeLine}}
		intentJSON, err := json.Marshal(intent)
		if err != nil {
			t.Fatal(err)
		}
		provider := &runnerClassifierProvider{tags: []ServiceTag{ServiceTagTrend}, turns: []scriptedToolTurn{
			{
				ToolCalls: []ToolCall{{
					ID:     "summary",
					Name:   ToolBatchTrendSummary,
					Params: []byte(`[{"dimension":"technology","value":"cpp","range":"month"}]`),
				}},
			},
			{Intent: intentJSON},
		}}
		runner, err := NewTrendRunner(provider, runnerOptionsReader{options: options}, languageSummaryReader{}, nil)
		if err != nil {
			t.Fatal(err)
		}
		collector := &debugEventCollector{}
		var stream []StreamEvent
		if err := runner.RunDebug(context.Background(), "C++ 的岗位数量趋势", func(event StreamEvent) error {
			stream = append(stream, event)
			return nil
		}, collector); err != nil {
			t.Fatal(err)
		}
		if provider.queryShapeCalls != 1 || provider.turnCalls != 2 || containsOperation(stream, ToolCrossStatistics) {
			t.Fatalf("controlled ordinary run entered cross route: query-shape:%d planner:%d stream:%#v", provider.queryShapeCalls, provider.turnCalls, stream)
		}
		assertBoundedQueryShapeTrace(t, collector.events, QueryShapeRouteOrdinary, QueryShapeCorrectionNotNeeded, 3)
	})

	t.Run("correction timeout falls back once", func(t *testing.T) {
		snapshot := crossTestSnapshot()
		reader := &fakeCrossBatchReader{results: []jdserving.CrossStatisticsResult{{
			Total:  2,
			Groups: []jdserving.CrossStatisticsGroup{{Value: "python", Label: "Python", Count: 2}},
		}}}
		ordinary := QueryShapeDecision{ContractVersion: QueryShapeContractVersionV1, SubQueries: []QueryShapeSubQuery{{ID: "ordinary", Kind: QueryShapeOrdinary}}}
		provider := &runnerClassifierProvider{
			tags:             []ServiceTag{ServiceTagTrend},
			queryShapes:      []QueryShapeDecision{ordinary},
			queryShapeErrors: []error{nil, context.DeadlineExceeded},
		}
		runner, err := NewTrendRunner(provider, crossRunnerOptions{options: snapshot.options, reader: reader}, crossRunnerSummary{}, nil)
		if err != nil {
			t.Fatal(err)
		}
		collector := &debugEventCollector{}
		var stream []StreamEvent
		if err := runner.RunDebug(context.Background(), "后台岗位主要用了哪些技术？", func(event StreamEvent) error {
			stream = append(stream, event)
			return nil
		}, collector); err != nil {
			t.Fatal(err)
		}
		if provider.queryShapeCalls != 2 || provider.turnCalls != 0 || len(reader.queries) != 1 || containsOperation(stream, ToolRankTrendValues) {
			t.Fatalf("timeout did not use exactly-once scoped fallback: query-shape:%d planner:%d statistics:%#v stream:%#v", provider.queryShapeCalls, provider.turnCalls, reader.queries, stream)
		}
		assertBoundedQueryShapeTrace(t, collector.events, QueryShapeRouteApplicationFallback, QueryShapeCorrectionTimedOut, 5)
	})
}

func TestTrendRunnerRechecksHighConfidenceQueryShapeOnceThenFallsBack(t *testing.T) {
	ordinary := QueryShapeDecision{ContractVersion: QueryShapeContractVersionV1, SubQueries: []QueryShapeSubQuery{{ID: "ordinary", Kind: QueryShapeOrdinary}}}
	invalid := QueryShapeDecision{ContractVersion: QueryShapeContractVersionV1}
	cross := QueryShapeDecision{ContractVersion: QueryShapeContractVersionV1, SubQueries: []QueryShapeSubQuery{{
		ID: "backend-technologies", Kind: QueryShapeCross,
		Filters:           []QueryShapeFilter{{Dimension: DimensionJobFamily, UserTerm: "后台", Role: QueryShapeInclude}},
		GroupBy:           &QueryShapeGrouping{Dimension: DimensionTechnology, UserTerm: "主要用了哪些技术"},
		Statistic:         QueryShapeCurrentEffectiveJobs,
		Order:             OrderDescending,
		Limit:             8,
		IndependentCurves: true,
	}}}
	for _, test := range []struct {
		name       string
		shapes     []QueryShapeDecision
		errors     []error
		route      QueryShapeRoute
		correction QueryShapeCorrectionStatus
	}{
		{name: "rechecked cross", shapes: []QueryShapeDecision{ordinary, cross}, route: QueryShapeRouteRecheckedAICross, correction: QueryShapeCorrectionAccepted},
		{name: "second ordinary", shapes: []QueryShapeDecision{ordinary, ordinary}, route: QueryShapeRouteApplicationFallback, correction: QueryShapeCorrectionRejected},
		{name: "second invalid", shapes: []QueryShapeDecision{ordinary, invalid}, route: QueryShapeRouteApplicationFallback, correction: QueryShapeCorrectionInvalid},
		{name: "second provider failure", shapes: []QueryShapeDecision{ordinary}, errors: []error{nil, errors.New("provider unavailable")}, route: QueryShapeRouteApplicationFallback, correction: QueryShapeCorrectionFailed},
		{name: "second timeout", shapes: []QueryShapeDecision{ordinary}, errors: []error{nil, context.DeadlineExceeded}, route: QueryShapeRouteApplicationFallback, correction: QueryShapeCorrectionTimedOut},
		{name: "initial invalid", shapes: []QueryShapeDecision{invalid, ordinary}, route: QueryShapeRouteApplicationFallback, correction: QueryShapeCorrectionRejected},
		{name: "initial provider failure", shapes: []QueryShapeDecision{ordinary}, errors: []error{errors.New("provider unavailable"), nil}, route: QueryShapeRouteApplicationFallback, correction: QueryShapeCorrectionRejected},
	} {
		t.Run(test.name, func(t *testing.T) {
			snapshot := crossTestSnapshot()
			reader := &fakeCrossBatchReader{results: []jdserving.CrossStatisticsResult{{
				Total: 7,
				Groups: []jdserving.CrossStatisticsGroup{
					{Value: "python", Label: "Python", Count: 5},
					{Value: "go", Label: "Go", Count: 2},
				},
			}}}
			provider := &runnerClassifierProvider{tags: []ServiceTag{ServiceTagTrend}, queryShapes: test.shapes, queryShapeErrors: test.errors}
			runner, err := NewTrendRunner(provider, crossRunnerOptions{options: snapshot.options, reader: reader}, crossRunnerSummary{}, nil)
			if err != nil {
				t.Fatal(err)
			}
			var events []StreamEvent
			var stats TrendRunStats
			runner.StatsSink = func(value TrendRunStats) { stats = value }
			if err := runner.Run(context.Background(), "后台岗位主要用了哪些技术？", func(event StreamEvent) error {
				events = append(events, event)
				return nil
			}); err != nil {
				t.Fatal(err)
			}
			if provider.queryShapeCalls != 2 || provider.turnCalls != 0 {
				t.Fatalf("query-shape=%d ordinary planner turns=%d", provider.queryShapeCalls, provider.turnCalls)
			}
			if stats.QueryShapeRoute != test.route || stats.QueryShapeCorrectionStatus != test.correction {
				t.Fatalf("query-shape terminal outcome = %#v", stats)
			}
			if len(provider.queryShapeFixes) != 2 || provider.queryShapeFixes[0] != nil || provider.queryShapeFixes[1] == nil {
				t.Fatalf("query-shape corrections = %#v", provider.queryShapeFixes)
			}
			fragments := make(map[string]QueryShapeEvidenceRole)
			for _, evidence := range provider.queryShapeFixes[1].Evidence {
				fragments[evidence.UserTerm] = evidence.Role
			}
			if fragments["后台"] != QueryShapeEvidenceFilter || fragments["主要用了哪些技术"] != QueryShapeEvidenceGroup {
				t.Fatalf("correction evidence = %#v", provider.queryShapeFixes[1])
			}
			if len(reader.queries) != 1 || reader.queries[0].GroupBy != jdserving.TrendDimension(DimensionTechnology) {
				t.Fatalf("fallback did not run scoped statistics: %#v", reader.queries)
			}
			for _, event := range events {
				if event.Type == StreamEventOperation && event.Tool == string(ToolRankTrendValues) {
					t.Fatalf("fallback used a global ranking: %#v", events)
				}
			}
		})
	}
}

func TestTrendRunnerDebugRecordsBoundedQueryShapeRouteWithoutToolOperation(t *testing.T) {
	snapshot := crossTestSnapshot()
	reader := &fakeCrossBatchReader{results: []jdserving.CrossStatisticsResult{{
		Total:  2,
		Groups: []jdserving.CrossStatisticsGroup{{Value: "python", Label: "Python", Count: 2}},
	}}}
	ordinary := QueryShapeDecision{ContractVersion: QueryShapeContractVersionV1, SubQueries: []QueryShapeSubQuery{{ID: "ordinary", Kind: QueryShapeOrdinary}}}
	provider := &runnerQueryShapeUsageProvider{runnerClassifierProvider: &runnerClassifierProvider{tags: []ServiceTag{ServiceTagTrend}, queryShapes: []QueryShapeDecision{ordinary}, queryShapeErrors: []error{nil, context.DeadlineExceeded}}, inputTokens: 17, outputTokens: 5}
	runner, err := NewTrendRunner(provider, crossRunnerOptions{options: snapshot.options, reader: reader}, crossRunnerSummary{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	collector := &debugEventCollector{}
	runner.Debug = collector
	var events []StreamEvent
	comparisonContext, err := WithQueryShapeProfile(context.Background(), "flash-v1")
	if err != nil {
		t.Fatal(err)
	}
	if err := runner.Run(comparisonContext, "后台岗位主要用了哪些技术？", func(event StreamEvent) error {
		events = append(events, event)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	var shapeEvents []DebugTraceEvent
	for _, event := range collector.events {
		if event.Type == DebugEventQueryShape {
			shapeEvents = append(shapeEvents, event)
		}
	}
	if len(shapeEvents) != 5 || shapeEvents[0].Operation != "route_initial" || shapeEvents[0].Status != "requested" || shapeEvents[1].Operation != "route_validation" || shapeEvents[1].Status != "completed" || shapeEvents[2].Operation != "route_correction" || shapeEvents[2].Status != "requested" || shapeEvents[3].Operation != "route_validation" || shapeEvents[3].Status != "failed" || shapeEvents[4].Operation != "terminal" || shapeEvents[4].QueryShapeRoute != QueryShapeRouteApplicationFallback || shapeEvents[4].QueryShapeCorrectionStatus != QueryShapeCorrectionTimedOut {
		t.Fatalf("query-shape debug trace = %#v", shapeEvents)
	}
	if shapeEvents[1].InputTokens != 17 || shapeEvents[1].OutputTokens != 5 || shapeEvents[3].InputTokens != 17 || shapeEvents[3].OutputTokens != 5 {
		t.Fatalf("query-shape debug usage = %#v", shapeEvents)
	}
	for _, event := range events {
		if event.Type == StreamEventOperation && (event.Tool == "decide_query_shape" || event.Tool == "query_shape") {
			t.Fatalf("query shape leaked into user-visible tool operations: %#v", events)
		}
	}
	forbidden := []string{"后台", "主要用了哪些技术", `"backend"`, "SQL", "prompt", "evidence"}
	for _, event := range shapeEvents {
		if event.QueryShapeProfile != "" {
			t.Fatalf("fake provider unexpectedly reported query-shape profile=%q", event.QueryShapeProfile)
		}
		data, err := json.Marshal(event)
		if err != nil {
			t.Fatal(err)
		}
		for _, value := range forbidden {
			if strings.Contains(string(data), value) {
				t.Fatalf("query-shape debug event leaked %q: %s", value, data)
			}
		}
	}
}

func TestTrendRunnerQueryRouteAndCrossScopeDebugKeepsScopeFailureBounded(t *testing.T) {
	snapshot := crossTestSnapshot()
	reader := &fakeCrossBatchReader{}
	provider := &runnerClassifierProvider{
		tags:        []ServiceTag{ServiceTagTrend},
		queryRoutes: []QueryRouteDecision{{ContractVersion: QueryRouteContractVersionV1, Route: QueryRouteCross}},
		crossScopes: []CrossScopeProposal{{
			ContractVersion: CrossScopeContractVersionV1,
			SubQueries: []CrossScopeSubQuery{{
				Filters: []QueryShapeFilter{{Dimension: DimensionJobFamily, UserTerm: "量子", Role: QueryShapeInclude}},
				GroupBy: &QueryShapeGrouping{Dimension: DimensionTechnology, UserTerm: "哪些技术"},
			}},
		}},
	}
	runner, err := NewTrendRunner(provider, crossRunnerOptions{options: snapshot.options, reader: reader}, crossRunnerSummary{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	collector := &debugEventCollector{}
	err = runner.RunDebug(context.Background(), "量子岗位哪些技术最多？", func(StreamEvent) error { return nil }, collector)
	if err == nil {
		t.Fatal("invalid cross scope unexpectedly succeeded")
	}
	var shapeEvents []DebugTraceEvent
	for _, event := range collector.events {
		if event.Type == DebugEventQueryShape {
			shapeEvents = append(shapeEvents, event)
		}
	}
	wantOperations := []string{"route_initial", "route_validation", "scope", "scope_validation", "scope_grounding"}
	if len(shapeEvents) != len(wantOperations) {
		t.Fatalf("debug query-shape events = %#v", shapeEvents)
	}
	for index, operation := range wantOperations {
		if shapeEvents[index].Operation != operation {
			t.Fatalf("debug operation %d=%q want=%q", index, shapeEvents[index].Operation, operation)
		}
	}
	grounding := shapeEvents[len(shapeEvents)-1]
	if grounding.Status != "failed" || grounding.Error == nil || grounding.Error.Code == "" {
		t.Fatalf("scope grounding failure = %#v", grounding)
	}
	for _, event := range shapeEvents {
		data, marshalErr := json.Marshal(event)
		if marshalErr != nil {
			t.Fatal(marshalErr)
		}
		for _, forbidden := range []string{"量子", "哪些技术", "prompt", "sql", "model_response"} {
			if strings.Contains(strings.ToLower(string(data)), strings.ToLower(forbidden)) {
				t.Fatalf("debug event leaked %q: %s", forbidden, data)
			}
		}
	}
}

func TestTrendRunnerKeepsAIQueryShapeSubQueriesIsolated(t *testing.T) {
	snapshot := crossTestSnapshot()
	reader := &fakeCrossBatchReader{results: []jdserving.CrossStatisticsResult{
		{Total: 4, Groups: []jdserving.CrossStatisticsGroup{{Value: "python", Label: "Python", Count: 4}}},
		{Total: 3, Groups: []jdserving.CrossStatisticsGroup{{Value: "go", Label: "Go", Count: 3}}},
	}}
	provider := &runnerClassifierProvider{
		tags: []ServiceTag{ServiceTagTrend},
		queryShapes: []QueryShapeDecision{{
			ContractVersion: QueryShapeContractVersionV1,
			SubQueries: []QueryShapeSubQuery{
				{
					ID: "backend-without-java", Kind: QueryShapeCross,
					Filters: []QueryShapeFilter{
						{Dimension: DimensionJobFamily, UserTerm: "后台", Role: QueryShapeInclude},
						{Dimension: DimensionTechnology, UserTerm: "Java", Role: QueryShapeExclude},
					},
					GroupBy:           &QueryShapeGrouping{Dimension: DimensionTechnology, UserTerm: "技术排名"},
					Statistic:         QueryShapeCurrentEffectiveJobs,
					Order:             OrderDescending,
					Limit:             3,
					IndependentCurves: true,
				},
				{
					ID: "frontend", Kind: QueryShapeCross,
					Filters:           []QueryShapeFilter{{Dimension: DimensionJobFamily, UserTerm: "前端", Role: QueryShapeInclude}},
					GroupBy:           &QueryShapeGrouping{Dimension: DimensionTechnology, UserTerm: "技术排名"},
					Statistic:         QueryShapeCurrentEffectiveJobs,
					Order:             OrderDescending,
					Limit:             5,
					IndependentCurves: true,
				},
			},
		}},
	}
	runner, err := NewTrendRunner(provider, crossRunnerOptions{options: snapshot.options, reader: reader}, crossRunnerSummary{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := runner.Run(context.Background(), "后台岗位排除 Java 后技术排名前3有哪些？前端岗位技术排名前5有哪些？", func(StreamEvent) error { return nil }); err != nil {
		t.Fatal(err)
	}
	if provider.turnCalls != 0 || len(reader.queries) != 2 {
		t.Fatalf("planner turns=%d statistics=%#v", provider.turnCalls, reader.queries)
	}
	first, second := reader.queries[0], reader.queries[1]
	if first.GroupBy != jdserving.TrendDimension(DimensionTechnology) || len(first.Conditions) != 1 || first.Conditions[0].Dimension != jdserving.TrendDimension(DimensionJobFamily) || first.Conditions[0].Values[0] != "backend" || len(first.Exclusions) != 1 || first.Exclusions[0].Dimension != jdserving.TrendDimension(DimensionTechnology) || first.Exclusions[0].Values[0] != "java" {
		t.Fatalf("first sub-query leaked or changed scope: %#v", first)
	}
	if second.GroupBy != jdserving.TrendDimension(DimensionTechnology) || len(second.Conditions) != 1 || second.Conditions[0].Dimension != jdserving.TrendDimension(DimensionJobFamily) || second.Conditions[0].Values[0] != "frontend" || len(second.Exclusions) != 0 {
		t.Fatalf("second sub-query leaked or changed scope: %#v", second)
	}
}

func TestTrendRunnerDoesNotBroadenUnresolvedAIQueryShape(t *testing.T) {
	snapshot := crossTestSnapshot()
	reader := &fakeCrossBatchReader{}
	provider := &runnerClassifierProvider{
		tags: []ServiceTag{ServiceTagTrend},
		queryShapes: []QueryShapeDecision{{
			ContractVersion: QueryShapeContractVersionV1,
			SubQueries: []QueryShapeSubQuery{{
				ID: "unknown-family", Kind: QueryShapeCross,
				Filters:           []QueryShapeFilter{{Dimension: DimensionJobFamily, UserTerm: "量子", Role: QueryShapeInclude}},
				GroupBy:           &QueryShapeGrouping{Dimension: DimensionTechnology, UserTerm: "哪些技术"},
				Statistic:         QueryShapeCurrentEffectiveJobs,
				Order:             OrderDescending,
				Limit:             8,
				IndependentCurves: true,
			}},
		}},
	}
	runner, err := NewTrendRunner(provider, crossRunnerOptions{options: snapshot.options, reader: reader}, crossRunnerSummary{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	err = runner.Run(context.Background(), "量子岗位哪些技术最多？", func(StreamEvent) error { return nil })
	if err == nil || provider.turnCalls != 0 || len(reader.queries) != 0 {
		t.Fatalf("unresolved query shape broadened or reached a reader: err=%v planner=%d queries=%#v", err, provider.turnCalls, reader.queries)
	}
}

type runnerExplanationProvider struct {
	intent  Intent
	context DraftExplanationContext
}

type runnerStreamingProvider struct {
	intent Intent
}

type runnerStoppingProvider struct {
	intent Intent
}

type runnerLongReplyProvider struct{ intent Intent }

func (provider runnerLongReplyProvider) AnalyzeIntent(context.Context, string, *ContractError) ([]byte, error) {
	return json.Marshal(provider.intent)
}

func (runnerLongReplyProvider) StreamAssistantMessage(_ context.Context, _ AssistantReplyContext, emit func(string) error) (int, int, error) {
	return 0, 0, emit(strings.Repeat("中", MaxReplyRunes+1))
}

func (provider runnerStoppingProvider) AnalyzeIntent(context.Context, string, *ContractError) ([]byte, error) {
	return json.Marshal(provider.intent)
}

func (runnerStoppingProvider) StreamAssistantMessage(_ context.Context, _ AssistantReplyContext, emit func(string) error) (int, int, error) {
	if err := emit("已开始说明"); err != nil {
		return 0, 0, err
	}
	return 0, 0, context.Canceled
}

func (provider runnerStreamingProvider) AnalyzeIntent(context.Context, string, *ContractError) ([]byte, error) {
	return json.Marshal(provider.intent)
}

func (runnerStreamingProvider) StreamAssistantMessage(_ context.Context, _ AssistantReplyContext, emit func(string) error) (int, int, error) {
	if err := emit("第一段说明"); err != nil {
		return 3, 5, err
	}
	if err := emit("第二段指导"); err != nil {
		return 3, 5, err
	}
	return 3, 5, nil
}

func TestTrendRunnerEmitsDraftBeforeStreamingAssistantMessage(t *testing.T) {
	options := jdserving.FilterOptionsResponse{Projects: []jdserving.FilterOption{{Value: "game.genshin-impact", Label: "原神"}}}
	intent := Intent{ContractVersion: ContractVersionV1, SubQueries: []SubQuery{{ID: "projects", Dimension: DimensionProject, Expressions: []string{"*"}, Ranking: RankingIntent{Metric: MetricAverageDailyActiveJobs, Order: OrderDescending, Limit: 1}}}, TimeRange: TimeRange{Kind: RangeMonth}, Output: OutputIntent{SeriesMetric: SeriesMetricDailyActiveJobs, ChartType: ChartTypeLine}}
	runner, err := NewTrendRunner(runnerStreamingProvider{intent: intent}, runnerOptionsReader{options: options}, runnerProjectSummaryReader{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	var events []StreamEvent
	if err := runner.Run(context.Background(), "哪些项目岗位最多？", func(event StreamEvent) error {
		events = append(events, event)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	draftIndex, assistantIndex, doneIndex := -1, -1, -1
	for index, event := range events {
		if event.Type == StreamEventDraft && draftIndex < 0 {
			draftIndex = index
		}
		if event.Type == StreamEventAssistant && assistantIndex < 0 {
			assistantIndex = index
		}
		if event.Type == StreamEventDone {
			doneIndex = index
		}
	}
	if draftIndex < 0 || assistantIndex <= draftIndex || doneIndex <= assistantIndex {
		t.Fatalf("event order = %#v", events)
	}
}

func TestTrendRunnerPreservesDraftWhenAssistantStreamStops(t *testing.T) {
	options := jdserving.FilterOptionsResponse{Projects: []jdserving.FilterOption{{Value: "game.genshin-impact", Label: "原神"}}}
	intent := Intent{ContractVersion: ContractVersionV1, SubQueries: []SubQuery{{ID: "projects", Dimension: DimensionProject, Expressions: []string{"*"}, Ranking: RankingIntent{Metric: MetricAverageDailyActiveJobs, Order: OrderDescending, Limit: 1}}}, TimeRange: TimeRange{Kind: RangeMonth}, Output: OutputIntent{SeriesMetric: SeriesMetricDailyActiveJobs, ChartType: ChartTypeLine}}
	runner, err := NewTrendRunner(runnerStoppingProvider{intent: intent}, runnerOptionsReader{options: options}, runnerProjectSummaryReader{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	var events []StreamEvent
	if err := runner.Run(context.Background(), "哪些项目岗位最多？", func(event StreamEvent) error {
		events = append(events, event)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	var stoppedDraft bool
	var terminal StreamStatus
	for _, event := range events {
		if event.Type == StreamEventDraft && event.Status == StreamStopped && event.Draft != nil && len(event.Draft.Curves) > 0 {
			stoppedDraft = true
		}
		if event.Type == StreamEventDone {
			terminal = event.Status
		}
	}
	if !stoppedDraft || terminal != StreamStopped {
		t.Fatalf("stop events = %#v", events)
	}
}

func TestTrendRunnerRecordsReplyQualityWarningWithoutRollingBackDraft(t *testing.T) {
	options := jdserving.FilterOptionsResponse{Projects: []jdserving.FilterOption{{Value: "game.genshin-impact", Label: "原神"}}}
	intent := Intent{ContractVersion: ContractVersionV1, SubQueries: []SubQuery{{ID: "projects", Dimension: DimensionProject, Expressions: []string{"*"}, Ranking: RankingIntent{Metric: MetricAverageDailyActiveJobs, Order: OrderDescending, Limit: 1}}}, TimeRange: TimeRange{Kind: RangeMonth}, Output: OutputIntent{SeriesMetric: SeriesMetricDailyActiveJobs, ChartType: ChartTypeLine}}
	runner, err := NewTrendRunner(runnerLongReplyProvider{intent: intent}, runnerOptionsReader{options: options}, runnerProjectSummaryReader{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	var draft *Draft
	var stats TrendRunStats
	runner.StatsSink = func(value TrendRunStats) { stats = value }
	if err := runner.Run(context.Background(), "哪些项目岗位最多？", func(event StreamEvent) error {
		if event.Type == StreamEventDraft && event.Draft != nil {
			draft = event.Draft
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if draft == nil || draft.Status != DraftComplete || len(stats.ReplyQualityWarnings) != 1 || stats.ReplyQualityWarnings[0] != "too_long" {
		t.Fatalf("draft=%#v stats=%#v", draft, stats)
	}
}

func (provider *runnerExplanationProvider) AnalyzeIntent(context.Context, string, *ContractError) ([]byte, error) {
	return json.Marshal(provider.intent)
}

func (provider *runnerExplanationProvider) ExplainDraftUsage(_ context.Context, _ string, explanationContext DraftExplanationContext) (string, int, int, error) {
	provider.context = explanationContext
	return "模型说明：按岗位数量整理候选。", 7, 11, nil
}

func TestTrendRunnerUsesServingValuesAndRanksDraft(t *testing.T) {
	options := jdserving.FilterOptionsResponse{TechnologyKeywords: []jdserving.TechnologyKeywordFilterOption{
		{Category: jdserving.FilterOption{Value: "databases-and-storage", Label: "数据库与存储"}, Value: "redis", Label: "Redis"},
		{Category: jdserving.FilterOption{Value: "databases-and-storage", Label: "数据库与存储"}, Value: "mysql", Label: "MySQL"},
		{Category: jdserving.FilterOption{Value: "databases-and-storage", Label: "数据库与存储"}, Value: "postgresql", Label: "PostgreSQL"},
	}}
	intent := Intent{
		ContractVersion: ContractVersionV1,
		SubQueries: []SubQuery{{
			ID: "databases", Dimension: DimensionTechnology, Expressions: []string{"哪些数据库"},
			Ranking: RankingIntent{Metric: MetricAverageDailyActiveJobs, Order: OrderDescending, Limit: MaxCurves},
		}},
		TimeRange: TimeRange{Kind: RangeMonth},
		Output:    OutputIntent{SeriesMetric: SeriesMetricDailyActiveJobs, ChartType: ChartTypeLine},
	}
	runner, err := NewTrendRunner(runnerIntentProvider{intent: intent}, runnerOptionsReader{options: options}, runnerSummaryReader{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	var events []StreamEvent
	if err := runner.Run(context.Background(), "哪些数据库正在被使用？", func(event StreamEvent) error {
		events = append(events, event)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	var draft *Draft
	for _, event := range events {
		if event.Type == StreamEventDraft {
			draft = event.Draft
		}
	}
	if draft == nil || len(draft.Curves) != 3 {
		t.Fatalf("draft = %#v", draft)
	}
	if got := draft.Curves[0].Label; got != "Redis" {
		t.Fatalf("first curve = %q, want Redis", got)
	}
	if got := draft.Curves[1].Label; got != "MySQL" {
		t.Fatalf("second curve = %q, want MySQL", got)
	}
	if draft.Curves[0].Condition.Value == "" || draft.Curves[0].MatchStatus != MatchExpansion {
		t.Fatalf("curve identity = %#v", draft.Curves[0])
	}
	last := events[len(events)-1]
	if last.Type != StreamEventDone || last.Status != StreamSuccess {
		t.Fatalf("last event = %#v", last)
	}
}

func TestTrendRunnerEmitsModelExplanationAfterToolResults(t *testing.T) {
	options := jdserving.FilterOptionsResponse{TechnologyKeywords: []jdserving.TechnologyKeywordFilterOption{
		{Category: jdserving.FilterOption{Value: "databases-and-storage", Label: "数据库与存储"}, Value: "redis", Label: "Redis"},
	}}
	intent := Intent{
		ContractVersion: ContractVersionV1,
		SubQueries: []SubQuery{{
			ID: "database", Dimension: DimensionTechnology, Expressions: []string{"Redis"},
			Ranking: RankingIntent{Metric: MetricAverageDailyActiveJobs, Order: OrderDescending, Limit: MaxCurves},
		}},
		TimeRange: TimeRange{Kind: RangeMonth},
		Output:    OutputIntent{SeriesMetric: SeriesMetricDailyActiveJobs, ChartType: ChartTypeLine},
	}
	provider := &runnerExplanationProvider{intent: intent}
	runner, err := NewTrendRunner(provider, runnerOptionsReader{options: options}, runnerSummaryReader{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	events := make([]StreamEvent, 0)
	if err := runner.Run(context.Background(), "哪些数据库正在被使用？", func(event StreamEvent) error {
		events = append(events, event)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	runningIndex, completedIndex, draftIndex := -1, -1, -1
	var draft *Draft
	for index, event := range events {
		if event.Type == StreamEventOperation && event.Tool == string(ToolExplainDraft) && event.Status == StreamRunning {
			runningIndex = index
		}
		if event.Type == StreamEventOperation && event.Tool == string(ToolExplainDraft) && event.Status == StreamCompleted {
			completedIndex = index
		}
		if event.Type == StreamEventDraft {
			draftIndex = index
			draft = event.Draft
		}
	}
	if runningIndex < 0 || completedIndex <= runningIndex || draftIndex <= completedIndex || draft == nil || draft.Explanation != "模型说明：按岗位数量整理候选。" {
		t.Fatalf("events=%#v draft=%#v", events, draft)
	}
	if len(provider.context.Candidates) != 1 || provider.context.Metric != MetricAverageDailyActiveJobs {
		t.Fatalf("explanation context=%#v", provider.context)
	}
}

func TestTrendRunnerLimitsProgrammingLanguageCategory(t *testing.T) {
	options := jdserving.FilterOptionsResponse{TechnologyKeywords: []jdserving.TechnologyKeywordFilterOption{
		{Category: jdserving.FilterOption{Value: "programming-languages", Label: "编程语言"}, Value: "cpp", Label: "C++"},
		{Category: jdserving.FilterOption{Value: "programming-languages", Label: "编程语言"}, Value: "python", Label: "Python"},
		{Category: jdserving.FilterOption{Value: "game-engines", Label: "游戏引擎"}, Value: "unreal-engine", Label: "Unreal Engine"},
	}}
	intent := Intent{
		ContractVersion: ContractVersionV1,
		SubQueries: []SubQuery{{
			ID: "languages", Dimension: DimensionTechnology, Expressions: []string{"*"},
			Ranking: RankingIntent{Metric: MetricAverageDailyActiveJobs, Order: OrderDescending, Limit: MaxCurves},
		}},
		TimeRange: TimeRange{Kind: RangeAll},
		Output:    OutputIntent{SeriesMetric: SeriesMetricDailyActiveJobs, ChartType: ChartTypeLine},
	}
	runner, err := NewTrendRunner(runnerIntentProvider{intent: intent}, runnerOptionsReader{options: options}, languageSummaryReader{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	var draft *Draft
	if err := runner.Run(context.Background(), "使用最多的编程语言是什么", func(event StreamEvent) error {
		if event.Type == StreamEventDraft {
			draft = event.Draft
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if draft == nil || len(draft.Curves) != 2 {
		t.Fatalf("draft = %#v, want two programming-language curves", draft)
	}
	for _, curve := range draft.Curves {
		if curve.Condition.Value != "cpp" && curve.Condition.Value != "python" {
			t.Fatalf("non-language curve returned: %#v", curve)
		}
	}
}

func TestTrendRunnerResolvesUnlistedCategoryFromServingCatalog(t *testing.T) {
	options := jdserving.FilterOptionsResponse{TechnologyKeywords: []jdserving.TechnologyKeywordFilterOption{
		{Category: jdserving.FilterOption{Value: "container-orchestration", Label: "容器编排"}, Value: "kubernetes", Label: "Kubernetes"},
		{Category: jdserving.FilterOption{Value: "container-orchestration", Label: "容器编排"}, Value: "docker-swarm", Label: "Docker Swarm"},
		{Category: jdserving.FilterOption{Value: "databases-and-storage", Label: "数据库与存储"}, Value: "mysql", Label: "MySQL"},
	}}
	intent := Intent{
		ContractVersion: ContractVersionV1,
		SubQueries: []SubQuery{{
			ID: "containers", Dimension: DimensionTechnology, Expressions: []string{"*"},
			Ranking: RankingIntent{Metric: MetricAverageDailyActiveJobs, Order: OrderDescending, Limit: MaxCurves},
		}},
		TimeRange: TimeRange{Kind: RangeMonth},
		Output:    OutputIntent{SeriesMetric: SeriesMetricDailyActiveJobs, ChartType: ChartTypeLine},
	}
	runner, err := NewTrendRunner(runnerIntentProvider{intent: intent}, runnerOptionsReader{options: options}, runnerSummaryReader{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	var draft *Draft
	if err := runner.Run(context.Background(), "哪些容器编排技术的岗位最多？", func(event StreamEvent) error {
		if event.Type == StreamEventDraft {
			draft = event.Draft
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if draft == nil || len(draft.Curves) != 2 {
		t.Fatalf("draft = %#v", draft)
	}
	for _, curve := range draft.Curves {
		if curve.Condition.Value == "mysql" {
			t.Fatalf("adjacent category leaked into draft: %#v", draft.Curves)
		}
	}
}

func TestTrendRunnerUsesAllProjectsForEmptyExpression(t *testing.T) {
	options := jdserving.FilterOptionsResponse{Projects: []jdserving.FilterOption{
		{Value: "alpha", Label: "Alpha"},
		{Value: "beta", Label: "Beta"},
		{Value: "gamma", Label: "Gamma"},
	}}
	intent := Intent{
		ContractVersion: ContractVersionV1,
		SubQueries: []SubQuery{{
			ID: "projects", Dimension: DimensionProject, Expressions: []string{""},
			Ranking: RankingIntent{Metric: MetricAverageDailyActiveJobs, Order: OrderDescending, Limit: MaxCurves},
		}},
		TimeRange: TimeRange{Kind: RangeMonth},
		Output:    OutputIntent{SeriesMetric: SeriesMetricDailyActiveJobs, ChartType: ChartTypeLine},
	}
	runner, err := NewTrendRunner(runnerIntentProvider{intent: intent}, runnerOptionsReader{options: options}, runnerProjectSummaryReader{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	var events []StreamEvent
	if err := runner.Run(context.Background(), "哪些项目的岗位最多？", func(event StreamEvent) error {
		events = append(events, event)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	var draft *Draft
	for _, event := range events {
		if event.Type == StreamEventDraft {
			draft = event.Draft
		}
		if event.Type == StreamEventOperation && event.Tool == string(ToolRankValues) && strings.Contains(string(event.Params), `"expression":""`) {
			t.Fatalf("empty rank operation emitted: %#v", event)
		}
	}
	if draft == nil || len(draft.Curves) != 3 || draft.Curves[0].Condition.Value != "alpha" || draft.Curves[1].Condition.Value != "beta" || draft.Curves[2].Condition.Value != "gamma" {
		t.Fatalf("draft = %#v", draft)
	}
}

func TestTrendRunnerKeepsSuccessfulCurvesWhenBatchItemFails(t *testing.T) {
	options := jdserving.FilterOptionsResponse{Projects: []jdserving.FilterOption{
		{Value: "good", Label: "Good"},
		{Value: "bad", Label: "Bad"},
	}}
	intent := Intent{
		ContractVersion: ContractVersionV1,
		SubQueries: []SubQuery{{
			ID: "projects", Dimension: DimensionProject, Expressions: []string{"*"},
			Ranking: RankingIntent{Metric: MetricAverageDailyActiveJobs, Order: OrderDescending, Limit: MaxCurves},
		}},
		TimeRange: TimeRange{Kind: RangeAll},
		Output:    OutputIntent{SeriesMetric: SeriesMetricDailyActiveJobs, ChartType: ChartTypeLine},
	}
	runner, err := NewTrendRunner(runnerIntentProvider{intent: intent}, runnerOptionsReader{options: options}, partialBatchSummaryReader{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	var draft *Draft
	var terminal StreamStatus
	if err := runner.Run(context.Background(), "哪些项目的岗位最多？", func(event StreamEvent) error {
		if event.Type == StreamEventDraft {
			draft = event.Draft
		}
		if event.Type == StreamEventDone {
			terminal = event.Status
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if draft == nil || len(draft.Curves) != 1 || draft.Curves[0].Condition.Value != "good" || draft.Status != DraftPartial || terminal != StreamPartial {
		t.Fatalf("draft=%#v terminal=%s", draft, terminal)
	}
}

func TestTrendRunnerRejectsConflictingTimeRanges(t *testing.T) {
	intent := Intent{ContractVersion: ContractVersionV1, SubQueries: []SubQuery{{ID: "projects", Dimension: DimensionProject, Expressions: []string{"*"}, Ranking: RankingIntent{Metric: MetricAverageDailyActiveJobs, Order: OrderDescending, Limit: 1}}}, TimeRange: TimeRange{Kind: RangeMonth}, Output: OutputIntent{SeriesMetric: SeriesMetricDailyActiveJobs, ChartType: ChartTypeLine}}
	runner, err := NewTrendRunner(runnerIntentProvider{intent: intent}, runnerOptionsReader{options: jdserving.FilterOptionsResponse{Projects: []jdserving.FilterOption{{Value: "alpha", Label: "Alpha"}}}}, runnerProjectSummaryReader{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	err = runner.Run(context.Background(), "本月和去年哪个项目岗位更多？", func(StreamEvent) error { return nil })
	contractErr, ok := err.(*ContractError)
	if !ok || contractErr.Code != ErrorInvalidCombination || contractErr.Field != "time_range" {
		t.Fatalf("conflicting range error = %#v", err)
	}
}

func TestTrendRunnerMarksUnsupportedMetricAndChartFallbacksPartial(t *testing.T) {
	options := jdserving.FilterOptionsResponse{Projects: []jdserving.FilterOption{{Value: "alpha", Label: "Alpha"}}}
	intent := Intent{ContractVersion: ContractVersionV1, SubQueries: []SubQuery{{ID: "projects", Dimension: DimensionProject, Expressions: []string{"*"}, Ranking: RankingIntent{Metric: MetricAverageDailyActiveJobs, Order: OrderDescending, Limit: 1}}}, TimeRange: TimeRange{Kind: RangeMonth}, Output: OutputIntent{SeriesMetric: SeriesMetricDailyActiveJobs, ChartType: ChartTypeLine}}
	for _, query := range []string{"哪些项目的岗位占比最高？", "用柱状图展示岗位最多的项目"} {
		runner, err := NewTrendRunner(runnerIntentProvider{intent: intent}, runnerOptionsReader{options: options}, runnerProjectSummaryReader{}, nil)
		if err != nil {
			t.Fatal(err)
		}
		var draft *Draft
		if err := runner.Run(context.Background(), query, func(event StreamEvent) error {
			if event.Type == StreamEventDraft {
				draft = event.Draft
			}
			return nil
		}); err != nil {
			t.Fatal(err)
		}
		if draft == nil || draft.Status != DraftPartial || len(draft.Warnings) == 0 {
			t.Fatalf("fallback query %q draft = %#v", query, draft)
		}
	}
}

func TestAppendAuditOperationCapturesTerminalFailure(t *testing.T) {
	operations := appendAuditOperation(nil, StreamEvent{Type: StreamEventOperation, Status: StreamRunning, Tool: string(ToolRankValues)})
	operations = appendAuditOperation(operations, StreamEvent{
		Type:   StreamEventOperation,
		Status: StreamFailed,
		Tool:   string(ToolRankValues),
		Error:  &SafeError{Code: ErrorBackendFailure, Message: "safe failure"},
	})
	if len(operations) != 1 || operations[0].Status != StreamFailed || operations[0].SafeErrorCode == nil || *operations[0].SafeErrorCode != string(ErrorBackendFailure) {
		t.Fatalf("operations = %#v", operations)
	}
	if operations[0].EndedAt.IsZero() {
		t.Fatal("terminal operation has no end time")
	}
}

func TestAppendAuditOperationIgnoresModelProgress(t *testing.T) {
	operations := appendAuditOperation(nil, StreamEvent{Type: StreamEventOperation, Status: StreamRunning, Tool: string(ToolAnalyzeIntent)})
	operations = appendAuditOperation(operations, StreamEvent{Type: StreamEventOperation, Status: StreamCompleted, Tool: string(ToolAnalyzeIntent)})
	if len(operations) != 0 {
		t.Fatalf("model progress operations = %#v", operations)
	}
}

func TestQwenIntentProviderDecodesStructuredResponseWithoutLeakingProviderBody(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.Header.Get("Authorization") != "Bearer test-key" {
			t.Fatalf("authorization header missing")
		}
		var body map[string]any
		if err := json.NewDecoder(request.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		if body["model"] != "qwen-plus" {
			t.Fatalf("model = %#v", body["model"])
		}
		if body["max_tokens"] != float64(1200) {
			t.Fatalf("max_tokens = %#v", body["max_tokens"])
		}
		messages, ok := body["messages"].([]any)
		prompt := ""
		if ok && len(messages) > 0 {
			prompt = messages[0].(map[string]any)["content"].(string)
		}
		if !ok || len(messages) == 0 || !strings.Contains(prompt, "将用户趋势问题转换") || !strings.Contains(prompt, DimensionSemanticsV1()) || !strings.Contains(prompt, "[\"*\"]") {
			t.Fatalf("intent prompt did not separate expressions from metrics: %#v", body["messages"])
		}
		writer.Header().Set("Content-Type", "application/json")
		response := map[string]any{
			"choices": []any{map[string]any{"message": map[string]string{"content": `{"contract_version":"ai-trend-draft-v1","sub_queries":[],"time_range":{"kind":"month"},"output":{"series_metric":"daily_active_jobs","chart_type":"line"}}`}}},
			"usage":   map[string]int{"prompt_tokens": 17, "completion_tokens": 23, "total_tokens": 40},
		}
		_ = json.NewEncoder(writer).Encode(response)
	}))
	defer server.Close()
	provider := testQwenIntentProvider(t, server)
	content, err := provider.AnalyzeIntent(context.Background(), "哪些数据库", nil)
	if err != nil {
		t.Fatalf("AnalyzeIntent() error = %v", err)
	}
	if !strings.Contains(string(content), ContractVersionV1) || strings.Contains(string(content), "test-key") {
		t.Fatalf("unexpected provider content: %s", content)
	}
	_, inputTokens, outputTokens, err := provider.AnalyzeIntentUsage(context.Background(), "哪些数据库", nil)
	if err != nil || inputTokens != 17 || outputTokens != 23 {
		t.Fatalf("usage = %d/%d err=%v", inputTokens, outputTokens, err)
	}
}

func TestQwenIntentProviderGeneratesBoundedDraftExplanation(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		var body map[string]any
		if err := json.NewDecoder(request.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		if body["max_tokens"] != float64(200) {
			t.Fatalf("max_tokens = %#v", body["max_tokens"])
		}
		messages, ok := body["messages"].([]any)
		prompt := ""
		if ok && len(messages) > 0 {
			prompt = messages[0].(map[string]any)["content"].(string)
		}
		if !ok || len(messages) == 0 || !strings.Contains(prompt, "简体中文") || !strings.Contains(prompt, "80") {
			t.Fatalf("explanation prompt is not Chinese: %#v", body["messages"])
		}
		writer.Header().Set("Content-Type", "application/json")
		response := map[string]any{
			"choices": []any{map[string]any{"message": map[string]string{"content": `{"explanation":"按平均岗位数排序，优先展示岗位最多的项目。"}`}}},
			"usage":   map[string]int{"prompt_tokens": 31, "completion_tokens": 14, "total_tokens": 45},
		}
		_ = json.NewEncoder(writer).Encode(response)
	}))
	defer server.Close()
	provider := testQwenIntentProvider(t, server)
	explanation, inputTokens, outputTokens, err := provider.ExplainDraftUsage(context.Background(), "哪些项目的岗位最多？", DraftExplanationContext{
		Dimension: DimensionProject,
		Metric:    MetricAverageDailyActiveJobs,
		Order:     OrderDescending,
		Candidates: []DraftExplanationCandidate{{
			Label: "原神", MatchStatus: MatchExpansion,
		}},
	})
	if err != nil || explanation == "" || inputTokens != 31 || outputTokens != 14 {
		t.Fatalf("explanation=%q usage=%d/%d err=%v", explanation, inputTokens, outputTokens, err)
	}
}
