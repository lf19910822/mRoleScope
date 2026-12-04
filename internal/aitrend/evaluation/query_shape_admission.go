package evaluation

import (
	"errors"
	"fmt"
	"strings"

	"mrolescope/internal/aitrend"
)

// QueryShapeProfileIdentity is the non-secret resolved identity recorded for
// one candidate or baseline evaluation arm. It is intentionally independent
// of API keys, registry contents, prompts, and provider response bodies.
type QueryShapeProfileIdentity struct {
	ID      string `json:"id"`
	Version string `json:"version"`
	SHA256  string `json:"sha256"`
	Model   string `json:"model"`
}

// QueryShapeCaseRecord retains only bounded, reproducible facts from one
// controlled DEBUG request. Query text, raw Scope/model JSON, JD content,
// headers, credentials, and trace IDs are deliberately absent.
type QueryShapeCaseRecord struct {
	CaseID         string                             `json:"case_id"`
	Route          aitrend.QueryShapeRoute            `json:"route,omitempty"`
	Correction     aitrend.QueryShapeCorrectionStatus `json:"correction,omitempty"`
	TerminalStatus aitrend.StreamStatus               `json:"terminal_status"`
	Delivery       *aitrend.DebugDeliverySummary      `json:"delivery"`
}

// QueryShapeEvaluationRecord is one entire candidate or baseline arm. The
// caller computes catalog fingerprints from the same documented canonical
// catalog projection both before and after its controlled DEBUG requests.
type QueryShapeEvaluationRecord struct {
	Benchmark               string                    `json:"benchmark"`
	APICodeRevision         string                    `json:"api_code_revision"`
	PreCatalogSHA256        string                    `json:"pre_catalog_sha256"`
	PostCatalogSHA256       string                    `json:"post_catalog_sha256"`
	Profile                 QueryShapeProfileIdentity `json:"profile"`
	LangfuseUploadCompleted bool                      `json:"langfuse_upload_completed"`
	Cases                   []QueryShapeCaseRecord    `json:"cases"`
}

type QueryShapeAdmissionComparison struct {
	Candidate QueryShapeEvaluationRecord `json:"candidate"`
	Baseline  QueryShapeEvaluationRecord `json:"baseline"`
}

type QueryShapeAdmissionDecision struct {
	Pass   bool   `json:"pass"`
	Reason string `json:"reason,omitempty"`
}

type queryShapeAdmissionError struct{ code string }

func (err queryShapeAdmissionError) Error() string { return err.code }

// SummarizeQueryShapeDebugCase projects one raw controlled DEBUG trace into
// the admission-safe case record. It intentionally ignores all provider,
// tool, request, and model-body events, including any raw fields they carry.
func SummarizeQueryShapeDebugCase(caseID string, events []aitrend.DebugTraceEvent) (QueryShapeCaseRecord, error) {
	if !validQueryShapeCaseID(caseID) {
		return QueryShapeCaseRecord{}, fmt.Errorf("invalid query-shape case ID")
	}
	record := QueryShapeCaseRecord{CaseID: caseID}
	routeFound, terminalFound, deliveryFound := false, false, false
	for _, event := range events {
		switch event.Type {
		case aitrend.DebugEventQueryShape:
			if event.Operation != "terminal" {
				continue
			}
			if routeFound || !validQueryShapeRoute(event.QueryShapeRoute) || !validQueryShapeCorrection(event.QueryShapeCorrectionStatus) {
				return QueryShapeCaseRecord{}, fmt.Errorf("invalid query-shape terminal event")
			}
			routeFound = true
			record.Route = event.QueryShapeRoute
			record.Correction = event.QueryShapeCorrectionStatus
		case aitrend.DebugEventStream:
			if event.Stream == nil || event.Stream.Type != aitrend.StreamEventDone {
				continue
			}
			if terminalFound || !validTerminalStatus(event.Stream.Status) {
				return QueryShapeCaseRecord{}, fmt.Errorf("invalid stream terminal event")
			}
			terminalFound = true
			record.TerminalStatus = event.Stream.Status
		case aitrend.DebugEventDelivery:
			if deliveryFound || event.Delivery == nil {
				return QueryShapeCaseRecord{}, fmt.Errorf("invalid delivery summary event")
			}
			deliveryFound = true
			record.Delivery = copyQueryShapeDeliverySummary(event.Delivery)
		}
	}
	if !routeFound || !terminalFound || !deliveryFound {
		return QueryShapeCaseRecord{}, fmt.Errorf("controlled trace is missing terminal evidence")
	}
	if err := validateQueryShapeCaseTerminal(record); err != nil {
		return QueryShapeCaseRecord{}, fmt.Errorf("controlled trace terminal evidence is invalid")
	}
	return record, nil
}

