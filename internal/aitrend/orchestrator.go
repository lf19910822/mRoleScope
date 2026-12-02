package aitrend

import (
	"context"
	"encoding/json"
	"time"
)

type IntentAnalyzer func(context.Context, *ContractError) ([]byte, error)
type ToolPlanner func(context.Context, Intent, []ToolCallResult) ([]ToolCall, error)

type Orchestrator struct {
	Analyzer        IntentAnalyzer
	ToolAnalyzer    IntentToolProvider
	Planner         ToolPlanner
	Registry        *ToolRegistry
	MaxDuration     time.Duration
	MaxInputTokens  int
	MaxOutputTokens int
	TokenCounter    func([]byte) int
	Emit            func(StreamEvent) error
	ServiceTags     []ServiceTag
}

type OrchestrationResult struct {
	Intent                     Intent
	AgentResponse              AgentResponse
	AIAttempts                 int
	ToolResults                []ToolCallResult
	Partial                    bool
	Stopped                    bool
	InputTokens                int
	OutputTokens               int
	ReplyQualityWarnings       []string
	ServiceTags                []ServiceTag
	ClassificationStatus       string
	ClassificationInput        int
	ClassificationOutput       int
	ClassificationTime         time.Duration
	QueryShapeRoute            QueryShapeRoute
	QueryShapeCorrectionStatus QueryShapeCorrectionStatus
}

func (orchestrator Orchestrator) Run(ctx context.Context) (OrchestrationResult, error) {
	return orchestrator.run(ctx, "")
}

// RunWithInput applies the request token budget before any model or tool call.
// The input is counted transiently and is never persisted or emitted.
func (orchestrator Orchestrator) RunWithInput(ctx context.Context, input string) (OrchestrationResult, error) {
	if orchestrator.MaxInputTokens <= 0 {
		orchestrator.MaxInputTokens = 12_000
	}
	counter := orchestrator.TokenCounter
	if counter == nil {
		counter = func(data []byte) int { return (len(data) + 3) / 4 }
	}
	if counter([]byte(input)) > orchestrator.MaxInputTokens {
		return OrchestrationResult{}, &ContractError{Code: ErrorLimitExceeded, Field: "input_tokens", Message: "request token budget exceeded"}
	}
	return orchestrator.run(ctx, input)
}

