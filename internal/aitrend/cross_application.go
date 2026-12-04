package aitrend

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
)

// applicationCrossPlan is the narrow seam between user wording and the
// current-job-statistics reader. Its input is already grounded in the current
// serving snapshot; its output is a validated plan that never depends on a
// model-generated statistics parameter.
type applicationCrossPlan struct {
	statistics CrossStatisticsPlan
	chart      applicationCrossChartPlan
}

type applicationCrossChartPlan struct {
	mentions       []crossScopeMention
	exclusions     []crossScopeMention
	groupBy        Dimension
	rankingLimit   int
	groupRequested bool
}

// buildApplicationCrossPlan converts only formal evidence from the request
// snapshot into one bounded batch of current-job-statistics queries. It keeps
// the old relation semantics (same-dimension union/intersection, exclusions,
// and ambiguity expansion) but removes the model from this decision boundary.
func buildApplicationCrossPlan(scope crossScopeEvidence) (applicationCrossPlan, error) {
	result := applicationCrossPlan{chart: buildApplicationCrossChartPlan(scope)}
	for index, clause := range scope.clauses {
		if !clause.statistics {
			continue
		}
		queries, err := applicationCrossQueriesForClause(clause, index)
		if err != nil {
			return applicationCrossPlan{}, err
		}
		if len(result.statistics.SubQueries)+len(queries) > MaxCrossSubQueries {
			return applicationCrossPlan{}, contractError(ErrorLimitExceeded, "scope", "所需条件组合超出单次统计范围")
		}
		result.statistics.SubQueries = append(result.statistics.SubQueries, queries...)
	}
	if len(result.statistics.SubQueries) == 0 {
		return applicationCrossPlan{}, contractError(ErrorInvalidValue, "scope", "无法从用户问题确认统计范围")
	}
	if err := validateCrossScopePlan(result.statistics, scope); err != nil {
		return applicationCrossPlan{}, err
	}
	result.statistics = normalizeCrossRanking(result.statistics, scope)
	return result, nil
}

func applicationCrossQueriesForClause(clause crossScopeClause, clauseIndex int) ([]CrossStatisticsQuery, error) {
	if clause.uncertain {
		return nil, contractError(ErrorInvalidCombination, "scope", "用户范围含义或正式映射不明确")
	}
	relations, err := crossScopeRelations(clause)
	if err != nil {
		return nil, err
	}
	relationByDimension := make(map[Dimension]crossScopeRelation, len(relations))
	for _, relation := range relations {
		relationByDimension[relation.dimension] = relation
	}

	variants := [][]CrossConditionGroup{{}}
	for _, dimension := range []Dimension{DimensionTechnology, DimensionProject, DimensionJobFamily, DimensionLocation} {
		mentions := crossPositiveMentionsForDimension(clause.mentions, dimension)
		if len(mentions) == 0 {
			continue
		}
		var dimensionVariants [][]CrossConditionGroup
		if relation, ok := relationByDimension[dimension]; ok {
			dimensionVariants, err = applicationCrossRelationVariants(relation)
			if err != nil {
				return nil, err
			}
		} else {
			dimensionVariants = [][]CrossConditionGroup{{applicationCrossConditionGroup(dimension, mentions)}}
		}
		variants = applicationCrossCombineVariants(variants, dimensionVariants)
	}
	if len(variants) == 0 || len(variants[0]) == 0 {
		return nil, contractError(ErrorMissingField, "conditions", "无法从用户问题确认统计条件")
	}
	exclusions := applicationCrossExclusions(clause.mentions)
	queries := make([]CrossStatisticsQuery, 0, len(variants))
	for variantIndex, conditions := range variants {
		query := CrossStatisticsQuery{
			ID:               fmt.Sprintf("scope-%d-%d", clauseIndex+1, variantIndex+1),
			Conditions:       conditions,
			Exclusions:       exclusions,
			GroupBy:          clause.groupBy,
			IncludeSecondary: applicationCrossIncludeSecondary(clause.text),
			Time:             applicationCrossTime(clause.text),
		}
		if query.GroupBy != "" {
			if strings.Contains(clause.text, "全部") || strings.Contains(clause.text, "所有") {
				limit := 0
				query.RankingLimit = &limit
			} else if limit, ok := crossRequestedRankingLimit(clause.text); ok {
				query.RankingLimit = &limit
			} else if isExplicitSingleRankingQuery(clause.text) {
				limit := 1
				query.RankingLimit = &limit
			}
		}
		queries = append(queries, query)
	}
	return queries, nil
}

