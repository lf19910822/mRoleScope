package evaluation

import (
	"testing"

	"mrolescope/internal/aitrend"
)

func TestQueryShapeBoundaryDeliveryRequiresFullTerminalEvidence(t *testing.T) {
	result := Result{Stats: aitrend.TrendRunStats{
		QueryShapeRoute: aitrend.QueryShapeRouteAICross,
	}}
	verdict := EvaluateQueryShapeBoundaryDelivery("B-06", result)
	if verdict.Pass || verdict.EvidenceComplete || verdict.Reason != "terminal_evidence_missing" {
		t.Fatalf("ai_cross alone became a verdict: %#v", verdict)
	}
}

func TestQueryShapeBoundaryDeliveryAcceptsCompleteOrExplicitlyLimitedB05(t *testing.T) {
	complete := Result{
		Events: []aitrend.StreamEvent{{Type: aitrend.StreamEventDone, Status: aitrend.StreamSuccess}},
		Stats: aitrend.TrendRunStats{Delivery: &aitrend.DebugDeliverySummary{
			FinalStatus:             aitrend.StreamSuccess,
			CrossStatisticsExecuted: true,
			StatisticsGroupings:     []aitrend.Dimension{aitrend.DimensionTechnology, aitrend.DimensionProject},
		}},
	}
	if verdict := EvaluateQueryShapeBoundaryDelivery("B-05", complete); !verdict.Pass || verdict.Outcome != QueryShapeDeliveryComplete {
		t.Fatalf("complete B-05 verdict=%#v", verdict)
	}
	limited := Result{
		Events: []aitrend.StreamEvent{{Type: aitrend.StreamEventDone, Status: aitrend.StreamPartial}},
		Stats: aitrend.TrendRunStats{Delivery: &aitrend.DebugDeliverySummary{
			FinalStatus: aitrend.StreamPartial,
			Limitation:  aitrend.CrossFallbackPartialGroupFailure,
		}},
	}
	if verdict := EvaluateQueryShapeBoundaryDelivery("B-05", limited); !verdict.Pass || verdict.Outcome != QueryShapeDeliveryLimited {
		t.Fatalf("limited B-05 verdict=%#v", verdict)
	}
}

func TestQueryShapeBoundaryDeliveryRequiresIndependentB06Fallback(t *testing.T) {
	valid := Result{
		Events: []aitrend.StreamEvent{{Type: aitrend.StreamEventDone, Status: aitrend.StreamPartial}},
		Stats: aitrend.TrendRunStats{Delivery: &aitrend.DebugDeliverySummary{
			FinalStatus: aitrend.StreamPartial,
			Limitation:  aitrend.CrossFallbackUnsupportedUnion,
			DraftCurves: []aitrend.DebugDraftCurveSummary{
				{Dimension: aitrend.DimensionJobFamily, Source: aitrend.PresentationSourceDirect, Count: 1},
				{Dimension: aitrend.DimensionLocation, Source: aitrend.PresentationSourceDirect, Count: 1},
			},
		}},
	}
	if verdict := EvaluateQueryShapeBoundaryDelivery("B-06", valid); !verdict.Pass || verdict.Outcome != QueryShapeDeliveryLimited {
		t.Fatalf("valid B-06 verdict=%#v", verdict)
	}
	unsafe := valid
	unsafe.Stats.Delivery.CrossStatisticsExecuted = true
	if verdict := EvaluateQueryShapeBoundaryDelivery("B-06", unsafe); verdict.Pass || verdict.Reason != "unexpected_cross_statistics" {
		t.Fatalf("B-06 accepted statistics: %#v", verdict)
	}
}