func (orchestrator Orchestrator) run(ctx context.Context, input string) (OrchestrationResult, error) {
	if orchestrator.Registry == nil || (orchestrator.ToolAnalyzer == nil && (orchestrator.Analyzer == nil || orchestrator.Planner == nil)) {
		return OrchestrationResult{}, &ContractError{Code: ErrorConfigurationFailure, Message: "orchestrator is not configured"}
	}
	if len(orchestrator.ServiceTags) > 0 {
		normalized, err := NormalizeServiceTags(orchestrator.ServiceTags)
		if err != nil {
			return OrchestrationResult{}, err
		}
		orchestrator.ServiceTags = normalized
	}
	if orchestrator.MaxDuration <= 0 {
		orchestrator.MaxDuration = 2 * time.Minute
	}
	if orchestrator.MaxInputTokens <= 0 {
		orchestrator.MaxInputTokens = 12_000
	}
	if orchestrator.MaxOutputTokens <= 0 {
		orchestrator.MaxOutputTokens = 16_000
	}
	if orchestrator.TokenCounter == nil {
		orchestrator.TokenCounter = func(data []byte) int { return (len(data) + 3) / 4 }
	}
	ctx, cancel := context.WithTimeout(ctx, orchestrator.MaxDuration)
	defer cancel()
	ctx = withServiceTags(ctx, orchestrator.ServiceTags)
	if orchestrator.ToolAnalyzer != nil {
		return orchestrator.runToolSession(ctx, input)
	}
	var correction *ContractError
	var intent Intent
	var agentResponse AgentResponse
	attemptsUsed := 0
	for attempt := 1; attempt <= MaxAIAttempts; attempt++ {
		attemptsUsed = attempt
		modelOperation := string(ToolAnalyzeIntent)
		if err := orchestrator.emit(StreamEvent{Type: StreamEventOperation, Status: StreamRunning, Tool: modelOperation}); err != nil {
			return OrchestrationResult{AIAttempts: attempt}, err
		}
		encoded, err := orchestrator.Analyzer(ctx, correction)
		if err != nil {
			_ = orchestrator.emit(StreamEvent{
				Type:   StreamEventOperation,
				Status: StreamFailed,
				Tool:   modelOperation,
				Error:  safeErrorFrom(err),
			})
			if ctx.Err() != nil {
				return OrchestrationResult{AIAttempts: attempt, Stopped: true}, ctx.Err()
			}
			return OrchestrationResult{AIAttempts: attempt}, err
		}
		if orchestrator.TokenCounter(encoded) > orchestrator.MaxOutputTokens {
			limitErr := &ContractError{Code: ErrorLimitExceeded, Field: "ai_output_tokens", Message: "AI output token budget exceeded"}
			_ = orchestrator.emit(StreamEvent{
				Type:   StreamEventOperation,
				Status: StreamFailed,
				Tool:   modelOperation,
				Error:  safeErrorFrom(limitErr),
			})
			return OrchestrationResult{AIAttempts: attempt}, limitErr
		}
		if err := orchestrator.emit(StreamEvent{Type: StreamEventOperation, Status: StreamCompleted, Tool: modelOperation}); err != nil {
			return OrchestrationResult{AIAttempts: attempt}, err
		}
		agentResponse, err = DecodeModelAgentResponse(encoded)
		if err == nil {
			if agentResponse.TrendIntent == nil {
				return OrchestrationResult{AgentResponse: agentResponse, AIAttempts: attemptsUsed}, nil
			}
			intent = *agentResponse.TrendIntent
			if debugErr := recordDebug(ctx, DebugTraceEvent{Type: DebugEventFinalIntent, Intent: &intent}); debugErr != nil {
				return OrchestrationResult{Intent: intent, AgentResponse: agentResponse, AIAttempts: attemptsUsed}, debugErr
			}
			break
		}
		contractErr, ok := err.(*ContractError)
		if !ok {
			return OrchestrationResult{AIAttempts: attempt}, err
		}
		_ = orchestrator.emit(StreamEvent{Type: StreamEventValidation, Status: StreamRunning, Error: safeErrorFrom(contractErr)})
		correction = contractErr
		if attempt == MaxAIAttempts {
			return OrchestrationResult{AIAttempts: attempt}, contractErr
		}
	}

	calls, err := orchestrator.Planner(ctx, intent, nil)
	if err != nil {
		return OrchestrationResult{Intent: intent, AgentResponse: agentResponse, AIAttempts: attemptsUsed}, err
	}
	if len(calls) > MaxToolCalls {
		return OrchestrationResult{Intent: intent, AgentResponse: agentResponse, AIAttempts: attemptsUsed}, &ContractError{Code: ErrorLimitExceeded, Field: "tool_calls", Message: "tool call limit exceeded"}
	}
	results := make([]ToolCallResult, 0, len(calls))
	partial := false
	for _, call := range calls {
		if ctx.Err() != nil {
			return OrchestrationResult{Intent: intent, AgentResponse: agentResponse, AIAttempts: attemptsUsed, ToolResults: results, Partial: true, Stopped: true}, ctx.Err()
		}
		if err := orchestrator.emit(StreamEvent{Type: StreamEventOperation, Status: StreamRunning, Tool: string(call.Name), Params: call.Params}); err != nil {
			return OrchestrationResult{Intent: intent, AgentResponse: agentResponse, AIAttempts: attemptsUsed, ToolResults: results, Partial: true}, err
		}
		result, callErr := orchestrator.Registry.Call(ctx, call)
		if callErr != nil {
			partial = true
			result.SafeError = safeErrorFrom(callErr)
			result.Available = false
			_ = orchestrator.emit(StreamEvent{Type: StreamEventOperation, Status: StreamFailed, Tool: string(call.Name), Params: call.Params, Error: result.SafeError})
		} else {
			if result.Name == ToolBatchTrendSummary {
				result.SafeError = batchTrendPayloadFailure(result.Payload)
				if result.SafeError == nil {
					result.SafeError = batchTrendPayloadPartialFailure(result.Payload)
				}
				if result.SafeError == nil && batchTrendPayloadHasItemErrors(result.Payload) {
					partial = true
				}
			}
			if result.Name == ToolRankTrendValues {
				result.SafeError = rankedTrendPayloadFailure(result.Payload)
			}
			if orchestrator.TokenCounter(result.Payload) > orchestrator.MaxOutputTokens {
				partial = true
				result.SafeError = &SafeError{Code: ErrorLimitExceeded, Field: "tool_output_tokens", Message: "tool output exceeded budget"}
				result.Available = false
			}
			if result.SafeError != nil {
				partial = true
			}
			status := StreamCompleted
			if result.SafeError != nil {
				status = StreamFailed
			}
			_ = orchestrator.emit(StreamEvent{Type: StreamEventOperation, Status: status, Tool: string(call.Name), Params: call.Params, Error: result.SafeError})
		}
		results = append(results, result)
		if ctx.Err() != nil {
			return OrchestrationResult{Intent: intent, AgentResponse: agentResponse, AIAttempts: attemptsUsed, ToolResults: results, Partial: true, Stopped: true}, ctx.Err()
		}
	}
	return OrchestrationResult{Intent: intent, AgentResponse: agentResponse, AIAttempts: attemptsUsed, ToolResults: results, Partial: partial}, nil
}