func crossPositiveMentionsForDimension(mentions []crossScopeMention, dimension Dimension) []crossScopeMention {
	result := make([]crossScopeMention, 0)
	seen := make(map[string]bool)
	for _, mention := range mentions {
		if mention.excluded || mention.dimension != dimension {
			continue
		}
		key := crossScopeMentionKey(mention.dimension, mention.value, mention.category)
		if seen[key] {
			continue
		}
		seen[key] = true
		result = append(result, mention)
	}
	return result
}

func applicationCrossRelationVariants(relation crossScopeRelation) ([][]CrossConditionGroup, error) {
	if len(relation.mentions) == 0 {
		return nil, contractError(ErrorMissingField, "conditions", "无法从用户问题确认统计条件")
	}
	conditionForKeys := func(keys []string) (CrossConditionGroup, error) {
		mentionsByKey := make(map[string]crossScopeMention, len(relation.mentions))
		for _, mention := range relation.mentions {
			mentionsByKey[crossScopeMentionKey(mention.dimension, mention.value, mention.category)] = mention
		}
		mentions := make([]crossScopeMention, 0, len(keys))
		for _, key := range keys {
			mention, ok := mentionsByKey[key]
			if !ok {
				return CrossConditionGroup{}, contractError(ErrorInvalidCombination, "scope", "条件关系无法确认")
			}
			mentions = append(mentions, mention)
		}
		return applicationCrossConditionGroup(relation.dimension, mentions), nil
	}
	switch relation.mode {
	case "confirmed":
		groups := make([]CrossConditionGroup, 0, len(relation.clauses))
		for _, keys := range relation.clauses {
			group, err := conditionForKeys(keys)
			if err != nil {
				return nil, err
			}
			groups = append(groups, group)
		}
		return [][]CrossConditionGroup{groups}, nil
	case "separate", "ambiguous":
		variants := make([][]CrossConditionGroup, 0, len(relation.mentions)+2)
		for _, mention := range relation.mentions {
			variants = append(variants, []CrossConditionGroup{applicationCrossConditionGroup(relation.dimension, []crossScopeMention{mention})})
		}
		if relation.mode == "ambiguous" {
			// One any-group is the same-dimension union; one singleton group per
			// member is the same-dimension intersection. The latter also handles
			// a category/value pair, which cannot be represented by CrossAll.
			variants = append(variants, []CrossConditionGroup{applicationCrossConditionGroup(relation.dimension, relation.mentions)})
			intersection := make([]CrossConditionGroup, 0, len(relation.mentions))
			for _, mention := range relation.mentions {
				intersection = append(intersection, applicationCrossConditionGroup(relation.dimension, []crossScopeMention{mention}))
			}
			variants = append(variants, intersection)
		}
		return variants, nil
	default:
		return nil, contractError(ErrorInvalidCombination, "scope", "条件关系无法确认")
	}
}

func applicationCrossCombineVariants(left, right [][]CrossConditionGroup) [][]CrossConditionGroup {
	result := make([][]CrossConditionGroup, 0, len(left)*len(right))
	for _, leftConditions := range left {
		for _, rightConditions := range right {
			combined := append([]CrossConditionGroup(nil), leftConditions...)
			combined = append(combined, rightConditions...)
			result = append(result, combined)
		}
	}
	return result
}

func applicationCrossConditionGroup(dimension Dimension, mentions []crossScopeMention) CrossConditionGroup {
	group := CrossConditionGroup{Dimension: dimension, Operator: CrossAny}
	seenValues, seenCategories := make(map[string]bool), make(map[string]bool)
	for _, mention := range mentions {
		if mention.category {
			if !seenCategories[mention.value] {
				seenCategories[mention.value] = true
				group.Categories = append(group.Categories, mention.value)
			}
			continue
		}
		if !seenValues[mention.value] {
			seenValues[mention.value] = true
			group.Values = append(group.Values, mention.value)
		}
	}
	return group
}

