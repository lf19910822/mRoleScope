package aitrend

import (
	"fmt"
	"strings"
)

// CrossFallbackLimitation is a bounded user-facing category for a cross
// request that cannot be fully delivered. It deliberately carries no model or
// database implementation detail.
type CrossFallbackLimitation string

const (
	CrossFallbackUnsupportedUnion      CrossFallbackLimitation = "unsupported_union"
	CrossFallbackUnavailableStatistics CrossFallbackLimitation = "unavailable_statistics"
	CrossFallbackPartialGroupFailure   CrossFallbackLimitation = "partial_group_failure"
	CrossFallbackUnverifiedScope       CrossFallbackLimitation = "unverified_scope"
)

type SafeFallbackPlan struct {
	Limitation CrossFallbackLimitation
	Intent     Intent
}

// BuildSafeFallbackPlan derives independent single-dimension curves only from
// formal positive values that were actually present in the user's wording.
// In particular, it never turns an unavailable grouped ranking into guessed
// ranking members, and it never converts exclusions into inclusion curves.
func BuildSafeFallbackPlan(scope crossScopeEvidence, snapshot *ServingSnapshot, limitation CrossFallbackLimitation) (SafeFallbackPlan, error) {
	if snapshot == nil || len(scope.clauses) == 0 {
		return SafeFallbackPlan{}, contractError(ErrorUnavailableValue, "curves", "没有可确认的独立趋势条件")
	}
	for _, clause := range scope.clauses {
		if clause.uncertain {
			return SafeFallbackPlan{}, contractError(ErrorUnavailableValue, "curves", "用户范围无法确认，不能生成独立趋势")
		}
	}
	exclusions, err := fallbackTrendExclusions(scope, snapshot)
	if err != nil {
		return SafeFallbackPlan{}, err
	}
	intent := Intent{ContractVersion: ContractVersionV1, TimeRange: TimeRange{Kind: RangeMonth}, Output: OutputIntent{SeriesMetric: SeriesMetricDailyActiveJobs, ChartType: ChartTypeLine}}
	seen := make(map[string]bool)
	appendValue := func(dimension Dimension, value string) {
		key := crossScopeMentionKey(dimension, value, false)
		if value == "" || seen[key] || len(intent.SubQueries) >= MaxCurves {
			return
		}
		for _, excluded := range exclusions[dimension] {
			if excluded == value {
				return
			}
		}
		seen[key] = true
		intent.SubQueries = append(intent.SubQueries, SubQuery{
			ID: fmt.Sprintf("cross-fallback-%d", len(intent.SubQueries)+1), Dimension: dimension, Expressions: []string{value},
			Exclusions: append([]string(nil), exclusions[dimension]...),
			Ranking:    RankingIntent{Metric: MetricAverageDailyActiveJobs, Order: OrderDescending, Limit: 1},
		})
	}
	for _, clause := range scope.clauses {
		for _, mention := range clause.mentions {
			if mention.excluded {
				continue
			}
			if !mention.category {
				appendValue(mention.dimension, mention.value)
				continue
			}
			values, _, ok := snapshot.categoryValues(mention.value)
			if !ok || len(values) == 0 {
				return SafeFallbackPlan{}, contractError(ErrorUnavailableValue, "curves", "无法确认独立趋势类别")
			}
			for _, value := range values {
				appendValue(mention.dimension, value.Value)
			}
		}
	}
	if len(intent.SubQueries) == 0 {
		return SafeFallbackPlan{}, contractError(ErrorUnavailableValue, "curves", "没有可确认的独立趋势条件")
	}
	return SafeFallbackPlan{Limitation: limitation, Intent: intent}, nil
}

func fallbackTrendExclusions(scope crossScopeEvidence, snapshot *ServingSnapshot) (map[Dimension][]string, error) {
	mentions := make([]crossScopeMention, 0)
	for _, clause := range scope.clauses {
		for _, mention := range clause.mentions {
			if mention.excluded {
				mentions = append(mentions, mention)
			}
		}
	}
	return applicationCrossTrendExclusions(mentions, snapshot)
}

func crossFallbackLimitationForScope(scope crossScopeEvidence) CrossFallbackLimitation {
	for _, clause := range scope.clauses {
		if _, err := crossScopeRelations(clause); err != nil {
			if contractErr, ok := err.(*ContractError); ok && contractErr.Code == ErrorInvalidCombination && strings.Contains(contractErr.Message, "跨维度并集") {
				return CrossFallbackUnsupportedUnion
			}
		}
	}
	return CrossFallbackUnverifiedScope
}

func crossFallbackReason(limitation CrossFallbackLimitation) string {
	switch limitation {
	case CrossFallbackUnsupportedUnion:
		return "跨维度并集统计本期暂不支持。"
	case CrossFallbackUnavailableStatistics:
		return "当前交叉数量本次无法计算，不能将其当作零。"
	case CrossFallbackPartialGroupFailure:
		return "部分已确认的交叉结果本次无法完整交付。"
	default:
		return "本次交叉范围无法完整确认，不能计算确定数量。"
	}
}
