package aitrend

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
)

// DebugTraceSink receives bounded, operator-only diagnostic records. It is
// intentionally separate from AuditStore: debug records are streamed for a
// controlled run and are never persisted as production audit data.
type DebugTraceSink interface {
	Record(DebugTraceEvent) error
}

type DebugTraceEvent struct {
	Sequence                   int                        `json:"sequence"`
	Type                       string                     `json:"type"`
	Phase                      AgentTurnPhase             `json:"phase,omitempty"`
	Operation                  string                     `json:"operation,omitempty"`
	Status                     string                     `json:"status,omitempty"`
	Tool                       string                     `json:"tool,omitempty"`
	Params                     json.RawMessage            `json:"params,omitempty"`
	Result                     json.RawMessage            `json:"result,omitempty"`
	Body                       json.RawMessage            `json:"body,omitempty"`
	HTTPStatus                 int                        `json:"http_status,omitempty"`
	Error                      *SafeError                 `json:"error,omitempty"`
	Intent                     *Intent                    `json:"intent,omitempty"`
	Draft                      *Draft                     `json:"draft,omitempty"`
	Stream                     *StreamEvent               `json:"stream,omitempty"`
	TraceID                    string                     `json:"trace_id,omitempty"`
	TraceURL                   string                     `json:"trace_url,omitempty"`
	ExportStatus               string                     `json:"upload_status,omitempty"`
	ExportErrorCode            string                     `json:"upload_error_code,omitempty"`
	QueryShapeRoute            QueryShapeRoute            `json:"query_shape_route,omitempty"`
	QueryShapeCorrectionStatus QueryShapeCorrectionStatus `json:"query_shape_correction_status,omitempty"`
	QueryShapeProfile          string                     `json:"query_shape_profile,omitempty"`
	ModelProfileID             string                     `json:"model_profile_id,omitempty"`
	ModelProfileVersion        string                     `json:"model_profile_version,omitempty"`
	ModelProfileModel          string                     `json:"model_profile_model,omitempty"`
	ModelProfileSHA256         string                     `json:"model_profile_sha256,omitempty"`
	InputTokens                int                        `json:"input_tokens,omitempty"`
	OutputTokens               int                        `json:"output_tokens,omitempty"`
	Delivery                   *DebugDeliverySummary      `json:"delivery,omitempty"`
}

// DebugDeliverySummary is the final, redacted delivery fact used by DEBUG
// review and controlled evaluation. It deliberately records only bounded
// enums and counts; it never contains question text, formal values, model
// content, JD material, transport data, or a Langfuse trace identity.
type DebugDeliverySummary struct {
	FinalStatus             StreamStatus             `json:"final_status"`
	Limitation              CrossFallbackLimitation  `json:"limitation,omitempty"`
	CrossStatisticsExecuted bool                     `json:"cross_statistics_executed"`
	StatisticsGroupings     []Dimension              `json:"statistics_groupings,omitempty"`
	DraftCurves             []DebugDraftCurveSummary `json:"draft_curves,omitempty"`
}

// DebugDraftCurveSummary aggregates delivered curve semantics without
// retaining a label, formal value, sub-query identifier, or explanation.
type DebugDraftCurveSummary struct {
	Dimension Dimension              `json:"dimension"`
	Source    PresentationSourceKind `json:"source"`
	Count     int                    `json:"count"`
}

const (
	DebugEventStream        = "stream_event"
	DebugEventModelRequest  = "model_request"
	DebugEventModelResponse = "model_response"
	DebugEventToolCall      = "tool_call"
	DebugEventToolResult    = "tool_result"
	DebugEventValidation    = "validation"
	DebugEventFinalIntent   = "final_intent"
	DebugEventDraft         = "draft"
	DebugEventTerminal      = "terminal"
	DebugEventTraceLink     = "trace_link"
	DebugEventQueryShape    = "query_shape"
	DebugEventDelivery      = "delivery_summary"
)

const debugProviderBodyLimit = 4 << 20

type debugTraceContextKey struct{}

func withDebugTrace(ctx context.Context, sink DebugTraceSink) context.Context {
	if sink == nil {
		return ctx
	}
	return context.WithValue(ctx, debugTraceContextKey{}, sink)
}

func debugTraceFromContext(ctx context.Context) DebugTraceSink {
	if ctx == nil {
		return nil
	}
	sink, _ := ctx.Value(debugTraceContextKey{}).(DebugTraceSink)
	return sink
}

func recordDebug(ctx context.Context, event DebugTraceEvent) error {
	if sink := debugTraceFromContext(ctx); sink != nil {
		return sink.Record(event)
	}
	return nil
}

func debugJSON(data []byte) json.RawMessage {
	if json.Valid(data) {
		return append(json.RawMessage(nil), data...)
	}
	encoded, _ := json.Marshal(string(data))
	return encoded
}

// DebugTraceRecorder adds ordering and hard bounds to an operator stream.
// The callback must not log or persist the event implicitly.
type DebugTraceRecorder struct {
	mu        sync.Mutex
	emit      func(DebugTraceEvent) error
	maxEvents int
	maxBytes  int
	sequence  int
	bytes     int
}

func NewDebugTraceRecorder(emit func(DebugTraceEvent) error, maxEvents, maxBytes int) (*DebugTraceRecorder, error) {
	if emit == nil || maxEvents < 1 || maxBytes < 1 {
		return nil, fmt.Errorf("invalid debug trace limits")
	}
	return &DebugTraceRecorder{emit: emit, maxEvents: maxEvents, maxBytes: maxBytes}, nil
}