func (orchestrator Orchestrator) runToolSession(ctx context.Context, query string) (OrchestrationResult, error) {
	if orchestrator.ToolAnalyzer == nil || orchestrator.Registry == nil {
		return OrchestrationResult{}, &ContractError{Code: ErrorConfigurationFailure, Message: "tool analyzer is not configured"}
	}
	result := OrchestrationResult{ServiceTags: append([]ServiceTag(nil), orchestrator.ServiceTags...)}
	history := make([]ToolConversation, 0)
	var correction *ContractError
	correctionAttempts := 0
	toolCallsUsed := 0
	modelToolLimit := MaxToolCalls - 1 // reserve the final registry call for draft validation
	phase := AgentTurnPhasePlanning
	if len(orchestrator.ServiceTags) > 0 && !serviceTagsContain(orchestrator.ServiceTags, ServiceTagTrend) {
		phase = AgentTurnPhaseFinalDelivery
	}
	// The turn bound is independent from the tool limit so a malformed provider
	// cannot loop forever while never producing executable planning work or a
	// final Agent response.
	for modelTurns := 0; modelTurns < MaxToolCalls+MaxAIAttempts+5; modelTurns++ {
		if ctx.Err() != nil {
			result.Partial = true
			result.Stopped = true
			return result, ctx.Err()
		}
		if result.AIAttempts == 0 {
			result.AIAttempts = 1
		}
		modelOperation := string(ToolAnalyzeIntent)
		if err := orchestrator.emit(StreamEvent{Type: StreamEventOperation, Status: StreamRunning, Tool: modelOperation}); err != nil {
			return result, err
		}
		if phase == AgentTurnPhasePlanning {
			turn, err := orchestrator.ToolAnalyzer.PlanTrendTools(ctx, query, correction, history)
			result.InputTokens += turn.InputTokens
			result.OutputTokens += turn.OutputTokens
			if err != nil {
				if isRetryableToolSessionContract(err) {
					if emitErr := orchestrator.emit(StreamEvent{Type: StreamEventOperation, Status: StreamCompleted, Tool: modelOperation}); emitErr != nil {
						return result, emitErr
					}
				}
				if retry, retryErr := orchestrator.retryToolSessionContract(ctx, &result, &correction, &correctionAttempts, AgentTurnPhasePlanning, err); retry {
					continue
				} else if retryErr != nil {
					return result, retryErr
				}
				_ = orchestrator.emit(StreamEvent{Type: StreamEventOperation, Status: StreamFailed, Tool: modelOperation, Error: safeErrorFrom(err)})
				if ctx.Err() != nil {
					result.Partial = true
					result.Stopped = true
					return result, ctx.Err()
				}
				return result, err
			}
			if err := orchestrator.emit(StreamEvent{Type: StreamEventOperation, Status: StreamCompleted, Tool: modelOperation}); err != nil {
				return result, err
			}
			if len(turn.ToolCalls) == 0 {
				contractErr := planningContractError(ErrorMissingField, "tool_calls", "AI planning must return tool calls")
				if retry, retryErr := orchestrator.retryToolSessionContract(ctx, &result, &correction, &correctionAttempts, AgentTurnPhasePlanning, contractErr); retry {
					continue
				} else {
					return result, retryErr
				}
			}
			if toolCallsUsed >= modelToolLimit {
				return result, &ContractError{Code: ErrorLimitExceeded, Field: "tool_calls", Message: "tool call limit exceeded before trend evidence", Phase: AgentTurnPhasePlanning}
			}
			exchange, callsUsed, exhausted, toolErr := orchestrator.executePlanningToolCalls(ctx, turn.ToolCalls, toolCallsUsed, modelToolLimit, &result)
			toolCallsUsed = callsUsed
			if toolErr != nil {
				return result, toolErr
			}
			history = append(history, exchange)
			correction = nil
			if historyHasTrendEvidence(history) {
				phase = AgentTurnPhaseFinalDelivery
				continue
			}
			if exhausted {
				return result, &ContractError{Code: ErrorLimitExceeded, Field: "tool_calls", Message: "tool call limit exceeded before trend evidence", Phase: AgentTurnPhasePlanning}
			}
			continue
		}

		turn, err := orchestrator.ToolAnalyzer.FinalizeAgent(ctx, query, correction, history)
		result.InputTokens += turn.InputTokens
		result.OutputTokens += turn.OutputTokens
		if err != nil {
			if isRetryableToolSessionContract(err) {
				if emitErr := orchestrator.emit(StreamEvent{Type: StreamEventOperation, Status: StreamCompleted, Tool: modelOperation}); emitErr != nil {
					return result, emitErr
				}
			}
			if retry, retryErr := orchestrator.retryToolSessionContract(ctx, &result, &correction, &correctionAttempts, AgentTurnPhaseFinalDelivery, err); retry {
				continue
			} else if retryErr != nil {
				return result, retryErr
			}
			_ = orchestrator.emit(StreamEvent{Type: StreamEventOperation, Status: StreamFailed, Tool: modelOperation, Error: safeErrorFrom(err)})
			if ctx.Err() != nil {
				result.Partial = true
				result.Stopped = true
				return result, ctx.Err()
			}
			return result, err
		}
		if err := orchestrator.emit(StreamEvent{Type: StreamEventOperation, Status: StreamCompleted, Tool: modelOperation}); err != nil {
			return result, err
		}
		if len(turn.Intent) == 0 {
			contractErr := finalDeliveryContractError(ErrorMissingField, "model_response", "AI final delivery is empty")
			if retry, retryErr := orchestrator.retryToolSessionContract(ctx, &result, &correction, &correctionAttempts, AgentTurnPhaseFinalDelivery, contractErr); retry {
				continue
			} else {
				return result, retryErr
			}
		}
		if orchestrator.TokenCounter(turn.Intent) > orchestrator.MaxOutputTokens {
			return result, &ContractError{Code: ErrorLimitExceeded, Field: "ai_output_tokens", Message: "AI output token budget exceeded", Phase: AgentTurnPhaseFinalDelivery}
		}
		agentResponse, decodeErr := DecodeModelAgentResponse(turn.Intent)
		if decodeErr != nil {
			if len(history) == 0 && !serviceTagsContain(orchestrator.ServiceTags, ServiceTagTrend) {
				if contractErr, ok := decodeErr.(*ContractError); ok && recoverInitialAgentContract(contractErr) {
					result.AgentResponse = AgentResponse{ContractVersion: AgentContractVersionV1, ResponseModes: []ResponseMode{ResponseModeGuidance}}
					return result, nil
				}
			}
			if retry, retryErr := orchestrator.retryToolSessionContract(ctx, &result, &correction, &correctionAttempts, AgentTurnPhaseFinalDelivery, decodeErr); retry {
				continue
			} else {
				return result, retryErr
			}
		}
		if len(orchestrator.ServiceTags) > 0 {
			expectedModes, modeErr := ResponseModesFromServiceTags(orchestrator.ServiceTags)
			if modeErr != nil {
				return result, modeErr
			}
			if serviceTagsContain(orchestrator.ServiceTags, ServiceTagTrend) && agentResponse.TrendIntent == nil {
				contractErr := finalDeliveryContractError(ErrorMissingField, "trend_intent", "trend service tag requires a trend Intent")
				if retry, retryErr := orchestrator.retryToolSessionContract(ctx, &result, &correction, &correctionAttempts, AgentTurnPhaseFinalDelivery, contractErr); retry {
					continue
				} else {
					return result, retryErr
				}
			}
			if !serviceTagsContain(orchestrator.ServiceTags, ServiceTagTrend) {
				agentResponse.TrendIntent = nil
			}
			agentResponse.ResponseModes = expectedModes
		}
		if agentResponse.TrendIntent == nil {
			result.AgentResponse = agentResponse
			return result, nil
		}
		if !historyHasTrendEvidence(history) {
			return result, finalDeliveryContractError(ErrorInvalidCombination, "model_response", "trend final delivery requires trend evidence")
		}
		result.AgentResponse = agentResponse
		result.Intent = *agentResponse.TrendIntent
		if debugErr := recordDebug(ctx, DebugTraceEvent{Type: DebugEventFinalIntent, Phase: AgentTurnPhaseFinalDelivery, Intent: &result.Intent}); debugErr != nil {
			return result, debugErr
		}
		return result, nil
	}
	return result, &ContractError{Code: ErrorLimitExceeded, Field: "model_turns", Message: "AI model turn limit exceeded"}
}

