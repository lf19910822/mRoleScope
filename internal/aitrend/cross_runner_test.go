package aitrend

import (
	"context"
	"errors"
	"strings"
	"testing"

	"mrolescope/internal/jdserving"
)

type crossRunnerOptions struct {
	options jdserving.FilterOptionsResponse
	reader  *fakeCrossBatchReader
}

func (options crossRunnerOptions) ListFilterOptions(context.Context) (jdserving.FilterOptionsResponse, error) {
	return options.options, nil
}

func (options crossRunnerOptions) ReadCrossStatisticsBatch(ctx context.Context, queries []jdserving.CrossStatisticsQuery) ([]jdserving.CrossStatisticsResult, error) {
	return options.reader.ReadCrossStatisticsBatch(ctx, queries)
}

type crossRunnerSummary struct{}

func (crossRunnerSummary) ReadTrendSummary(_ context.Context, query jdserving.TrendQuery) (jdserving.TrendSummary, error) {
	count := 3
	return jdserving.TrendSummary{Curve: jdserving.TrendCurve{Dimension: query.Condition.Dimension, Value: query.Condition.Value, Label: query.Condition.Value, IncludeSecondary: query.Condition.IncludeSecondary}, PeriodEndActiveJobs: &count, ValidObservationDays: 1}, nil
}

// crossRunnerMustNotPlanProvider proves that a cross request never delegates
// either cross-statistics parameters or ranking candidates to the model.
type crossRunnerMustNotPlanProvider struct{ calls int }

func (provider *crossRunnerMustNotPlanProvider) AnalyzeIntent(context.Context, string, *ContractError) ([]byte, error) {
	provider.calls++
	return nil, errors.New("cross request must not ask the model to plan")
}

func (provider *crossRunnerMustNotPlanProvider) PlanTrendTools(context.Context, string, *ContractError, []ToolConversation) (ToolPlanningTurn, error) {
	provider.calls++
	return ToolPlanningTurn{}, errors.New("cross request must not ask the model to plan")
}

func (provider *crossRunnerMustNotPlanProvider) FinalizeAgent(context.Context, string, *ContractError, []ToolConversation) (FinalAgentTurn, error) {
	provider.calls++
	return FinalAgentTurn{}, errors.New("cross request must not ask the model to finalize")
}