func applicationCrossExclusions(mentions []crossScopeMention) []CrossConditionGroup {
	groups := make([]CrossConditionGroup, 0)
	for _, dimension := range []Dimension{DimensionTechnology, DimensionProject, DimensionJobFamily, DimensionLocation} {
		values := make([]crossScopeMention, 0)
		for _, mention := range mentions {
			if mention.excluded && mention.dimension == dimension {
				values = append(values, mention)
			}
		}
		if len(values) > 0 {
			groups = append(groups, applicationCrossConditionGroup(dimension, values))
		}
	}
	return groups
}

func applicationCrossIncludeSecondary(text string) *bool {
	if strings.Contains(text, "仅主岗位族") || strings.Contains(text, "只看主岗位族") || strings.Contains(text, "只统计主岗位族") {
		value := false
		return &value
	}
	// nil is intentional: the cross-statistics contract defaults to both the
	// primary and secondary job-family classifications.
	return nil
}

func applicationCrossTime(text string) CrossTime {
	if crossHistoricalQuestion(text) {
		return CrossTimeHistoricalReference
	}
	return CrossTimeCurrent
}

func buildApplicationCrossChartPlan(scope crossScopeEvidence) applicationCrossChartPlan {
	result := applicationCrossChartPlan{}
	appendMentions := func(mentions []crossScopeMention) {
		for _, mention := range mentions {
			if mention.excluded {
				result.exclusions = append(result.exclusions, mention)
				continue
			}
			result.mentions = append(result.mentions, mention)
		}
	}
	for _, clause := range scope.clauses {
		if clause.statistics || !crossPresentationOnlyClause(clause.text) {
			continue
		}
		appendMentions(clause.mentions)
		if clause.groupBy != "" {
			result.groupBy = clause.groupBy
			result.groupRequested = true
			if limit, ok := crossRequestedRankingLimit(clause.text); ok {
				result.rankingLimit = limit
			} else if isExplicitSingleRankingQuery(clause.text) {
				result.rankingLimit = 1
			}
		}
	}
	if len(result.mentions) == 0 {
		for _, clause := range scope.clauses {
			if !clause.statistics {
				continue
			}
			appendMentions(clause.mentions)
			break
		}
	}
	if !result.groupRequested {
		for _, clause := range scope.clauses {
			if !clause.statistics || clause.groupBy == "" {
				continue
			}
			result.groupBy = clause.groupBy
			result.groupRequested = true
			if limit, ok := crossRequestedRankingLimit(clause.text); ok {
				result.rankingLimit = limit
			} else if isExplicitSingleRankingQuery(clause.text) {
				result.rankingLimit = 1
			}
			break
		}
	}
	if result.groupRequested && result.rankingLimit == 0 {
		result.rankingLimit = DefaultRankingLimit
	}
	result.mentions = applicationCrossUniqueMentions(result.mentions)
	result.exclusions = applicationCrossUniqueMentions(result.exclusions)
	return result
}

func applicationCrossUniqueMentions(mentions []crossScopeMention) []crossScopeMention {
	result := make([]crossScopeMention, 0, len(mentions))
	seen := make(map[string]bool)
	for _, mention := range mentions {
		key := crossScopeMentionKey(mention.dimension, mention.value, mention.category)
		if seen[key] {
			continue
		}
		seen[key] = true
		result = append(result, mention)
	}
	return result
}