func (orchestrator Orchestrator) retryToolSessionContract(ctx context.Context, result *OrchestrationResult, correction **ContractError, attempts *int, phase AgentTurnPhase, err error) (bool, error) {
	contractErr, ok := err.(*ContractError)
	if !ok || !isRetryableToolSessionContract(contractErr) {
		return false, nil
	}
	copy := *contractErr
	copy.Phase = phase
	contractErr = &copy
	_ = orchestrator.emit(StreamEvent{Type: StreamEventValidation, Status: StreamRunning, Error: safeErrorFrom(contractErr)})
	if debugErr := recordDebug(ctx, DebugTraceEvent{Type: DebugEventValidation, Phase: phase, Error: safeErrorFrom(contractErr)}); debugErr != nil {
		return false, debugErr
	}
	(*attempts)++
	if *attempts >= MaxAIAttempts {
		result.AIAttempts = MaxAIAttempts
		return false, contractErr
	}
	result.AIAttempts = *attempts + 1
	*correction = contractErr
	return true, nil
}

func isRetryableToolSessionContract(err error) bool {
	contractErr, ok := err.(*ContractError)
	return ok && recoverInitialAgentContract(contractErr)
}

func (orchestrator Orchestrator) executePlanningToolCalls(ctx context.Context, calls []ToolCall, toolCallsUsed, modelToolLimit int, result *OrchestrationResult) (ToolConversation, int, bool, error) {
	exchange := ToolConversation{Calls: append([]ToolCall(nil), calls...)}
	exhausted := false
	for callIndex, call := range calls {
		contractErr := validateModelToolCallContract(call)
		eventParams := call.Params
		if call.Name == ToolCrossStatistics || contractErr != nil {
			eventParams = nil
		}
		toolCallsUsed++
		if toolCallsUsed > modelToolLimit {
			exhausted = true
			result.Partial = true
			toolResult := ToolCallResult{Name: call.Name, CallNumber: toolCallsUsed, Available: false, SafeError: &SafeError{Code: ErrorLimitExceeded, Field: "tool_calls", Message: "tool call limit exceeded"}}
			exchange.Results = append(exchange.Results, toolResult)
			result.ToolResults = append(result.ToolResults, toolResult)
			exchange.Calls[callIndex].Params = json.RawMessage(`{}`)
			if err := recordDebug(ctx, DebugTraceEvent{Type: DebugEventToolResult, Phase: AgentTurnPhasePlanning, Tool: string(call.Name), Status: string(StreamFailed), Params: debugJSON(eventParams), Error: toolResult.SafeError}); err != nil {
				return exchange, toolCallsUsed, exhausted, err
			}
			continue
		}
		if err := recordDebug(ctx, DebugTraceEvent{Type: DebugEventToolCall, Phase: AgentTurnPhasePlanning, Tool: string(call.Name), Params: debugJSON(eventParams)}); err != nil {
			return exchange, toolCallsUsed, exhausted, err
		}
		var toolResult ToolCallResult
		var callErr error
		if contractErr == nil {
			if err := orchestrator.emit(StreamEvent{Type: StreamEventOperation, Status: StreamRunning, Tool: string(call.Name), Params: eventParams}); err != nil {
				return exchange, toolCallsUsed, exhausted, err
			}
		}
		if contractErr != nil {
			toolResult = ToolCallResult{Name: call.Name, CallNumber: toolCallsUsed, Available: false, SafeError: safeErrorFrom(contractErr)}
			callErr = contractErr
			_ = orchestrator.emit(StreamEvent{Type: StreamEventValidation, Status: StreamRunning, Tool: string(call.Name), Error: toolResult.SafeError})
		} else {
			toolResult, callErr = orchestrator.Registry.Call(ctx, call)
		}
		if callErr != nil {
			if call.Name == ToolCrossStatistics || contractErr != nil {
				exchange.Calls[callIndex].Params = json.RawMessage(`{}`)
			}
			if !isModelToolContractError(callErr) {
				result.Partial = true
			}
			toolResult.SafeError = safeErrorFrom(callErr)
			toolResult.Available = false
			if isModelToolContractError(callErr) {
				_ = orchestrator.emit(StreamEvent{Type: StreamEventValidation, Status: StreamRunning, Tool: string(call.Name), Error: toolResult.SafeError})
			}
			if contractErr == nil {
				_ = orchestrator.emit(StreamEvent{Type: StreamEventOperation, Status: StreamFailed, Tool: string(call.Name), Params: eventParams, Error: toolResult.SafeError})
			}
		} else {
			if orchestrator.TokenCounter(toolResult.Payload) > orchestrator.MaxOutputTokens {
				toolResult.SafeError = &SafeError{Code: ErrorLimitExceeded, Field: "tool_output_tokens", Message: "tool output exceeded budget"}
				toolResult.Available = false
				result.Partial = true
			}
			if toolResult.Name == ToolBatchTrendSummary {
				if toolResult.SafeError == nil {
					toolResult.SafeError = batchTrendPayloadFailure(toolResult.Payload)
				}
				if toolResult.SafeError == nil {
					toolResult.SafeError = batchTrendPayloadPartialFailure(toolResult.Payload)
				}
				if toolResult.SafeError != nil || batchTrendPayloadHasItemErrors(toolResult.Payload) {
					result.Partial = true
				}
			}
			if toolResult.Name == ToolRankTrendValues {
				if toolResult.SafeError == nil {
					toolResult.SafeError = rankedTrendPayloadFailure(toolResult.Payload)
				}
				if toolResult.SafeError != nil {
					result.Partial = true
				}
			}
			status := StreamCompleted
			if toolResult.SafeError != nil {
				status = StreamFailed
			}
			_ = orchestrator.emit(StreamEvent{Type: StreamEventOperation, Status: status, Tool: string(call.Name), Params: eventParams, Error: toolResult.SafeError})
		}
		exchange.Results = append(exchange.Results, toolResult)
		result.ToolResults = append(result.ToolResults, toolResult)
		debugResult := DebugTraceEvent{Type: DebugEventToolResult, Phase: AgentTurnPhasePlanning, Tool: string(call.Name), Params: debugJSON(eventParams), Result: debugJSON(toolResult.Payload), Status: string(StreamCompleted), Error: toolResult.SafeError}
		if callErr != nil {
			debugResult.Status = string(StreamFailed)
		}
		if err := recordDebug(ctx, debugResult); err != nil {
			return exchange, toolCallsUsed, exhausted, err
		}
		if toolCallsUsed >= modelToolLimit {
			exhausted = true
		}
		if ctx.Err() != nil {
			result.Partial = true
			result.Stopped = true
			return exchange, toolCallsUsed, exhausted, ctx.Err()
		}
	}
	return exchange, toolCallsUsed, exhausted, nil
}

