package evaluation

import (
	"encoding/json"
	"strings"
	"testing"

	"mrolescope/internal/aitrend"
)

func marshalAdmissionCase(t *testing.T, value QueryShapeCaseRecord) []byte {
	t.Helper()
	data, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestQueryShapeAdmissionRejectsCatalogChange(t *testing.T) {
	comparison := validQueryShapeAdmissionComparison()
	comparison.Candidate.PostCatalogSHA256 = strings.Repeat("b", 64)
	decision := DecideQueryShapeAdmission(comparison, []string{"B-05", "B-06"})
	if decision.Pass || decision.Reason != "catalog_changed" {
		t.Fatalf("catalog change was admitted: %#v", decision)
	}
}

func TestQueryShapeAdmissionRejectsCandidateBaselineCatalogMismatch(t *testing.T) {
	comparison := validQueryShapeAdmissionComparison()
	comparison.Baseline.PreCatalogSHA256 = strings.Repeat("b", 64)
	comparison.Baseline.PostCatalogSHA256 = strings.Repeat("b", 64)
	decision := DecideQueryShapeAdmission(comparison, []string{"B-05", "B-06"})
	if decision.Pass || decision.Reason != "catalog_mismatch" {
		t.Fatalf("mismatched candidate and baseline catalogs were admitted: %#v", decision)
	}
}

func TestSummarizeQueryShapeDebugCaseRedactsRawTraceFields(t *testing.T) {
	summary, err := SummarizeQueryShapeDebugCase("B-06", []aitrend.DebugTraceEvent{
		{Type: aitrend.DebugEventModelResponse, Body: []byte(`{"content":"prompt or JD body","authorization":"Bearer secret"}`)},
		{Type: aitrend.DebugEventQueryShape, Operation: "terminal", QueryShapeRoute: aitrend.QueryShapeRouteAICross, QueryShapeCorrectionStatus: aitrend.QueryShapeCorrectionNotNeeded},
		{Type: aitrend.DebugEventStream, Stream: &aitrend.StreamEvent{Type: aitrend.StreamEventDone, Status: aitrend.StreamPartial}},
		{Type: aitrend.DebugEventDelivery, Delivery: &aitrend.DebugDeliverySummary{FinalStatus: aitrend.StreamPartial, Limitation: aitrend.CrossFallbackUnsupportedUnion, DraftCurves: []aitrend.DebugDraftCurveSummary{{Dimension: aitrend.DimensionJobFamily, Source: aitrend.PresentationSourceDirect, Count: 1}, {Dimension: aitrend.DimensionLocation, Source: aitrend.PresentationSourceDirect, Count: 1}}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if summary.Route != aitrend.QueryShapeRouteAICross || summary.TerminalStatus != aitrend.StreamPartial || summary.Delivery == nil {
		t.Fatalf("summary=%#v", summary)
	}
	data := marshalAdmissionCase(t, summary)
	for _, forbidden := range []string{"prompt", "JD", "Bearer", "secret", "authorization"} {
		if strings.Contains(string(data), forbidden) {
			t.Fatalf("case summary leaked %q: %s", forbidden, data)
		}
	}
}

func TestQueryShapeAdmissionRejectsMissingTerminalEvidence(t *testing.T) {
	comparison := validQueryShapeAdmissionComparison()
	comparison.Candidate.Cases[1].TerminalStatus = ""
	comparison.Candidate.Cases[1].Delivery = nil
	decision := DecideQueryShapeAdmission(comparison, []string{"B-05", "B-06"})
	if decision.Pass || decision.Reason != "terminal_evidence_missing" {
		t.Fatalf("missing terminal was admitted: %#v", decision)
	}
}

func TestQueryShapeAdmissionRequiresCandidateAndBaselineProfileIdentities(t *testing.T) {
	comparison := validQueryShapeAdmissionComparison()
	comparison.Baseline.Profile.SHA256 = ""
	decision := DecideQueryShapeAdmission(comparison, []string{"B-05", "B-06"})
	if decision.Pass || decision.Reason != "profile_identity_invalid" {
		t.Fatalf("incomplete baseline profile was admitted: %#v", decision)
	}
}

func validQueryShapeAdmissionComparison() QueryShapeAdmissionComparison {
	sha := strings.Repeat("a", 64)
	makeRun := func(profileID string) QueryShapeEvaluationRecord {
		return QueryShapeEvaluationRecord{
			Benchmark:               "v3_20261204",
			APICodeRevision:         "abcdef123456",
			PreCatalogSHA256:        sha,
			PostCatalogSHA256:       sha,
			Profile:                 QueryShapeProfileIdentity{ID: profileID, Version: "v1", SHA256: sha, Model: "qwen3.7-flash"},
			LangfuseUploadCompleted: true,
			Cases: []QueryShapeCaseRecord{
				{CaseID: "B-05", Route: aitrend.QueryShapeRouteAICross, Correction: aitrend.QueryShapeCorrectionNotNeeded, TerminalStatus: aitrend.StreamSuccess, Delivery: &aitrend.DebugDeliverySummary{FinalStatus: aitrend.StreamSuccess, CrossStatisticsExecuted: true, StatisticsGroupings: []aitrend.Dimension{aitrend.DimensionTechnology, aitrend.DimensionProject}}},
				{CaseID: "B-06", Route: aitrend.QueryShapeRouteAICross, Correction: aitrend.QueryShapeCorrectionNotNeeded, TerminalStatus: aitrend.StreamPartial, Delivery: &aitrend.DebugDeliverySummary{FinalStatus: aitrend.StreamPartial, Limitation: aitrend.CrossFallbackUnsupportedUnion, DraftCurves: []aitrend.DebugDraftCurveSummary{{Dimension: aitrend.DimensionJobFamily, Source: aitrend.PresentationSourceDirect, Count: 1}, {Dimension: aitrend.DimensionLocation, Source: aitrend.PresentationSourceDirect, Count: 1}}}},
			},
		}
	}
	return QueryShapeAdmissionComparison{Candidate: makeRun("flash-v1"), Baseline: makeRun("plus-v1")}
}