// trendIntent derives every curve from direct user wording or a verified
// current-job-statistics group. It never accepts a model-proposed group value.
func (plan applicationCrossPlan) trendIntent(records []crossStatisticsRecord, snapshot *ServingSnapshot) (Intent, error) {
	exclusions, err := applicationCrossTrendExclusions(plan.chart.exclusions, snapshot)
	if err != nil {
		return Intent{}, err
	}
	intent := Intent{
		ContractVersion: ContractVersionV1,
		TimeRange:       TimeRange{Kind: RangeMonth},
		Output:          OutputIntent{SeriesMetric: SeriesMetricDailyActiveJobs, ChartType: ChartTypeLine},
	}
	used := make(map[string]bool)
	appendSubQuery := func(dimension Dimension, value string, category bool, includeSecondary *bool, prefix string) {
		key := crossScopeMentionKey(dimension, value, category)
		if used[key] || len(intent.SubQueries) >= MaxCurves {
			return
		}
		used[key] = true
		id := fmt.Sprintf("%s-%d", prefix, len(intent.SubQueries)+1)
		// A category is a verified set of formal values.  Its curves are still
		// independent single-dimension series, but limiting the set to one here
		// would silently drop every value after the resolver's first candidate.
		// Direct concrete conditions remain one curve each.
		limit := 1
		if category {
			limit = DefaultRankingLimit
		}
		intent.SubQueries = append(intent.SubQueries, SubQuery{
			ID: id, Dimension: dimension, Expressions: []string{value}, IncludeSecondary: includeSecondary,
			Exclusions: append([]string(nil), exclusions[dimension]...),
			Ranking:    RankingIntent{Metric: MetricAverageDailyActiveJobs, Order: OrderDescending, Limit: limit},
		})
	}
	for _, mention := range plan.chart.mentions {
		appendSubQuery(mention.dimension, mention.value, mention.category, nil, "cross-condition")
	}
	if plan.chart.groupRequested {
		record, ok := applicationCrossGroupingRecord(records, plan.chart)
		if !ok || len(record.result.Groups) == 0 {
			return Intent{}, contractError(ErrorUnavailableValue, "curves", "当前统计没有可用于趋势图的正式分组")
		}
		includeSecondary := record.query.IncludeSecondary
		if plan.chart.groupBy == DimensionJobFamily && includeSecondary == nil {
			value := true
			includeSecondary = &value
		}
		limit := plan.chart.rankingLimit
		if limit <= 0 || limit > MaxCurves {
			limit = MaxCurves
		}
		for index, group := range record.result.Groups {
			if index >= limit || len(intent.SubQueries) >= MaxCurves {
				break
			}
			appendSubQuery(plan.chart.groupBy, group.Value, false, includeSecondary, "cross-ranking")
		}
	}
	return intent, nil
}

// applicationCrossTrendExclusions converts only the formally confirmed
// exclusions for the matching dimension into ordinary single-curve query
// exclusions. Category exclusions must be expanded from the same snapshot;
// otherwise a category curve could silently reintroduce an excluded value.
func applicationCrossTrendExclusions(mentions []crossScopeMention, snapshot *ServingSnapshot) (map[Dimension][]string, error) {
	if snapshot == nil {
		return nil, contractError(ErrorConfigurationFailure, "curves", "无法确认曲线排除范围")
	}
	result := make(map[Dimension][]string)
	seen := make(map[Dimension]map[string]bool)
	appendValue := func(dimension Dimension, value string) {
		if seen[dimension] == nil {
			seen[dimension] = make(map[string]bool)
		}
		if value == "" || seen[dimension][value] {
			return
		}
		seen[dimension][value] = true
		result[dimension] = append(result[dimension], value)
	}
	for _, mention := range mentions {
		if !mention.category {
			appendValue(mention.dimension, mention.value)
			continue
		}
		values, _, ok := snapshot.categoryValues(mention.value)
		if !ok || len(values) == 0 {
			return nil, contractError(ErrorUnavailableValue, "curves", "无法确认排除类别的正式值")
		}
		for _, value := range values {
			appendValue(mention.dimension, value.Value)
		}
	}
	return result, nil
}

func applicationCrossGroupingRecord(records []crossStatisticsRecord, chart applicationCrossChartPlan) (crossStatisticsRecord, bool) {
	for _, record := range records {
		if record.query.GroupBy != chart.groupBy {
			continue
		}
		if !applicationCrossRecordMatchesMentions(record, chart.mentions) {
			continue
		}
		return record, true
	}
	return crossStatisticsRecord{}, false
}

func applicationCrossRecordMatchesMentions(record crossStatisticsRecord, mentions []crossScopeMention) bool {
	if len(mentions) == 0 {
		return true
	}
	matched := make(map[string]bool)
	for _, group := range record.query.Conditions {
		for _, value := range group.Values {
			matched[crossScopeMentionKey(group.Dimension, value, false)] = true
		}
		for _, category := range group.Categories {
			matched[crossScopeMentionKey(group.Dimension, category, true)] = true
		}
	}
	for _, mention := range mentions {
		if !matched[crossScopeMentionKey(mention.dimension, mention.value, mention.category)] {
			return false
		}
	}
	return true
}

