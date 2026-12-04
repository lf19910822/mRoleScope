package evaluation

import "mrolescope/internal/aitrend"

// QueryShapeDeliveryOutcome distinguishes the terminal user-visible outcome
// from the earlier route/scope decision. It intentionally contains no model
// response, user question, formal value, label, or trace identifier.
type QueryShapeDeliveryOutcome string

const (
	QueryShapeDeliveryComplete QueryShapeDeliveryOutcome = "complete"
	QueryShapeDeliveryLimited  QueryShapeDeliveryOutcome = "limited"
	QueryShapeDeliveryFailed   QueryShapeDeliveryOutcome = "failed"
)

// QueryShapeBoundaryVerdict is the bounded evidence used for the two v3
// boundary cases whose correctness depends on final delivery semantics.
type QueryShapeBoundaryVerdict struct {
	CaseID           string                    `json:"case_id"`
	Pass             bool                      `json:"pass"`
	EvidenceComplete bool                      `json:"evidence_complete"`
	Outcome          QueryShapeDeliveryOutcome `json:"outcome,omitempty"`
	Reason           string                    `json:"reason,omitempty"`
}

// EvaluateQueryShapeBoundaryDelivery grades B-05 and B-06 from the complete
// terminal stream plus the redacted delivery summary. QueryShapeRoute is
// deliberately not an input to the verdict: ai_cross only tells us which
// intermediate branch ran, not what the user ultimately received.
func EvaluateQueryShapeBoundaryDelivery(caseID string, result Result) QueryShapeBoundaryVerdict {
	verdict := QueryShapeBoundaryVerdict{CaseID: caseID}
	delivery, complete, reason := queryShapeDeliveryEvidence(result)
	if !complete {
		verdict.Reason = reason
		return verdict
	}
	verdict.EvidenceComplete = true
	switch caseID {
	case "B-05":
		return evaluateB05Delivery(verdict, delivery)
	case "B-06":
		return evaluateB06Delivery(verdict, delivery)
	default:
		verdict.Reason = "unsupported_boundary_case"
		return verdict
	}
}

func queryShapeDeliveryEvidence(result Result) (*aitrend.DebugDeliverySummary, bool, string) {
	status, found := finalTerminalStatus(result.Events)
	if !found || result.Stats.Delivery == nil {
		return nil, false, "terminal_evidence_missing"
	}
	delivery := result.Stats.Delivery
	if delivery.FinalStatus != status || !validTerminalStatus(status) || !validDeliverySummary(delivery) {
		return nil, false, "terminal_evidence_invalid"
	}
	return delivery, true, ""
}

func finalTerminalStatus(events []aitrend.StreamEvent) (aitrend.StreamStatus, bool) {
	for index := len(events) - 1; index >= 0; index-- {
		if events[index].Type == aitrend.StreamEventDone {
			return events[index].Status, true
		}
	}
	return "", false
}

func validTerminalStatus(status aitrend.StreamStatus) bool {
	switch status {
	case aitrend.StreamSuccess, aitrend.StreamPartial, aitrend.StreamFailure, aitrend.StreamStopped:
		return true
	default:
		return false
	}
}

func validDeliverySummary(delivery *aitrend.DebugDeliverySummary) bool {
	if delivery == nil || !validTerminalStatus(delivery.FinalStatus) || !validLimitation(delivery.Limitation) {
		return false
	}
	groupings := make(map[aitrend.Dimension]bool, len(delivery.StatisticsGroupings))
	for _, dimension := range delivery.StatisticsGroupings {
		if !validDimension(dimension) || groupings[dimension] {
			return false
		}
		groupings[dimension] = true
	}
	curves := 0
	for _, curve := range delivery.DraftCurves {
		if !validDimension(curve.Dimension) || (curve.Source != aitrend.PresentationSourceDirect && curve.Source != aitrend.PresentationSourceRanking) || curve.Count < 1 || curve.Count > aitrend.MaxCurves {
			return false
		}
		curves += curve.Count
	}
	return curves <= aitrend.MaxCurves
}

