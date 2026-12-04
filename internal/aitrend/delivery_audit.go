package aitrend

import "strings"

// buildDebugDeliverySummary derives a bounded final-delivery fact from data
// already validated by the application. It deliberately excludes formal
// values, labels, sub-query IDs, raw model output, and user wording.
func buildDebugDeliverySummary(status StreamStatus, limitation CrossFallbackLimitation, crossStatisticsExecuted bool, session *crossStatisticsSession, draft *Draft) DebugDeliverySummary {
	summary := DebugDeliverySummary{
		FinalStatus:             status,
		CrossStatisticsExecuted: crossStatisticsExecuted,
	}
	if validCrossFallbackLimitation(limitation) {
		summary.Limitation = limitation
	}
	if session != nil {
		seen := make(map[Dimension]bool, len(session.records))
		for _, record := range session.records {
			if record.query.GroupBy == "" || seen[record.query.GroupBy] {
				continue
			}
			seen[record.query.GroupBy] = true
			summary.StatisticsGroupings = append(summary.StatisticsGroupings, record.query.GroupBy)
		}
	}
	if draft == nil {
		return summary
	}
	index := make(map[string]int)
	for _, curve := range draft.Curves {
		source := debugDraftCurveSource(curve)
		if source == "" {
			continue
		}
		key := string(curve.Condition.Dimension) + "\x00" + string(source)
		if existing, ok := index[key]; ok {
			summary.DraftCurves[existing].Count++
			continue
		}
		index[key] = len(summary.DraftCurves)
		summary.DraftCurves = append(summary.DraftCurves, DebugDraftCurveSummary{Dimension: curve.Condition.Dimension, Source: source, Count: 1})
	}
	return summary
}

func debugDraftCurveSource(curve DraftCurve) PresentationSourceKind {
	for _, id := range curve.SubQueryIDs {
		if strings.HasPrefix(id, "cross-ranking") {
			return PresentationSourceRanking
		}
	}
	for _, id := range curve.SubQueryIDs {
		if strings.HasPrefix(id, "cross-condition") || strings.HasPrefix(id, "cross-fallback") {
			return PresentationSourceDirect
		}
	}
	return ""
}