// applicationCrossIntentProvider is a deterministic, internal replacement
// for the model's old cross-statistics tool turn. It only asks the existing
// orchestrator for summaries of curves already fixed by verified statistics.
type applicationCrossIntentProvider struct {
	intent json.RawMessage
	calls  []ToolCall
}

func newApplicationCrossIntentProvider(intent Intent, groups []CandidateGroup) (*applicationCrossIntentProvider, error) {
	response := AgentResponse{ContractVersion: AgentContractVersionV1, ResponseModes: []ResponseMode{ResponseModeTrend}, TrendIntent: &intent}
	encodedIntent, err := json.Marshal(response)
	if err != nil {
		return nil, err
	}
	selected := AllocateCandidatesWithLimits(groups)
	requests := make([]trendToolRequest, 0, len(selected))
	for _, candidate := range selected {
		requests = append(requests, candidateTrendRequest(intent.TimeRange, candidate))
	}
	provider := &applicationCrossIntentProvider{intent: encodedIntent}
	if len(requests) > 0 {
		provider.calls = []ToolCall{{ID: "application-cross-summary", Name: ToolBatchTrendSummary, Params: mustMarshal(requests)}}
	}
	return provider, nil
}

func (provider *applicationCrossIntentProvider) PlanTrendTools(_ context.Context, _ string, _ *ContractError, history []ToolConversation) (ToolPlanningTurn, error) {
	if len(history) == 0 && len(provider.calls) > 0 {
		return ToolPlanningTurn{ToolCalls: append([]ToolCall(nil), provider.calls...)}, nil
	}
	return ToolPlanningTurn{}, &ContractError{Code: ErrorMissingField, Field: "tool_calls", Message: "application planning requires trend tools", Phase: AgentTurnPhasePlanning}
}

func (provider *applicationCrossIntentProvider) FinalizeAgent(_ context.Context, _ string, _ *ContractError, _ []ToolConversation) (FinalAgentTurn, error) {
	return FinalAgentTurn{Intent: append(json.RawMessage(nil), provider.intent...)}, nil
}

// executeApplicationCrossStatistics keeps the internal statistics call in the
// same audit and stream shape as other serving operations, without exposing
// its plan to a model turn. The stream deliberately omits parameters just as
// the former model-driven cross call did.
func executeApplicationCrossStatistics(ctx context.Context, registry *ToolRegistry, plan CrossStatisticsPlan, emit func(StreamEvent) error) (ToolCallResult, error) {
	if registry == nil {
		return ToolCallResult{Name: ToolCrossStatistics, Available: false}, contractError(ErrorConfigurationFailure, "statistics", "交叉统计暂不可用")
	}
	call := ToolCall{ID: "application-cross-statistics", Name: ToolCrossStatistics, Params: mustMarshal(plan)}
	if err := recordDebug(ctx, DebugTraceEvent{Type: DebugEventToolCall, Tool: string(call.Name)}); err != nil {
		return ToolCallResult{Name: call.Name, Available: false}, err
	}
	if err := emit(StreamEvent{Type: StreamEventOperation, Status: StreamRunning, Tool: string(call.Name)}); err != nil {
		return ToolCallResult{Name: call.Name, Available: false}, err
	}
	result, err := registry.Call(ctx, call)
	if err != nil {
		result.Name = call.Name
		result.Available = false
		result.SafeError = safeErrorFrom(err)
		_ = emit(StreamEvent{Type: StreamEventOperation, Status: StreamFailed, Tool: string(call.Name), Error: result.SafeError})
		_ = recordDebug(ctx, DebugTraceEvent{Type: DebugEventToolResult, Tool: string(call.Name), Status: string(StreamFailed), Error: result.SafeError})
		return result, err
	}
	if err := emit(StreamEvent{Type: StreamEventOperation, Status: StreamCompleted, Tool: string(call.Name)}); err != nil {
		return result, err
	}
	if err := recordDebug(ctx, DebugTraceEvent{Type: DebugEventToolResult, Tool: string(call.Name), Result: debugJSON(result.Payload), Status: string(StreamCompleted)}); err != nil {
		return result, err
	}
	return result, nil
}