func copyQueryShapeDeliverySummary(summary *aitrend.DebugDeliverySummary) *aitrend.DebugDeliverySummary {
	if summary == nil {
		return nil
	}
	copy := *summary
	copy.StatisticsGroupings = append([]aitrend.Dimension(nil), summary.StatisticsGroupings...)
	copy.DraftCurves = append([]aitrend.DebugDraftCurveSummary(nil), summary.DraftCurves...)
	return &copy
}

// DecideQueryShapeAdmission enforces evidence integrity before a human makes
// a role-binding decision. It does not decide the ordinary/cross score; it
// only prevents an incomplete, catalog-drifting, or non-terminal run from
// being represented as an admission pass.
func DecideQueryShapeAdmission(comparison QueryShapeAdmissionComparison, requiredCaseIDs []string) QueryShapeAdmissionDecision {
	if err := validateRequiredQueryShapeCaseIDs(requiredCaseIDs); err != nil {
		return QueryShapeAdmissionDecision{Reason: admissionReason(err)}
	}
	if err := validateQueryShapeEvaluationRecord(comparison.Candidate, requiredCaseIDs); err != nil {
		return QueryShapeAdmissionDecision{Reason: admissionReason(err)}
	}
	if err := validateQueryShapeEvaluationRecord(comparison.Baseline, requiredCaseIDs); err != nil {
		return QueryShapeAdmissionDecision{Reason: admissionReason(err)}
	}
	if comparison.Candidate.PreCatalogSHA256 != comparison.Baseline.PreCatalogSHA256 || comparison.Candidate.PostCatalogSHA256 != comparison.Baseline.PostCatalogSHA256 {
		return QueryShapeAdmissionDecision{Reason: "catalog_mismatch"}
	}
	return QueryShapeAdmissionDecision{Pass: true}
}

func validateRequiredQueryShapeCaseIDs(caseIDs []string) error {
	if len(caseIDs) == 0 || len(caseIDs) > 30 {
		return queryShapeAdmissionError{code: "case_set_invalid"}
	}
	seen := make(map[string]bool, len(caseIDs))
	for _, caseID := range caseIDs {
		if !validQueryShapeCaseID(caseID) || seen[caseID] {
			return queryShapeAdmissionError{code: "case_set_invalid"}
		}
		seen[caseID] = true
	}
	return nil
}

func validateQueryShapeEvaluationRecord(record QueryShapeEvaluationRecord, requiredCaseIDs []string) error {
	if !validBoundedIdentifier(record.Benchmark, 64) || !validRevision(record.APICodeRevision) {
		return queryShapeAdmissionError{code: "run_identity_invalid"}
	}
	if !validSHA256(record.PreCatalogSHA256) || !validSHA256(record.PostCatalogSHA256) {
		return queryShapeAdmissionError{code: "catalog_fingerprint_invalid"}
	}
	if record.PreCatalogSHA256 != record.PostCatalogSHA256 {
		return queryShapeAdmissionError{code: "catalog_changed"}
	}
	if !validQueryShapeProfileIdentity(record.Profile) {
		return queryShapeAdmissionError{code: "profile_identity_invalid"}
	}
	if !record.LangfuseUploadCompleted {
		return queryShapeAdmissionError{code: "langfuse_upload_incomplete"}
	}
	caseByID := make(map[string]QueryShapeCaseRecord, len(record.Cases))
	for _, entry := range record.Cases {
		if !validQueryShapeCaseID(entry.CaseID) || !validQueryShapeRoute(entry.Route) || !validQueryShapeCorrection(entry.Correction) {
			return queryShapeAdmissionError{code: "case_record_invalid"}
		}
		if _, duplicate := caseByID[entry.CaseID]; duplicate {
			return queryShapeAdmissionError{code: "case_record_invalid"}
		}
		caseByID[entry.CaseID] = entry
	}
	if len(caseByID) != len(requiredCaseIDs) {
		return queryShapeAdmissionError{code: "case_record_incomplete"}
	}
	for _, caseID := range requiredCaseIDs {
		entry, exists := caseByID[caseID]
		if !exists {
			return queryShapeAdmissionError{code: "case_record_incomplete"}
		}
		if err := validateQueryShapeCaseTerminal(entry); err != nil {
			return err
		}
	}
	return nil
}