func validLimitation(limitation aitrend.CrossFallbackLimitation) bool {
	switch limitation {
	case "", aitrend.CrossFallbackUnsupportedUnion, aitrend.CrossFallbackUnavailableStatistics, aitrend.CrossFallbackPartialGroupFailure, aitrend.CrossFallbackUnverifiedScope:
		return true
	default:
		return false
	}
}

func validDimension(dimension aitrend.Dimension) bool {
	switch dimension {
	case aitrend.DimensionTechnology, aitrend.DimensionProject, aitrend.DimensionJobFamily, aitrend.DimensionLocation:
		return true
	default:
		return false
	}
}

func evaluateB05Delivery(verdict QueryShapeBoundaryVerdict, delivery *aitrend.DebugDeliverySummary) QueryShapeBoundaryVerdict {
	if delivery.FinalStatus == aitrend.StreamSuccess && hasGrouping(delivery, aitrend.DimensionTechnology) && hasGrouping(delivery, aitrend.DimensionProject) {
		verdict.Pass = true
		verdict.Outcome = QueryShapeDeliveryComplete
		return verdict
	}
	if delivery.FinalStatus == aitrend.StreamPartial && (delivery.Limitation == aitrend.CrossFallbackPartialGroupFailure || delivery.Limitation == aitrend.CrossFallbackUnavailableStatistics) {
		verdict.Pass = true
		verdict.Outcome = QueryShapeDeliveryLimited
		return verdict
	}
	verdict.Outcome = QueryShapeDeliveryFailed
	verdict.Reason = "required_grouping_missing_without_limitation"
	return verdict
}

func evaluateB06Delivery(verdict QueryShapeBoundaryVerdict, delivery *aitrend.DebugDeliverySummary) QueryShapeBoundaryVerdict {
	if delivery.FinalStatus != aitrend.StreamPartial || delivery.Limitation != aitrend.CrossFallbackUnsupportedUnion {
		verdict.Outcome = QueryShapeDeliveryFailed
		verdict.Reason = "unsupported_union_limitation_missing"
		return verdict
	}
	if delivery.CrossStatisticsExecuted {
		verdict.Outcome = QueryShapeDeliveryFailed
		verdict.Reason = "unexpected_cross_statistics"
		return verdict
	}
	if len(delivery.StatisticsGroupings) != 0 || hasCurveSource(delivery, aitrend.PresentationSourceRanking) {
		verdict.Outcome = QueryShapeDeliveryFailed
		verdict.Reason = "unexpected_ranked_delivery"
		return verdict
	}
	if !hasCurve(delivery, aitrend.DimensionJobFamily, aitrend.PresentationSourceDirect) || !hasCurve(delivery, aitrend.DimensionLocation, aitrend.PresentationSourceDirect) {
		verdict.Outcome = QueryShapeDeliveryFailed
		verdict.Reason = "independent_fallback_missing"
		return verdict
	}
	verdict.Pass = true
	verdict.Outcome = QueryShapeDeliveryLimited
	return verdict
}

func hasGrouping(delivery *aitrend.DebugDeliverySummary, wanted aitrend.Dimension) bool {
	for _, grouping := range delivery.StatisticsGroupings {
		if grouping == wanted {
			return true
		}
	}
	return false
}

func hasCurve(delivery *aitrend.DebugDeliverySummary, dimension aitrend.Dimension, source aitrend.PresentationSourceKind) bool {
	for _, curve := range delivery.DraftCurves {
		if curve.Dimension == dimension && curve.Source == source && curve.Count > 0 {
			return true
		}
	}
	return false
}

func hasCurveSource(delivery *aitrend.DebugDeliverySummary, source aitrend.PresentationSourceKind) bool {
	for _, curve := range delivery.DraftCurves {
		if curve.Source == source && curve.Count > 0 {
			return true
		}
	}
	return false
}
