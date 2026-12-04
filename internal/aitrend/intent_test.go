package aitrend

import (
	"os"
	"strings"
	"testing"
)

func TestMetricFromPhraseUsesDeterministicMappings(t *testing.T) {
	tests := []struct {
		phrase string
		metric Metric
	}{
		{phrase: "本月岗位最多的项目", metric: MetricAverageDailyActiveJobs},
		{phrase: "截至目前岗位最多", metric: MetricPeriodEndActiveJobs},
		{phrase: "最高一天", metric: MetricPeakDailyActiveJobs},
		{phrase: "进入岗位最多", metric: MetricEnteredJobs},
		{phrase: "环比增长率", metric: MetricRelativeChange},
	}
	for _, test := range tests {
		got, ok := MetricFromPhrase(test.phrase)
		if !ok || got != test.metric {
			t.Fatalf("MetricFromPhrase(%q) = %q, %t, want %q", test.phrase, got, ok, test.metric)
		}
	}
}

func TestHasConflictingRanges(t *testing.T) {
	if HasConflictingRanges([]RangeKind{RangeMonth, RangeMonth}) {
		t.Fatal("same ranges reported as conflicting")
	}
	if !HasConflictingRanges([]RangeKind{RangeMonth, RangeYear}) {
		t.Fatal("different ranges not reported as conflicting")
	}
}

func TestIntentPromptDefinesGenericScopeAndRankingRules(t *testing.T) {
	prompt := IntentPromptV1()
	for _, phrase := range []string{"具体正式值或已确认别名", "要求整个类别时保留类别范围", "[\"*\"]", "本次请求中成功返回的目录结果", "不得自行翻译、拼音化、英文化、大小写改写或猜测正式值", "必须先依据失败涉及的维度调用相关目录工具", "ranking.limit", "产品默认范围 month", "默认数量为 8", "日期表达只决定时间范围", "avg_daily_active_jobs", "response_modes", "ai-trend-agent-v1", "guidance", "只能返回工具调用", "不得同时输出解释文字", "assistant_message"} {
		if !strings.Contains(prompt, phrase) {
			t.Fatalf("intent prompt missing %q", phrase)
		}
	}
}

func approvedPromptBlock(t *testing.T, document, heading string) string {
	t.Helper()
	_, section, ok := strings.Cut(document, heading)
	if !ok {
		t.Fatalf("prompt section %q not found", heading)
	}
	_, section, ok = strings.Cut(section, "```text\n")
	if !ok {
		t.Fatalf("prompt block for %q not found", heading)
	}
	prompt, _, ok := strings.Cut(section, "\n```")
	if !ok {
		t.Fatalf("prompt block for %q is not closed", heading)
	}
	if count := strings.Count(prompt, dimensionSemanticsInclude); count > 1 {
		t.Fatalf("prompt block for %q includes %q %d times", heading, dimensionSemanticsInclude, count)
	} else if count == 1 {
		prompt = strings.Replace(prompt, dimensionSemanticsInclude, DimensionSemanticsV1(), 1)
	}
	return prompt
}

func TestPromptLibraryV2MatchesRuntimePrompts(t *testing.T) {
	document, err := os.ReadFile("../../Docs/开发指导/AI评测/提示词库/AI趋势智能体提示词-v2.md")
	if err != nil {
		t.Fatalf("read prompt document: %v", err)
	}
	contents := string(document)
	for _, test := range []struct {
		heading string
		want    string
	}{
		{"## 二、基础上下文", AgentContextV1()},
		{"## 三、服务分类提示词", serviceModePromptV1},
		{"## 四、查询路由提示词", queryRoutePromptV1},
		{"## 五、交叉范围提示词", crossScopePromptV1},
		{"## 六、展示分配提示词", crossPresentationPromptV1},
		{"## 八、草稿解释提示词", intentExplanationPrompt},
		{"## 九、交叉统计事实选择提示词", crossInsightPromptV1},
		{"### 10.1 基础提示词", assistantReplyPrompt},
		{"### 10.2 `guidance` 单独模式的动态追加段", strings.TrimPrefix(assistantReplyGuidanceExamples, "\n")},
	} {
		if got := approvedPromptBlock(t, contents, test.heading); got != test.want {
			t.Fatalf("runtime prompt differs from v2 document: %s", test.heading)
		}
	}
	planning := approvedPromptBlock(t, contents, "## 七、规划与最终交付提示词")
	want := AgentContextV1() + "\n\n" + planning
	if got := IntentPromptV1(); got != want {
		t.Fatal("runtime planning prompt differs from the v2 document")
	}
}