func recoverInitialAgentContract(err *ContractError) bool {
	if err == nil {
		return false
	}
	switch err.Code {
	case ErrorInvalidJSON, ErrorInvalidEnum, ErrorInvalidCombination, ErrorMissingField:
		return true
	default:
		return false
	}
}

func historyHasTrendEvidence(history []ToolConversation) bool {
	for _, exchange := range history {
		for index, call := range exchange.Calls {
			if index >= len(exchange.Results) {
				continue
			}
			result := exchange.Results[index]
			if !result.Available {
				continue
			}
			switch call.Name {
			case ToolBatchTrendSummary:
				if batchTrendPayloadHasUsableSummary(result.Payload) {
					return true
				}
			case ToolRankTrendValues, ToolReadTrendSummary:
				if result.SafeError == nil {
					return true
				}
			}
		}
	}
	return false
}

func batchTrendPayloadHasUsableSummary(payload json.RawMessage) bool {
	var summaries []summaryToolResponse
	if json.Unmarshal(payload, &summaries) != nil {
		return false
	}
	for _, summary := range summaries {
		if summary.Error == nil {
			return true
		}
	}
	return false
}

func historyHasModelToolFailure(history []ToolConversation) bool {
	if len(history) == 0 {
		return false
	}
	last := history[len(history)-1]
	for _, result := range last.Results {
		if result.SafeError != nil && isModelToolContractError(&ContractError{Code: result.SafeError.Code}) {
			return true
		}
	}
	return false
}