func (recorder *DebugTraceRecorder) Record(event DebugTraceEvent) error {
	if recorder == nil {
		return fmt.Errorf("debug trace recorder is unavailable")
	}
	recorder.mu.Lock()
	defer recorder.mu.Unlock()
	event.Sequence = recorder.sequence + 1
	event.Params = redactDebugJSON(event.Params)
	event.Result = redactDebugJSON(event.Result)
	event.Body = redactDebugJSON(event.Body)
	event.QueryShapeProfile = boundedProfileIdentity(event.QueryShapeProfile, 64)
	event.ModelProfileID = boundedProfileIdentity(event.ModelProfileID, 64)
	event.ModelProfileVersion = boundedProfileIdentity(event.ModelProfileVersion, 128)
	event.ModelProfileModel = boundedProfileIdentity(event.ModelProfileModel, 128)
	event.ModelProfileSHA256 = boundedProfileIdentity(event.ModelProfileSHA256, 64)
	event.Delivery = sanitizeDebugDeliverySummary(event.Delivery)
	if event.InputTokens < 0 {
		event.InputTokens = 0
	}
	if event.OutputTokens < 0 {
		event.OutputTokens = 0
	}
	if event.Stream != nil {
		stream := *event.Stream
		stream.Params = redactDebugJSON(stream.Params)
		event.Stream = &stream
	}
	encoded, err := json.Marshal(event)
	if err != nil {
		return err
	}
	if event.Sequence > recorder.maxEvents || recorder.bytes+len(encoded) > recorder.maxBytes {
		return &ContractError{Code: ErrorLimitExceeded, Field: "debug_trace", Message: "debug trace limit exceeded"}
	}
	if err := recorder.emit(event); err != nil {
		return err
	}
	recorder.sequence = event.Sequence
	recorder.bytes += len(encoded)
	return nil
}

func sanitizeDebugDeliverySummary(summary *DebugDeliverySummary) *DebugDeliverySummary {
	if summary == nil || !isDebugTerminalStatus(summary.FinalStatus) {
		return nil
	}
	result := &DebugDeliverySummary{
		FinalStatus:             summary.FinalStatus,
		CrossStatisticsExecuted: summary.CrossStatisticsExecuted,
	}
	if validCrossFallbackLimitation(summary.Limitation) {
		result.Limitation = summary.Limitation
	}
	seenGroupings := make(map[Dimension]bool, len(summary.StatisticsGroupings))
	for _, dimension := range summary.StatisticsGroupings {
		if !isSupportedTrendDimension(dimension) || seenGroupings[dimension] || len(result.StatisticsGroupings) >= len(supportedTrendDimensionsV1) {
			continue
		}
		seenGroupings[dimension] = true
		result.StatisticsGroupings = append(result.StatisticsGroupings, dimension)
	}
	curveCount := 0
	for _, curve := range summary.DraftCurves {
		if !isSupportedTrendDimension(curve.Dimension) || (curve.Source != PresentationSourceDirect && curve.Source != PresentationSourceRanking) || curve.Count < 1 || curve.Count > MaxCurves || curveCount+curve.Count > MaxCurves {
			continue
		}
		curveCount += curve.Count
		result.DraftCurves = append(result.DraftCurves, DebugDraftCurveSummary{
			Dimension: curve.Dimension,
			Source:    curve.Source,
			Count:     curve.Count,
		})
	}
	return result
}

func cloneDebugDeliverySummary(summary *DebugDeliverySummary) *DebugDeliverySummary {
	copy := sanitizeDebugDeliverySummary(summary)
	if copy == nil {
		return nil
	}
	copy.StatisticsGroupings = append([]Dimension(nil), copy.StatisticsGroupings...)
	copy.DraftCurves = append([]DebugDraftCurveSummary(nil), copy.DraftCurves...)
	return copy
}

func isDebugTerminalStatus(status StreamStatus) bool {
	return status == StreamSuccess || status == StreamPartial || status == StreamFailure || status == StreamStopped
}

func validCrossFallbackLimitation(limitation CrossFallbackLimitation) bool {
	switch limitation {
	case CrossFallbackUnsupportedUnion, CrossFallbackUnavailableStatistics, CrossFallbackPartialGroupFailure, CrossFallbackUnverifiedScope:
		return true
	default:
		return false
	}
}

func boundedProfileIdentity(value string, maximum int) string {
	value = strings.TrimSpace(value)
	if len(value) > maximum {
		return ""
	}
	return value
}

var debugSecretKeys = map[string]struct{}{
	"authorization": {}, "api_key": {}, "apikey": {}, "token": {}, "access_token": {},
	"password": {}, "secret": {}, "secret_key": {}, "database_url": {}, "invite_code": {},
}

func redactDebugJSON(data json.RawMessage) json.RawMessage {
	if len(data) == 0 {
		return nil
	}
	var value any
	if json.Unmarshal(data, &value) != nil {
		return nil
	}
	redactDebugValue(value)
	encoded, err := json.Marshal(value)
	if err != nil {
		return nil
	}
	return encoded
}

func redactDebugValue(value any) {
	switch object := value.(type) {
	case map[string]any:
		for key, child := range object {
			if _, secret := debugSecretKeys[strings.ToLower(strings.TrimSpace(key))]; secret {
				object[key] = "<REDACTED>"
				continue
			}
			redactDebugValue(child)
		}
	case []any:
		for _, child := range object {
			redactDebugValue(child)
		}
	}
}