func TestCrossRunnerBuildsApplicationPlanForAdjacentFamilyRanking(t *testing.T) {
	snapshot := crossTestSnapshot()
	reader := &fakeCrossBatchReader{results: []jdserving.CrossStatisticsResult{
		{Total: 9},
		{Total: 9, Groups: []jdserving.CrossStatisticsGroup{{Value: "backend", Label: "后端", Count: 5}, {Value: "frontend", Label: "前端", Count: 3}}},
	}}
	provider := &crossRunnerMustNotPlanProvider{}
	runner, err := NewTrendRunner(provider, crossRunnerOptions{options: snapshot.options, reader: reader}, crossRunnerSummary{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	query := "目前正式岗位中，上海的 Java 岗位有多少个？按主、副岗位族合并统计，数量最多的前 8 个岗位族分别是什么？同时绘制“上海”“Java”和排名前 3 个岗位族的趋势图，并说明这些曲线是否表示上述交集。"
	var events []StreamEvent
	if err := runner.Run(context.Background(), query, func(event StreamEvent) error {
		events = append(events, event)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if provider.calls != 0 {
		t.Fatalf("cross request delegated to model %d times", provider.calls)
	}
	if len(reader.queries) != 2 {
		t.Fatalf("statistics query count = %d, want count plus family rank: %#v", len(reader.queries), reader.queries)
	}
	for index, statsQuery := range reader.queries {
		if len(statsQuery.Conditions) != 2 || statsQuery.Conditions[0].Dimension != jdserving.TrendDimension(DimensionTechnology) || statsQuery.Conditions[1].Dimension != jdserving.TrendDimension(DimensionLocation) {
			t.Fatalf("query %d lost formal Shanghai + Java scope: %#v", index, statsQuery)
		}
	}
	if reader.queries[1].GroupBy != jdserving.TrendDimension(DimensionJobFamily) || reader.queries[1].PrimaryFamilyOnly {
		t.Fatalf("family ranking did not preserve default main/secondary scope: %#v", reader.queries[1])
	}
	var reply string
	var draft *Draft
	for _, event := range events {
		if event.Type == StreamEventAssistant {
			reply += event.Delta
		}
		if event.Type == StreamEventDraft {
			draft = event.Draft
		}
	}
	if !strings.Contains(reply, "9 个岗位") || !strings.Contains(reply, "岗位族排名") || !strings.Contains(reply, "不表示交集或并集") {
		t.Fatalf("unsafe or incomplete cross reply: %q", reply)
	}
	if draft == nil || len(draft.Curves) != 4 {
		t.Fatalf("expected Shanghai, Java, and verified family curves: %#v", draft)
	}
	curves := make(map[string]DraftCurve, len(draft.Curves))
	for _, curve := range draft.Curves {
		curves[string(curve.Condition.Dimension)+":"+curve.Condition.Value] = curve
	}
	for _, value := range []string{"location:上海", "technology:java", "job_family:backend", "job_family:frontend"} {
		if _, ok := curves[value]; !ok {
			t.Fatalf("missing verified curve %q: %#v", value, draft.Curves)
		}
	}
	if !curves["job_family:backend"].Condition.IncludeSecondary || !curves["job_family:frontend"].Condition.IncludeSecondary {
		t.Fatalf("ranked family curves did not keep main/secondary setting: %#v", draft.Curves)
	}
}

// A confirmed technology category is a set of formal values, not a request to
// choose one arbitrary representative. The independent chart remains
// single-dimension, but it must include every category value that fits within
// the ordinary curve limit.
func TestCrossRunnerExpandsVerifiedTechnologyCategoryIntoCurves(t *testing.T) {
	snapshot := crossTestSnapshot()
	reader := &fakeCrossBatchReader{results: []jdserving.CrossStatisticsResult{{Total: 3}}}
	provider := &crossRunnerMustNotPlanProvider{}
	runner, err := NewTrendRunner(provider, crossRunnerOptions{options: snapshot.options, reader: reader}, crossRunnerSummary{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	var draft *Draft
	if err := runner.Run(context.Background(), "游戏引擎的后端岗位有多少", func(event StreamEvent) error {
		if event.Type == StreamEventDraft {
			draft = event.Draft
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if provider.calls != 0 {
		t.Fatalf("cross request delegated to model %d times", provider.calls)
	}
	if len(reader.queries) != 1 {
		t.Fatalf("statistics query count = %d, want one: %#v", len(reader.queries), reader.queries)
	}
	if draft == nil {
		t.Fatal("expected a validated draft")
	}
	curves := make(map[string]bool, len(draft.Curves))
	for _, curve := range draft.Curves {
		curves[string(curve.Condition.Dimension)+":"+curve.Condition.Value] = true
	}
	for _, key := range []string{"technology:unity", "technology:unreal", "job_family:backend"} {
		if !curves[key] {
			t.Fatalf("missing category or direct-condition curve %q: %#v", key, draft.Curves)
		}
	}
}

// Excluding a formal value from a cross-statistics condition must also exclude
// it from the independent category curves. Otherwise the final guard correctly
// blocks the whole draft, even though the statistics result itself is valid.
func TestCrossRunnerRetainsCategoryExclusionsInIndependentCurves(t *testing.T) {
	snapshot := crossTestSnapshot()
	reader := &fakeCrossBatchReader{results: []jdserving.CrossStatisticsResult{{Total: 1}}}
	provider := &crossRunnerMustNotPlanProvider{}
	runner, err := NewTrendRunner(provider, crossRunnerOptions{options: snapshot.options, reader: reader}, crossRunnerSummary{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	var draft *Draft
	if err := runner.Run(context.Background(), "游戏引擎的后端岗位排除 Unity 有多少", func(event StreamEvent) error {
		if event.Type == StreamEventDraft {
			draft = event.Draft
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if provider.calls != 0 {
		t.Fatalf("cross request delegated to model %d times", provider.calls)
	}
	if draft == nil {
		t.Fatal("valid exclusion should still produce a draft")
	}
	curves := make(map[string]bool, len(draft.Curves))
	for _, curve := range draft.Curves {
		curves[string(curve.Condition.Dimension)+":"+curve.Condition.Value] = true
	}
	for _, key := range []string{"technology:unreal", "job_family:backend"} {
		if !curves[key] {
			t.Fatalf("missing retained curve %q: %#v", key, draft.Curves)
		}
	}
	if curves["technology:unity"] {
		t.Fatalf("excluded Unity leaked into independent curves: %#v", draft.Curves)
	}
}

func TestCrossRunnerStatisticsFailureBlocksDraft(t *testing.T) {
	snapshot := crossTestSnapshot()
	reader := &fakeCrossBatchReader{err: errors.New("synthetic database failure")}
	provider := &crossRunnerMustNotPlanProvider{}
	runner, err := NewTrendRunner(provider, crossRunnerOptions{options: snapshot.options, reader: reader}, crossRunnerSummary{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	var events []StreamEvent
	if err := runner.Run(context.Background(), "上海 Java 岗位有多少", func(event StreamEvent) error {
		events = append(events, event)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	var reply string
	for _, event := range events {
		if event.Type == StreamEventDraft {
			t.Fatalf("statistics failure must block draft: %#v", event.Draft)
		}
		if event.Type == StreamEventAssistant {
			reply += event.Delta
		}
	}
	if provider.calls != 0 || !strings.Contains(reply, "本次未能生成符合范围的曲线草稿") || !strings.Contains(reply, "无法计算") || strings.Contains(reply, "0 个岗位") || events[len(events)-1].Status != StreamPartial {
		t.Fatalf("statistics failure delivery is unsafe: model=%d reply=%q events=%#v", provider.calls, reply, events)
	}
}

func TestCrossRunnerEmptyVerifiedGroupBlocksRankedFamilyDraft(t *testing.T) {
	snapshot := crossTestSnapshot()
	reader := &fakeCrossBatchReader{results: []jdserving.CrossStatisticsResult{{Total: 9}, {Total: 9}}}
	provider := &crossRunnerMustNotPlanProvider{}
	runner, err := NewTrendRunner(provider, crossRunnerOptions{options: snapshot.options, reader: reader}, crossRunnerSummary{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	query := "上海的 Java 岗位有多少？按主、副岗位族合并统计前 8 个。同时绘制上海、Java 和排名前 3 个岗位族的趋势图。"
	var events []StreamEvent
	if err := runner.Run(context.Background(), query, func(event StreamEvent) error {
		events = append(events, event)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	var reply string
	for _, event := range events {
		if event.Type == StreamEventDraft {
			t.Fatalf("empty group result must not produce ranked-family draft: %#v", event.Draft)
		}
		if event.Type == StreamEventAssistant {
			reply += event.Delta
		}
	}
	if !strings.Contains(reply, "9 个岗位") || !strings.Contains(reply, "本次未能生成符合范围的曲线草稿") || provider.calls != 0 || events[len(events)-1].Status != StreamPartial {
		t.Fatalf("empty group delivery = reply %q, model=%d, events=%#v", reply, provider.calls, events)
	}
}

func TestCrossRunnerExplainsUnsupportedCrossDimensionUnion(t *testing.T) {
	snapshot := crossTestSnapshot()
	reader := &fakeCrossBatchReader{}
	provider := &crossRunnerMustNotPlanProvider{}
	runner, err := NewTrendRunner(provider, crossRunnerOptions{options: snapshot.options, reader: reader}, crossRunnerSummary{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	var reply string
	if err := runner.Run(context.Background(), "上海岗位或 Java 岗位有多少", func(event StreamEvent) error { reply += event.Delta; return nil }); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(reply, "跨维度并集统计本期暂不支持") || len(reader.queries) != 0 || provider.calls != 0 || strings.Contains(reply, "0 个岗位") {
		t.Fatalf("cross-dimension union was misrepresented: reply=%q queries=%#v", reply, reader.queries)
	}
}

func TestCrossRunnerPreservesHistoricalAndPrimaryFamilyScope(t *testing.T) {
	snapshot := crossTestSnapshot()
	reader := &fakeCrossBatchReader{results: []jdserving.CrossStatisticsResult{{Total: 5}}}
	provider := &crossRunnerMustNotPlanProvider{}
	runner, err := NewTrendRunner(provider, crossRunnerOptions{options: snapshot.options, reader: reader}, crossRunnerSummary{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	var reply string
	if err := runner.Run(context.Background(), "上个月游戏引擎只看主岗位族的后端岗位有多少", func(event StreamEvent) error { reply += event.Delta; return nil }); err != nil {
		t.Fatal(err)
	}
	if len(reader.queries) != 1 || !reader.queries[0].PrimaryFamilyOnly || !strings.Contains(reply, "历史交叉数量暂不可用") || !strings.Contains(reply, "仅主岗位族") {
		t.Fatalf("historical primary-family scope was lost: queries=%#v reply=%q", reader.queries, reply)
	}
}

func TestCrossRunnerBuildsAllAmbiguousSameDimensionStatistics(t *testing.T) {
	snapshot := crossTestSnapshot()
	reader := &fakeCrossBatchReader{results: []jdserving.CrossStatisticsResult{{Total: 2}, {Total: 2}, {Total: 3}, {Total: 1}}}
	provider := &crossRunnerMustNotPlanProvider{}
	runner, err := NewTrendRunner(provider, crossRunnerOptions{options: snapshot.options, reader: reader}, crossRunnerSummary{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	var reply string
	if err := runner.Run(context.Background(), "Unity 和 Unreal 的后端岗位有多少", func(event StreamEvent) error { reply += event.Delta; return nil }); err != nil {
		t.Fatal(err)
	}
	for _, expected := range []string{"技术关键词（Unity）且岗位族（后端）：2", "技术关键词（Unreal）且岗位族（后端）：2", "技术关键词（Unity或Unreal）且岗位族（后端）：3", "技术关键词（Unity）且技术关键词（Unreal）且岗位族（后端）：1"} {
		if !strings.Contains(reply, expected) {
			t.Fatalf("ambiguous conjunction omitted %q: %q", expected, reply)
		}
	}
	if len(reader.queries) != 4 || provider.calls != 0 {
		t.Fatalf("ambiguous statistics not application-owned: queries=%d model=%d", len(reader.queries), provider.calls)
	}
}