func isModelToolContractError(err error) bool {
	contractErr, ok := err.(*ContractError)
	if !ok {
		return false
	}
	switch contractErr.Code {
	case ErrorInvalidJSON, ErrorMissingField, ErrorInvalidEnum, ErrorInvalidCombination, ErrorInvalidValue, ErrorUnavailableValue:
		return true
	default:
		return false
	}
}

func batchTrendPayloadFailure(payload json.RawMessage) *SafeError {
	var summaries []summaryToolResponse
	if err := json.Unmarshal(payload, &summaries); err != nil {
		return nil
	}
	var firstError *SafeError
	for _, summary := range summaries {
		if summary.Error == nil {
			// A batch may contain unavailable values alongside usable summaries.
			// Keep the usable rows available to the planner and let it filter the
			// individual failed candidates from the draft.
			return nil
		}
		if firstError == nil {
			firstError = summary.Error
		}
	}
	if firstError != nil {
		return firstError
	}
	return &SafeError{Code: ErrorBackendFailure, Field: "summaries", Message: "trend summary batch returned no usable result"}
}

func batchTrendPayloadHasItemErrors(payload json.RawMessage) bool {
	var summaries []summaryToolResponse
	if err := json.Unmarshal(payload, &summaries); err != nil {
		return false
	}
	for _, summary := range summaries {
		if summary.Error != nil {
			return true
		}
	}
	return false
}