func validQueryShapeRoute(route aitrend.QueryShapeRoute) bool {
	switch route {
	case aitrend.QueryShapeRouteNotAttempted, aitrend.QueryShapeRouteOrdinary, aitrend.QueryShapeRouteAICross, aitrend.QueryShapeRouteRecheckedAICross, aitrend.QueryShapeRouteApplicationFallback, aitrend.QueryShapeRouteUnavailable:
		return true
	default:
		return false
	}
}

func validQueryShapeCorrection(correction aitrend.QueryShapeCorrectionStatus) bool {
	switch correction {
	case aitrend.QueryShapeCorrectionNotNeeded, aitrend.QueryShapeCorrectionAccepted, aitrend.QueryShapeCorrectionRejected, aitrend.QueryShapeCorrectionInvalid, aitrend.QueryShapeCorrectionFailed, aitrend.QueryShapeCorrectionTimedOut:
		return true
	default:
		return false
	}
}

func validateQueryShapeCaseTerminal(entry QueryShapeCaseRecord) error {
	result := Result{
		Events: []aitrend.StreamEvent{{Type: aitrend.StreamEventDone, Status: entry.TerminalStatus}},
		Stats:  aitrend.TrendRunStats{Delivery: entry.Delivery},
	}
	if _, complete, reason := queryShapeDeliveryEvidence(result); !complete {
		return queryShapeAdmissionError{code: reason}
	}
	if entry.CaseID == "B-05" || entry.CaseID == "B-06" {
		verdict := EvaluateQueryShapeBoundaryDelivery(entry.CaseID, result)
		if !verdict.Pass {
			return queryShapeAdmissionError{code: "boundary_delivery_" + verdict.Reason}
		}
	}
	return nil
}

func validQueryShapeProfileIdentity(profile QueryShapeProfileIdentity) bool {
	return validBoundedIdentifier(profile.ID, 64) && validBoundedIdentifier(profile.Version, 128) && validSHA256(profile.SHA256) && validBoundedIdentifier(profile.Model, 128)
}

func validQueryShapeCaseID(value string) bool {
	if len(value) != 4 || value[1] != '-' || value[2] < '0' || value[2] > '9' || value[3] < '0' || value[3] > '9' {
		return false
	}
	return value[0] == 'O' || value[0] == 'X' || value[0] == 'B'
}

func validRevision(value string) bool {
	if len(value) < 7 || len(value) > 64 {
		return false
	}
	for _, character := range value {
		if (character < '0' || character > '9') && (character < 'a' || character > 'f') {
			return false
		}
	}
	return true
}

func validBoundedIdentifier(value string, maximum int) bool {
	if value == "" || len(value) > maximum || strings.TrimSpace(value) != value {
		return false
	}
	for _, character := range value {
		if character >= 'a' && character <= 'z' || character >= 'A' && character <= 'Z' || character >= '0' && character <= '9' || character == '.' || character == '_' || character == '-' {
			continue
		}
		return false
	}
	return true
}

func admissionReason(err error) string {
	var admissionErr queryShapeAdmissionError
	if errors.As(err, &admissionErr) {
		return admissionErr.code
	}
	return "admission_evidence_invalid"
}