func TestNormalizeIntentForQueryUsesEightForUnspecifiedPluralCategory(t *testing.T) {
	intent := Intent{SubQueries: []SubQuery{{ID: "q1", Dimension: DimensionTechnology, Expressions: []string{"mysql"}, Ranking: RankingIntent{Metric: MetricAverageDailyActiveJobs, Order: OrderDescending, Limit: 1}}}}
	resolver := Resolver{
		Aliases:         map[Dimension]map[string][]string{DimensionTechnology: {"数据库": {"mysql"}}},
		CategoryAliases: map[Dimension]map[string]struct{}{DimensionTechnology: {"数据库": {}}},
	}
	got := normalizeIntentForQuery("哪些数据库正在被使用？", intent, resolver)
	if got.SubQueries[0].Ranking.Limit != DefaultRankingLimit {
		t.Fatalf("limit = %d, want %d", got.SubQueries[0].Ranking.Limit, DefaultRankingLimit)
	}
}

func TestNormalizeIntentForQueryReplacesAnyModelCountForUnspecifiedPluralCategory(t *testing.T) {
	intent := Intent{SubQueries: []SubQuery{{ID: "q1", Dimension: DimensionTechnology, Expressions: []string{"mysql"}, Ranking: RankingIntent{Metric: MetricAverageDailyActiveJobs, Order: OrderDescending, Limit: 2}}}}
	resolver := Resolver{
		Aliases:         map[Dimension]map[string][]string{DimensionTechnology: {"数据库": {"mysql"}}},
		CategoryAliases: map[Dimension]map[string]struct{}{DimensionTechnology: {"数据库": {}}},
	}
	got := normalizeIntentForQuery("哪些数据库正在被使用？", intent, resolver)
	if got.SubQueries[0].Ranking.Limit != DefaultRankingLimit {
		t.Fatalf("limit = %d, want %d", got.SubQueries[0].Ranking.Limit, DefaultRankingLimit)
	}
}

func TestAgentContextV1IsStableAndStateless(t *testing.T) {
	first := AgentContextV1()
	second := AgentContextV1()
	if first == "" || first != second {
		t.Fatalf("Agent context is not stable: %q/%q", first, second)
	}
	for _, phrase := range []string{"趋势看板助手", "每日活跃岗位数量", "不记住其他请求", "guidance"} {
		if !strings.Contains(first, phrase) {
			t.Fatalf("Agent context missing %q: %s", phrase, first)
		}
	}
}

func TestAssistantReplyPromptGuidanceProvidesCopyableExamples(t *testing.T) {
	guidancePrompt := assistantReplyPromptForModes([]ResponseMode{ResponseModeGuidance})
	for _, phrase := range []string{"仅包含 guidance", "比较 Go 和 Python 的岗位数量", "哪些项目的岗位最多？", "哪些数据库正在使用？", "不要自动执行示例"} {
		if !strings.Contains(guidancePrompt, phrase) {
			t.Fatalf("assistant reply prompt missing %q", phrase)
		}
	}
	trendPrompt := assistantReplyPromptForModes([]ResponseMode{ResponseModeTrend})
	if strings.Contains(trendPrompt, "比较 Go 和 Python 的岗位数量") || !strings.Contains(trendPrompt, "严禁列出提问示例") {
		t.Fatalf("trend-only reply prompt exposes guidance examples: %s", trendPrompt)
	}
	mixedPrompt := assistantReplyPromptForModes([]ResponseMode{ResponseModeTrend, ResponseModeGuidance})
	if strings.Contains(mixedPrompt, "比较 Go 和 Python 的岗位数量") || !strings.Contains(mixedPrompt, "严禁列出提问示例") {
		t.Fatalf("mixed reply prompt exposes guidance examples: %s", mixedPrompt)
	}
}