func batchTrendPayloadPartialFailure(payload json.RawMessage) *SafeError {
	var summaries []summaryToolResponse
	if err := json.Unmarshal(payload, &summaries); err != nil {
		return nil
	}
	var firstError *SafeError
	hasUsable := false
	for _, summary := range summaries {
		if summary.Error == nil {
			hasUsable = true
			continue
		}
		if firstError == nil {
			firstError = summary.Error
		}
	}
	if hasUsable {
		return firstError
	}
	return nil
}

func rankedTrendPayloadFailure(payload json.RawMessage) *SafeError {
	var response rankedTrendValuesResponse
	if err := json.Unmarshal(payload, &response); err != nil || len(response.FailedValues) == 0 {
		return nil
	}
	return &SafeError{Code: ErrorBackendFailure, Field: "ranked_values", Message: "部分趋势候选读取失败"}
}

func (orchestrator Orchestrator) emit(event StreamEvent) error {
	if orchestrator.Emit == nil {
		return nil
	}
	return orchestrator.Emit(event)
}

func safeErrorFrom(err error) *SafeError {
	if contractErr, ok := err.(*ContractError); ok {
		return &SafeError{Code: contractErr.Code, Field: contractErr.Field, Message: contractErr.Message}
	}
	return &SafeError{Code: ErrorBackendFailure, Message: "tool execution failed"}
}

func MarshalIntent(intent Intent) ([]byte, error) { return json.Marshal(intent) }
