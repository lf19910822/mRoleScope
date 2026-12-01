package aitrend

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"
)

// scriptedToolTurn is a test-only malformed provider payload. Production code
// uses the mutually exclusive ToolPlanningTurn and FinalAgentTurn contracts.
type scriptedToolTurn struct {
	Intent       json.RawMessage
	ToolCalls    []ToolCall
	InputTokens  int
	OutputTokens int
}

func TestOrchestratorRetriesOnlyInvalidIntent(t *testing.T) {
	valid, err := json.Marshal(validIntent())
	if err != nil {
		t.Fatal(err)
	}
	callCount := 0
	registry, err := NewToolRegistry([]ToolDefinition{{Name: ToolRankValues, Handler: func(context.Context, json.RawMessage) (json.RawMessage, error) {
		return json.RawMessage(`{"ok":true}`), nil
	}}})
	if err != nil {
		t.Fatal(err)
	}
	orchestrator := Orchestrator{
		Registry: registry,
		Analyzer: func(context.Context, *ContractError) ([]byte, error) {
			callCount++
			if callCount == 1 {
				return []byte(`{"contract_version":"ai-trend-draft-v1","sub_queries":[]}`), nil
			}
			return valid, nil
		},
		Planner: func(context.Context, Intent, []ToolCallResult) ([]ToolCall, error) {
			return []ToolCall{{Name: ToolRankValues}}, nil
		},
	}
	result, err := orchestrator.Run(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if result.AIAttempts != 2 || callCount != 2 || len(result.ToolResults) != 1 || !result.ToolResults[0].Available {
		t.Fatalf("result = %#v, analyzer calls = %d", result, callCount)
	}
}

func TestOrchestratorFallsBackToGuidanceAfterInitialInvalidAgentResponse(t *testing.T) {
	provider := &scriptedToolProvider{turns: []scriptedToolTurn{{Intent: []byte(`not-json`)}}}
	registry, err := NewToolRegistry(nil)
	if err != nil {
		t.Fatal(err)
	}
	orchestrator := Orchestrator{ToolAnalyzer: provider, Registry: registry, ServiceTags: []ServiceTag{ServiceTagGuidance}}
	result, err := orchestrator.RunWithInput(context.Background(), "你好")
	if err != nil || result.AgentResponse.ContractVersion != AgentContractVersionV1 || len(result.AgentResponse.ResponseModes) != 1 || result.AgentResponse.ResponseModes[0] != ResponseModeGuidance {
		t.Fatalf("result=%#v err=%v", result, err)
	}
}

func TestOrchestratorGuidanceClassificationSkipsToolPlanning(t *testing.T) {
	provider := &scriptedToolProvider{turns: []scriptedToolTurn{{
		Intent: []byte(`{"contract_version":"ai-trend-agent-v1","response_modes":["guidance"]}`),
	}}}
	registry, err := NewToolRegistry(nil)
	if err != nil {
		t.Fatal(err)
	}
	result, err := (Orchestrator{
		ToolAnalyzer: provider,
		Registry:     registry,
		ServiceTags:  []ServiceTag{ServiceTagGuidance},
	}).RunWithInput(context.Background(), "这个看板支持什么？")
	if err != nil {
		t.Fatal(err)
	}
	if provider.planningCalls != 0 || provider.finalCalls != 1 {
		t.Fatalf("guidance request phases: planning=%d final=%d", provider.planningCalls, provider.finalCalls)
	}
	if len(result.AgentResponse.ResponseModes) != 1 || result.AgentResponse.ResponseModes[0] != ResponseModeGuidance {
		t.Fatalf("guidance result=%#v", result)
	}
}

func TestOrchestratorMixedClassificationStartsToolPlanning(t *testing.T) {
	intent := validIntent()
	final, err := json.Marshal(AgentResponse{
		ContractVersion: AgentContractVersionV1,
		ResponseModes:   []ResponseMode{ResponseModeTrend, ResponseModeGuidance},
		TrendIntent:     &intent,
	})
	if err != nil {
		t.Fatal(err)
	}
	provider := &scriptedToolProvider{turns: []scriptedToolTurn{
		{ToolCalls: []ToolCall{{ID: "summary", Name: ToolBatchTrendSummary, Params: []byte(`[{"dimension":"technology","value":"mysql","range":"month"}]`)}}},
		{Intent: final},
	}}
	registry, err := NewToolRegistry([]ToolDefinition{{Name: ToolBatchTrendSummary, Handler: func(context.Context, json.RawMessage) (json.RawMessage, error) {
		return []byte(`[{"curve":{"dimension":"technology","value":"mysql"},"average_daily_active_jobs":12}]`), nil
	}}})
	if err != nil {
		t.Fatal(err)
	}
	result, err := (Orchestrator{
		ToolAnalyzer: provider,
		Registry:     registry,
		ServiceTags:  []ServiceTag{ServiceTagTrend, ServiceTagGuidance},
	}).RunWithInput(context.Background(), "哪些数据库正在使用，并说明怎么修改？")
	if err != nil {
		t.Fatal(err)
	}
	if provider.planningCalls == 0 || provider.finalCalls != 1 {
		t.Fatalf("mixed trend request phases: planning=%d final=%d", provider.planningCalls, provider.finalCalls)
	}
	if len(result.AgentResponse.ResponseModes) != 2 || result.AgentResponse.ResponseModes[0] != ResponseModeTrend || result.AgentResponse.ResponseModes[1] != ResponseModeGuidance {
		t.Fatalf("mixed result=%#v", result)
	}
}

func TestOrchestratorRetriesIncompleteInitialTrendAgentResponse(t *testing.T) {
	intent := validIntent()
	encoded, err := json.Marshal(AgentResponse{
		ContractVersion: AgentContractVersionV1,
		ResponseModes:   []ResponseMode{ResponseModeTrend},
		TrendIntent:     &intent,
	})
	if err != nil {
		t.Fatal(err)
	}
	provider := &scriptedToolProvider{turns: []scriptedToolTurn{
		{Intent: []byte(`{"contract_version":"ai-trend-agent-v1","response_modes":["trend"]}`)},
		{ToolCalls: []ToolCall{{ID: "summary", Name: ToolBatchTrendSummary, Params: []byte(`[{"dimension":"technology","value":"mysql","range":"month"}]`)}}},
		{Intent: encoded},
	}}
	registry, err := NewToolRegistry([]ToolDefinition{{Name: ToolBatchTrendSummary, Handler: func(context.Context, json.RawMessage) (json.RawMessage, error) {
		return []byte(`[{"curve":{"dimension":"technology","value":"mysql"},"average_daily_active_jobs":12}]`), nil
	}}})
	if err != nil {
		t.Fatal(err)
	}
	steps := make([]StreamEvent, 0)
	result, err := (Orchestrator{
		ToolAnalyzer: provider,
		Registry:     registry,
		ServiceTags:  []ServiceTag{ServiceTagTrend},
		Emit: func(event StreamEvent) error {
			steps = append(steps, event)
			return nil
		},
	}).RunWithInput(context.Background(), "哪些数据库正在被使用？")
	if err != nil {
		t.Fatal(err)
	}
	if result.AgentResponse.TrendIntent == nil || len(result.AgentResponse.ResponseModes) != 1 || result.AgentResponse.ResponseModes[0] != ResponseModeTrend || result.AIAttempts != 2 {
		t.Fatalf("result = %#v", result)
	}
	if len(provider.corrections) < 2 || provider.corrections[1] == nil || provider.corrections[1].Code != ErrorInvalidCombination || provider.corrections[1].Phase != AgentTurnPhasePlanning {
		t.Fatalf("corrections = %#v", provider.corrections)
	}
	validationFound := false
	for _, event := range steps {
		if event.Type == StreamEventValidation && event.Error != nil && event.Error.Code == ErrorInvalidCombination {
			validationFound = true
			break
		}
	}
	if !validationFound {
		t.Fatalf("validation event missing from %#v", steps)
	}
}

func TestOrchestratorRetriesInvalidPlanningPayloadsBeforeTrendEvidence(t *testing.T) {
	intent := validIntent()
	final, err := json.Marshal(AgentResponse{
		ContractVersion: AgentContractVersionV1,
		ResponseModes:   []ResponseMode{ResponseModeTrend},
		TrendIntent:     &intent,
	})
	if err != nil {
		t.Fatal(err)
	}
	summaryCall := ToolCall{ID: "summary", Name: ToolBatchTrendSummary, Params: []byte(`[{"dimension":"technology","value":"mysql","range":"month"}]`)}
	for _, test := range []struct {
		name  string
		first scriptedToolTurn
	}{
		{name: "incomplete final envelope", first: scriptedToolTurn{Intent: []byte(`{"contract_version":"ai-trend-agent-v1","response_modes":["trend"]}`)}},
		{name: "empty response", first: scriptedToolTurn{}},
		{name: "tools plus final envelope", first: scriptedToolTurn{Intent: final, ToolCalls: []ToolCall{summaryCall}}},
	} {
		t.Run(test.name, func(t *testing.T) {
			provider := &scriptedToolProvider{turns: []scriptedToolTurn{
				test.first,
				{ToolCalls: []ToolCall{summaryCall}},
				{Intent: final},
			}}
			registry, err := NewToolRegistry([]ToolDefinition{{Name: ToolBatchTrendSummary, Handler: func(context.Context, json.RawMessage) (json.RawMessage, error) {
				return []byte(`[{"curve":{"dimension":"technology","value":"mysql"},"average_daily_active_jobs":12}]`), nil
			}}})
			if err != nil {
				t.Fatal(err)
			}
			var events []StreamEvent
			result, err := (Orchestrator{
				ToolAnalyzer: provider,
				Registry:     registry,
				ServiceTags:  []ServiceTag{ServiceTagTrend},
				Emit: func(event StreamEvent) error {
					events = append(events, event)
					return nil
				},
			}).RunWithInput(context.Background(), "哪些数据库正在使用？")
			if err != nil {
				t.Fatal(err)
			}
			if result.AgentResponse.TrendIntent == nil || len(result.ToolResults) != 1 {
				t.Fatalf("result=%#v", result)
			}
			if len(provider.corrections) < 2 || provider.corrections[1] == nil || provider.corrections[1].Phase != AgentTurnPhasePlanning {
				t.Fatalf("planning correction missing: %#v", provider.corrections)
			}
			validationIndex := -1
			completedBeforeValidation := false
			for index, event := range events {
				if event.Type == StreamEventValidation && validationIndex < 0 {
					validationIndex = index
				}
				if event.Type == StreamEventOperation && event.Tool == string(ToolAnalyzeIntent) && event.Status == StreamCompleted && validationIndex < 0 {
					completedBeforeValidation = true
				}
			}
			if validationIndex < 0 || !completedBeforeValidation {
				t.Fatalf("model operation must complete before a retryable planning validation: %#v", events)
			}
		})
	}
}

func TestOrchestratorRejectsFinalDeliveryWithoutTrendEvidence(t *testing.T) {
	finalIntent := validIntent()
	final, err := json.Marshal(AgentResponse{
		ContractVersion: AgentContractVersionV1,
		ResponseModes:   []ResponseMode{ResponseModeTrend},
		TrendIntent:     &finalIntent,
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Run("summary failure", func(t *testing.T) {
		provider := &scriptedToolProvider{turns: []scriptedToolTurn{
			{ToolCalls: []ToolCall{{ID: "summary", Name: ToolBatchTrendSummary, Params: []byte(`[{"dimension":"technology","value":"mysql","range":"month"}]`)}}},
			{Intent: final},
		}}
		registry, err := NewToolRegistry([]ToolDefinition{{Name: ToolBatchTrendSummary, Handler: func(context.Context, json.RawMessage) (json.RawMessage, error) {
			return nil, errors.New("summary unavailable")
		}}})
		if err != nil {
			t.Fatal(err)
		}
		result, err := (Orchestrator{ToolAnalyzer: provider, Registry: registry, ServiceTags: []ServiceTag{ServiceTagTrend}}).RunWithInput(context.Background(), "哪些数据库正在使用？")
		if err == nil || result.AgentResponse.TrendIntent != nil || result.Intent.ContractVersion != "" {
			t.Fatalf("missing evidence produced final delivery: result=%#v err=%v", result, err)
		}
	})
	t.Run("tool budget exhaustion", func(t *testing.T) {
		turns := make([]scriptedToolTurn, 0, MaxToolCalls)
		for index := 0; index < MaxToolCalls-1; index++ {
			turns = append(turns, scriptedToolTurn{ToolCalls: []ToolCall{{ID: "category", Name: ToolListTechnologyCategories, Params: []byte(`{}`)}}})
		}
		turns = append(turns, scriptedToolTurn{Intent: final})
		provider := &scriptedToolProvider{turns: turns}
		registry, err := NewToolRegistry([]ToolDefinition{{Name: ToolListTechnologyCategories, Handler: func(context.Context, json.RawMessage) (json.RawMessage, error) {
			return []byte(`[]`), nil
		}}})
		if err != nil {
			t.Fatal(err)
		}
		result, err := (Orchestrator{ToolAnalyzer: provider, Registry: registry, ServiceTags: []ServiceTag{ServiceTagTrend}}).RunWithInput(context.Background(), "哪些技术正在使用？")
		if err == nil || result.AgentResponse.TrendIntent != nil || result.Intent.ContractVersion != "" {
			t.Fatalf("tool budget exhaustion produced final delivery: result=%#v err=%v", result, err)
		}
	})
}

func TestOrchestratorRestrictsFinalDeliveryToCompleteAgentResponse(t *testing.T) {
	intent := validIntent()
	final, err := json.Marshal(AgentResponse{
		ContractVersion: AgentContractVersionV1,
		ResponseModes:   []ResponseMode{ResponseModeTrend},
		TrendIntent:     &intent,
	})
	if err != nil {
		t.Fatal(err)
	}
	summaryCall := ToolCall{ID: "summary", Name: ToolBatchTrendSummary, Params: []byte(`[{"dimension":"technology","value":"mysql","range":"month"}]`)}
	newRegistry := func(t *testing.T, unexpectedCalls *int) *ToolRegistry {
		t.Helper()
		registry, err := NewToolRegistry([]ToolDefinition{
			{Name: ToolBatchTrendSummary, Handler: func(context.Context, json.RawMessage) (json.RawMessage, error) {
				return []byte(`[{"curve":{"dimension":"technology","value":"mysql"},"average_daily_active_jobs":12}]`), nil
			}},
			{Name: ToolListTechnologyCategories, Handler: func(context.Context, json.RawMessage) (json.RawMessage, error) {
				*unexpectedCalls++
				return []byte(`[]`), nil
			}},
		})
		if err != nil {
			t.Fatal(err)
		}
		return registry
	}
	t.Run("complete Agent response succeeds", func(t *testing.T) {
		unexpectedCalls := 0
		provider := &scriptedToolProvider{turns: []scriptedToolTurn{{ToolCalls: []ToolCall{summaryCall}}, {Intent: final}}}
		result, err := (Orchestrator{ToolAnalyzer: provider, Registry: newRegistry(t, &unexpectedCalls), ServiceTags: []ServiceTag{ServiceTagTrend}}).RunWithInput(context.Background(), "哪些数据库正在使用？")
		if err != nil || result.AgentResponse.TrendIntent == nil || unexpectedCalls != 0 {
			t.Fatalf("result=%#v err=%v unexpectedCalls=%d", result, err, unexpectedCalls)
		}
	})
	t.Run("missing trend Intent is a final delivery correction", func(t *testing.T) {
		unexpectedCalls := 0
		provider := &scriptedToolProvider{turns: []scriptedToolTurn{
			{ToolCalls: []ToolCall{summaryCall}},
			{Intent: []byte(`{"contract_version":"ai-trend-agent-v1","response_modes":["trend"]}`)},
			{Intent: final},
		}}
		result, err := (Orchestrator{ToolAnalyzer: provider, Registry: newRegistry(t, &unexpectedCalls), ServiceTags: []ServiceTag{ServiceTagTrend}}).RunWithInput(context.Background(), "哪些数据库正在使用？")
		if err != nil || result.AgentResponse.TrendIntent == nil || len(provider.corrections) < 3 || provider.corrections[2] == nil || provider.corrections[2].Phase != AgentTurnPhaseFinalDelivery {
			t.Fatalf("result=%#v err=%v corrections=%#v", result, err, provider.corrections)
		}
	})
	t.Run("tool call is not executed during final delivery", func(t *testing.T) {
		unexpectedCalls := 0
		provider := &scriptedToolProvider{turns: []scriptedToolTurn{
			{ToolCalls: []ToolCall{summaryCall}},
			{ToolCalls: []ToolCall{{ID: "unexpected", Name: ToolListTechnologyCategories, Params: []byte(`{}`)}}},
			{Intent: final},
		}}
		var events []StreamEvent
		result, err := (Orchestrator{ToolAnalyzer: provider, Registry: newRegistry(t, &unexpectedCalls), ServiceTags: []ServiceTag{ServiceTagTrend}, Emit: func(event StreamEvent) error {
			events = append(events, event)
			return nil
		}}).RunWithInput(context.Background(), "哪些数据库正在使用？")
		if err != nil || result.AgentResponse.TrendIntent == nil || unexpectedCalls != 0 || len(provider.corrections) < 3 || provider.corrections[2] == nil || provider.corrections[2].Phase != AgentTurnPhaseFinalDelivery {
			t.Fatalf("result=%#v err=%v unexpectedCalls=%d corrections=%#v", result, err, unexpectedCalls, provider.corrections)
		}
		for index, event := range events {
			if event.Type != StreamEventValidation || index == 0 {
				continue
			}
			previous := events[index-1]
			if previous.Type != StreamEventOperation || previous.Tool != string(ToolAnalyzeIntent) || previous.Status != StreamCompleted {
				t.Fatalf("final-delivery validation must close the model operation first: %#v", events)
			}
			return
		}
		t.Fatalf("final-delivery validation event missing: %#v", events)
	})
}

func TestOrchestratorRecordsProtocolFailurePhaseOnlyInDebugTrace(t *testing.T) {
	intent := validIntent()
	final, err := json.Marshal(AgentResponse{
		ContractVersion: AgentContractVersionV1,
		ResponseModes:   []ResponseMode{ResponseModeTrend},
		TrendIntent:     &intent,
	})
	if err != nil {
		t.Fatal(err)
	}
	provider := &scriptedToolProvider{turns: []scriptedToolTurn{
		{Intent: []byte(`{"contract_version":"ai-trend-agent-v1","response_modes":["trend"]}`)},
		{ToolCalls: []ToolCall{{ID: "summary", Name: ToolBatchTrendSummary, Params: []byte(`[{"dimension":"technology","value":"mysql","range":"month"}]`)}}},
		{Intent: final},
	}}
	registry, err := NewToolRegistry([]ToolDefinition{{Name: ToolBatchTrendSummary, Handler: func(context.Context, json.RawMessage) (json.RawMessage, error) {
		return []byte(`[{"curve":{"dimension":"technology","value":"mysql"},"average_daily_active_jobs":12}]`), nil
	}}})
	if err != nil {
		t.Fatal(err)
	}
	var trace []DebugTraceEvent
	recorder, err := NewDebugTraceRecorder(func(event DebugTraceEvent) error {
		trace = append(trace, event)
		return nil
	}, 64, 64<<10)
	if err != nil {
		t.Fatal(err)
	}
	result, err := (Orchestrator{ToolAnalyzer: provider, Registry: registry, ServiceTags: []ServiceTag{ServiceTagTrend}}).RunWithInput(withDebugTrace(context.Background(), recorder), "哪些数据库正在使用？")
	if err != nil || result.AgentResponse.TrendIntent == nil {
		t.Fatalf("result=%#v err=%v", result, err)
	}
	for _, event := range trace {
		if event.Type == DebugEventValidation && event.Phase == AgentTurnPhasePlanning && event.Error != nil {
			if strings.Contains(event.Error.Message, `"response_modes"`) || strings.Contains(event.Error.Message, "ai-trend-agent-v1") {
				t.Fatalf("debug validation leaked raw provider payload: %#v", event)
			}
			return
		}
	}
	t.Fatalf("planning validation phase missing from trace: %#v", trace)
}

func TestOrchestratorRecordsFinalDeliveryFailurePhaseOnlyInDebugTrace(t *testing.T) {
	intent := validIntent()
	final, err := json.Marshal(AgentResponse{
		ContractVersion: AgentContractVersionV1,
		ResponseModes:   []ResponseMode{ResponseModeTrend},
		TrendIntent:     &intent,
	})
	if err != nil {
		t.Fatal(err)
	}
	provider := &scriptedToolProvider{turns: []scriptedToolTurn{
		{ToolCalls: []ToolCall{{ID: "summary", Name: ToolBatchTrendSummary, Params: []byte(`[{"dimension":"technology","value":"mysql","range":"month"}]`)}}},
		{ToolCalls: []ToolCall{{ID: "unexpected", Name: ToolListTechnologyCategories, Params: []byte(`{}`)}}},
		{Intent: final},
	}}
	registry, err := NewToolRegistry([]ToolDefinition{{Name: ToolBatchTrendSummary, Handler: func(context.Context, json.RawMessage) (json.RawMessage, error) {
		return []byte(`[{"curve":{"dimension":"technology","value":"mysql"},"average_daily_active_jobs":12}]`), nil
	}}})
	if err != nil {
		t.Fatal(err)
	}
	var trace []DebugTraceEvent
	recorder, err := NewDebugTraceRecorder(func(event DebugTraceEvent) error {
		trace = append(trace, event)
		return nil
	}, 64, 64<<10)
	if err != nil {
		t.Fatal(err)
	}
	result, err := (Orchestrator{ToolAnalyzer: provider, Registry: registry, ServiceTags: []ServiceTag{ServiceTagTrend}}).RunWithInput(withDebugTrace(context.Background(), recorder), "哪些数据库正在使用？")
	if err != nil || result.AgentResponse.TrendIntent == nil {
		t.Fatalf("result=%#v err=%v", result, err)
	}
	for _, event := range trace {
		if event.Type == DebugEventValidation && event.Phase == AgentTurnPhaseFinalDelivery && event.Error != nil {
			if strings.Contains(event.Error.Message, `"unexpected"`) || strings.Contains(event.Error.Message, "ai-trend-agent-v1") {
				t.Fatalf("debug validation leaked raw provider payload: %#v", event)
			}
			return
		}
	}
	t.Fatalf("final-delivery validation phase missing from trace: %#v", trace)
}

func TestOrchestratorFailsAfterIncompleteTrendAgentResponseRetriesExhaust(t *testing.T) {
	provider := &scriptedToolProvider{turns: []scriptedToolTurn{
		{Intent: []byte(`{"contract_version":"ai-trend-agent-v1","response_modes":["trend"]}`)},
		{Intent: []byte(`{"contract_version":"ai-trend-agent-v1","response_modes":["trend"]}`)},
		{Intent: []byte(`{"contract_version":"ai-trend-agent-v1","response_modes":["trend"]}`)},
	}}
	registry, err := NewToolRegistry(nil)
	if err != nil {
		t.Fatal(err)
	}
	result, err := (Orchestrator{
		ToolAnalyzer: provider,
		Registry:     registry,
		ServiceTags:  []ServiceTag{ServiceTagTrend},
	}).RunWithInput(context.Background(), "哪些数据库正在被使用？")
	contractErr, ok := err.(*ContractError)
	if !ok || contractErr.Code != ErrorInvalidCombination || contractErr.Phase != AgentTurnPhasePlanning {
		t.Fatalf("err = %#v", err)
	}
	if result.AIAttempts != MaxAIAttempts || result.AgentResponse.TrendIntent != nil {
		t.Fatalf("result = %#v", result)
	}
}

func TestOrchestratorStopsAfterThreeInvalidAttempts(t *testing.T) {
	callCount := 0
	registry, _ := NewToolRegistry([]ToolDefinition{{Name: ToolRankValues, Handler: func(context.Context, json.RawMessage) (json.RawMessage, error) {
		return nil, errors.New("must not run")
	}}})
	orchestrator := Orchestrator{
		Registry: registry,
		Analyzer: func(context.Context, *ContractError) ([]byte, error) {
			callCount++
			return []byte(`{"contract_version":"wrong"}`), nil
		},
		Planner: func(context.Context, Intent, []ToolCallResult) ([]ToolCall, error) {
			return []ToolCall{{Name: ToolRankValues}}, nil
		},
	}
	_, err := orchestrator.Run(context.Background())
	if err == nil || callCount != MaxAIAttempts || registry.Calls() != 0 {
		t.Fatalf("err = %v, analyzer calls = %d, tool calls = %d", err, callCount, registry.Calls())
	}
}

func TestOrchestratorDoesNotRetryBackendToolFailure(t *testing.T) {
	analyzerCalls := 0
	registry, _ := NewToolRegistry([]ToolDefinition{{Name: ToolRankValues, Handler: func(context.Context, json.RawMessage) (json.RawMessage, error) {
		return nil, errors.New("backend unavailable")
	}}})
	orchestrator := Orchestrator{
		Registry: registry,
		Analyzer: func(context.Context, *ContractError) ([]byte, error) {
			analyzerCalls++
			return json.Marshal(validIntent())
		},
		Planner: func(context.Context, Intent, []ToolCallResult) ([]ToolCall, error) {
			return []ToolCall{{Name: ToolRankValues}}, nil
		},
	}
	result, err := orchestrator.Run(context.Background())
	if err != nil || analyzerCalls != 1 || !result.Partial || len(result.ToolResults) != 1 || result.ToolResults[0].SafeError == nil || result.ToolResults[0].SafeError.Code != ErrorBackendFailure {
		t.Fatalf("result = %#v, analyzer calls = %d, err = %v", result, analyzerCalls, err)
	}
}

func TestOrchestratorRecoversFromModelCorrectableToolValueError(t *testing.T) {
	valid, err := json.Marshal(validIntent())
	if err != nil {
		t.Fatal(err)
	}
	registry, err := NewToolRegistry([]ToolDefinition{
		{Name: ToolListCategoryValues, Handler: func(_ context.Context, params json.RawMessage) (json.RawMessage, error) {
			if string(params) == `{"category":"database"}` {
				return nil, &ContractError{Code: ErrorInvalidValue, Field: "category", Message: "technology category must be a current formal category value or label"}
			}
			return []byte(`[{"value":"mysql","label":"MySQL"}]`), nil
		}},
		{Name: ToolBatchTrendSummary, Handler: func(context.Context, json.RawMessage) (json.RawMessage, error) {
			return []byte(`[{"curve":{"dimension":"technology","value":"mysql"},"average_daily_active_jobs":1}]`), nil
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	provider := &scriptedToolProvider{turns: []scriptedToolTurn{
		{ToolCalls: []ToolCall{{ID: "bad-category", Name: ToolListCategoryValues, Params: []byte(`{"category":"database"}`)}}},
		{ToolCalls: []ToolCall{{ID: "good-category", Name: ToolListCategoryValues, Params: []byte(`{"category":"databases-and-storage"}`)}}},
		{ToolCalls: []ToolCall{{ID: "summary", Name: ToolBatchTrendSummary, Params: []byte(`[{"dimension":"technology","value":"mysql","range":"month"}]`)}}},
		{Intent: valid},
	}}
	result, err := (Orchestrator{ToolAnalyzer: provider, Registry: registry}).RunWithInput(context.Background(), "哪些数据库？")
	if err != nil || result.Partial || len(result.ToolResults) != 3 {
		t.Fatalf("result=%#v err=%v", result, err)
	}
	if result.ToolResults[0].SafeError == nil || result.ToolResults[0].SafeError.Code != ErrorInvalidValue {
		t.Fatalf("first tool result=%#v", result.ToolResults[0])
	}
	if len(provider.history) < 2 || len(provider.history[1]) != 1 || provider.history[1][0].Results[0].SafeError == nil {
		t.Fatalf("provider history did not receive correction evidence: %#v", provider.history)
	}
}

func TestOrchestratorRejectsModelCrossStatisticsBeforeHandler(t *testing.T) {
	intent := validIntent()
	encoded, err := json.Marshal(AgentResponse{ContractVersion: AgentContractVersionV1, ResponseModes: []ResponseMode{ResponseModeTrend}, TrendIntent: &intent})
	if err != nil {
		t.Fatal(err)
	}
	called := 0
	registry, err := NewToolRegistry([]ToolDefinition{{
		Name: ToolCrossStatistics,
		Handler: func(context.Context, json.RawMessage) (json.RawMessage, error) {
			called++
			return json.RawMessage(`{"unexpected":true}`), nil
		},
	}})
	if err != nil {
		t.Fatal(err)
	}
	provider := &scriptedToolProvider{turns: []scriptedToolTurn{
		{ToolCalls: []ToolCall{{ID: "model-cross", Name: ToolCrossStatistics, Params: json.RawMessage(`{"sub_queries":[]}`)}}},
		{ToolCalls: []ToolCall{{ID: "summary", Name: ToolBatchTrendSummary, Params: json.RawMessage(`[{"dimension":"technology","value":"java","range":"month"}]`)}}},
		{Intent: encoded},
	}}
	registry, err = NewToolRegistry([]ToolDefinition{
		{Name: ToolCrossStatistics, Handler: func(context.Context, json.RawMessage) (json.RawMessage, error) {
			called++
			return json.RawMessage(`{"unexpected":true}`), nil
		}},
		{Name: ToolBatchTrendSummary, Handler: func(context.Context, json.RawMessage) (json.RawMessage, error) {
			return json.RawMessage(`[{"curve":{"dimension":"technology","value":"java"},"average_daily_active_jobs":1}]`), nil
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	result, err := (Orchestrator{ToolAnalyzer: provider, Registry: registry}).RunWithInput(context.Background(), "上海 Java 岗位有多少")
	if err != nil || called != 0 || len(result.ToolResults) != 2 || result.ToolResults[0].SafeError == nil || result.ToolResults[0].SafeError.Code != ErrorInvalidEnum {
		t.Fatalf("application-only cross tool was executed or not rejected: result=%#v calls=%d err=%v", result, called, err)
	}
}

func TestBatchTrendPayloadFailureAllowsUsablePartialResults(t *testing.T) {
	payload := json.RawMessage(`[
    {"curve":{"dimension":"technology","value":"unknown"},"error":{"code":"backend_failure","message":"summary unavailable"}},
    {"curve":{"dimension":"technology","value":"go"},"average_daily_active_jobs":12}
  ]`)
	if err := batchTrendPayloadFailure(payload); err != nil {
		t.Fatalf("partial batch was treated as failed: %#v", err)
	}
}

func TestBatchTrendPayloadPartialFailureExposesItemError(t *testing.T) {
	payload := json.RawMessage(`[
    {"curve":{"dimension":"technology","value":"unknown"},"error":{"code":"unavailable_value","message":"value unavailable"}},
    {"curve":{"dimension":"technology","value":"go"},"average_daily_active_jobs":12}
  ]`)
	err := batchTrendPayloadPartialFailure(payload)
	if err == nil || err.Code != ErrorUnavailableValue {
		t.Fatalf("partial batch error = %#v, want unavailable_value", err)
	}
}

func TestBatchTrendPayloadFailureReportsAllFailedBatch(t *testing.T) {
	payload := json.RawMessage(`[
    {"curve":{"dimension":"technology","value":"unknown"},"error":{"code":"backend_failure","message":"summary unavailable"}},
    {"curve":{"dimension":"technology","value":"missing"},"error":{"code":"unavailable_value","message":"value unavailable"}}
  ]`)
	err := batchTrendPayloadFailure(payload)
	if err == nil || err.Code != ErrorBackendFailure {
		t.Fatalf("all-failed batch error = %#v, want backend_failure", err)
	}
}

func TestOrchestratorEmitsValidationAndOperationEvents(t *testing.T) {
	valid, err := json.Marshal(validIntent())
	if err != nil {
		t.Fatal(err)
	}
	steps := []StreamEvent{}
	registry, err := NewToolRegistry([]ToolDefinition{{Name: ToolListAvailableValues, Handler: func(context.Context, json.RawMessage) (json.RawMessage, error) { return []byte(`[]`), nil }}})
	if err != nil {
		t.Fatal(err)
	}
	attempts := 0
	orchestrator := Orchestrator{
		Analyzer: func(context.Context, *ContractError) ([]byte, error) {
			attempts++
			if attempts == 1 {
				return []byte(`{"contract_version":"bad"}`), nil
			}
			return valid, nil
		},
		Planner: func(context.Context, Intent, []ToolCallResult) ([]ToolCall, error) {
			return []ToolCall{{Name: ToolListAvailableValues, Params: []byte(`{"dimension":"technology"}`)}}, nil
		},
		Registry:    registry,
		MaxDuration: time.Second,
		Emit:        func(event StreamEvent) error { steps = append(steps, event); return nil },
	}
	if _, err := orchestrator.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(steps) != 7 {
		t.Fatalf("events = %#v", steps)
	}
	if steps[0].Tool != string(ToolAnalyzeIntent) || steps[0].Status != StreamRunning ||
		steps[1].Tool != string(ToolAnalyzeIntent) || steps[1].Status != StreamCompleted ||
		steps[2].Type != StreamEventValidation ||
		steps[3].Tool != string(ToolAnalyzeIntent) || steps[3].Status != StreamRunning ||
		steps[4].Tool != string(ToolAnalyzeIntent) || steps[4].Status != StreamCompleted ||
		steps[5].Tool != string(ToolListAvailableValues) || steps[5].Status != StreamRunning ||
		steps[6].Tool != string(ToolListAvailableValues) || steps[6].Status != StreamCompleted {
		t.Fatalf("events = %#v", steps)
	}
}

func TestOrchestratorEmitsModelOperationBeforeSlowAnalyzer(t *testing.T) {
	valid, err := json.Marshal(validIntent())
	if err != nil {
		t.Fatal(err)
	}
	registry, err := NewToolRegistry([]ToolDefinition{{Name: ToolListAvailableValues, Handler: func(context.Context, json.RawMessage) (json.RawMessage, error) {
		return []byte(`[]`), nil
	}}})
	if err != nil {
		t.Fatal(err)
	}
	steps := make([]StreamEvent, 0)
	orchestrator := Orchestrator{
		Analyzer: func(context.Context, *ContractError) ([]byte, error) {
			time.Sleep(10 * time.Millisecond)
			return valid, nil
		},
		Planner: func(context.Context, Intent, []ToolCallResult) ([]ToolCall, error) {
			return []ToolCall{{Name: ToolListAvailableValues}}, nil
		},
		Registry: registry,
		Emit:     func(event StreamEvent) error { steps = append(steps, event); return nil },
	}
	if _, err := orchestrator.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(steps) < 2 || steps[0].Type != StreamEventOperation || steps[0].Tool != string(ToolAnalyzeIntent) || steps[0].Status != StreamRunning {
		t.Fatalf("first events = %#v", steps)
	}
	if steps[1].Type != StreamEventOperation || steps[1].Tool != string(ToolAnalyzeIntent) || steps[1].Status != StreamCompleted {
		t.Fatalf("model completion event = %#v", steps[1])
	}
}

type scriptedToolProvider struct {
	turns         []scriptedToolTurn
	history       [][]ToolConversation
	corrections   []*ContractError
	phases        []AgentTurnPhase
	planningCalls int
	finalCalls    int
}

func (provider *scriptedToolProvider) AnalyzeIntent(context.Context, string, *ContractError) ([]byte, error) {
	return nil, errors.New("scripted provider uses tool turns")
}

func (provider *scriptedToolProvider) next(phase AgentTurnPhase, correction *ContractError, history []ToolConversation) (scriptedToolTurn, error) {
	provider.history = append(provider.history, history)
	provider.corrections = append(provider.corrections, correction)
	provider.phases = append(provider.phases, phase)
	if len(provider.turns) == 0 {
		return scriptedToolTurn{}, errors.New("scripted provider exhausted")
	}
	turn := provider.turns[0]
	provider.turns = provider.turns[1:]
	return turn, nil
}

func (provider *scriptedToolProvider) PlanTrendTools(_ context.Context, _ string, correction *ContractError, history []ToolConversation) (ToolPlanningTurn, error) {
	provider.planningCalls++
	turn, err := provider.next(AgentTurnPhasePlanning, correction, history)
	if err != nil {
		return ToolPlanningTurn{}, err
	}
	if len(turn.Intent) > 0 && len(turn.ToolCalls) > 0 {
		return ToolPlanningTurn{InputTokens: turn.InputTokens, OutputTokens: turn.OutputTokens}, planningContractError(ErrorInvalidCombination, "model_response", "scripted planning payload mixed tools and final output")
	}
	if len(turn.ToolCalls) == 0 {
		if len(turn.Intent) > 0 {
			return ToolPlanningTurn{InputTokens: turn.InputTokens, OutputTokens: turn.OutputTokens}, planningContractError(ErrorInvalidCombination, "model_response", "scripted planning payload contained final output")
		}
		return ToolPlanningTurn{InputTokens: turn.InputTokens, OutputTokens: turn.OutputTokens}, planningContractError(ErrorMissingField, "model_response", "scripted planning payload is empty")
	}
	return ToolPlanningTurn{ToolCalls: turn.ToolCalls, InputTokens: turn.InputTokens, OutputTokens: turn.OutputTokens}, nil
}

func (provider *scriptedToolProvider) FinalizeAgent(_ context.Context, _ string, correction *ContractError, history []ToolConversation) (FinalAgentTurn, error) {
	provider.finalCalls++
	turn, err := provider.next(AgentTurnPhaseFinalDelivery, correction, history)
	if err != nil {
		return FinalAgentTurn{}, err
	}
	if len(turn.ToolCalls) > 0 {
		return FinalAgentTurn{InputTokens: turn.InputTokens, OutputTokens: turn.OutputTokens}, finalDeliveryContractError(ErrorInvalidCombination, "model_response", "scripted final payload requested tools")
	}
	if len(turn.Intent) == 0 {
		return FinalAgentTurn{InputTokens: turn.InputTokens, OutputTokens: turn.OutputTokens}, finalDeliveryContractError(ErrorMissingField, "model_response", "scripted final payload is empty")
	}
	return FinalAgentTurn{Intent: turn.Intent, InputTokens: turn.InputTokens, OutputTokens: turn.OutputTokens}, nil
}

func TestOrchestratorRunsBoundedModelToolLoop(t *testing.T) {
	valid, err := json.Marshal(validIntent())
	if err != nil {
		t.Fatal(err)
	}
	registry, err := NewToolRegistry([]ToolDefinition{
		{Name: ToolListTechnologyCategories, Handler: func(context.Context, json.RawMessage) (json.RawMessage, error) {
			return []byte(`[{"value":"programming-languages","label":"编程语言"}]`), nil
		}},
		{Name: ToolBatchTrendSummary, Handler: func(context.Context, json.RawMessage) (json.RawMessage, error) {
			return []byte(`[{"curve":{"dimension":"technology","value":"cpp"},"average_daily_active_jobs":42}]`), nil
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	provider := &scriptedToolProvider{turns: []scriptedToolTurn{
		{ToolCalls: []ToolCall{{ID: "categories", Name: ToolListTechnologyCategories, Params: []byte(`{}`)}}, InputTokens: 3, OutputTokens: 2},
		{ToolCalls: []ToolCall{{ID: "summary", Name: ToolBatchTrendSummary, Params: []byte(`[{"dimension":"technology","value":"cpp","range":"month"}]`)}}, InputTokens: 5, OutputTokens: 4},
		{Intent: valid, InputTokens: 7, OutputTokens: 6},
	}}
	steps := make([]StreamEvent, 0)
	orchestrator := Orchestrator{
		ToolAnalyzer: provider,
		Registry:     registry,
		MaxDuration:  time.Second,
		Emit:         func(event StreamEvent) error { steps = append(steps, event); return nil },
	}
	result, err := orchestrator.RunWithInput(context.Background(), "使用最多的编程语言是什么")
	if err != nil {
		t.Fatal(err)
	}
	if result.Intent.ContractVersion != ContractVersionV1 || result.AIAttempts != 1 || len(result.ToolResults) != 2 || result.InputTokens != 15 || result.OutputTokens != 12 {
		t.Fatalf("result = %#v", result)
	}
	if len(provider.history) != 3 || len(provider.history[2]) != 2 {
		t.Fatalf("provider history = %#v", provider.history)
	}
	if len(steps) < 8 {
		t.Fatalf("steps = %#v", steps)
	}
}

func TestOrchestratorAcceptsMixedAgentResponseWithTrendIntent(t *testing.T) {
	intent, err := json.Marshal(validIntent())
	if err != nil {
		t.Fatal(err)
	}
	wrapped := append([]byte(`{"contract_version":"ai-trend-agent-v1","response_modes":["trend","guidance"],"trend_intent":`), intent...)
	wrapped = append(wrapped, '}')
	provider := &scriptedToolProvider{turns: []scriptedToolTurn{
		{ToolCalls: []ToolCall{{ID: "summary", Name: ToolBatchTrendSummary, Params: []byte(`[{}]`)}}, InputTokens: 1, OutputTokens: 1},
		{Intent: wrapped, InputTokens: 1, OutputTokens: 1},
	}}
	registry, err := NewToolRegistry([]ToolDefinition{{Name: ToolBatchTrendSummary, Handler: func(context.Context, json.RawMessage) (json.RawMessage, error) {
		return []byte(`[{"curve":{"dimension":"technology","value":"go"},"average_daily_active_jobs":12}]`), nil
	}}})
	if err != nil {
		t.Fatal(err)
	}
	orchestrator := Orchestrator{ToolAnalyzer: provider, Registry: registry}
	result, err := orchestrator.RunWithInput(context.Background(), "比较 Go 和 Python，并告诉我怎么修改曲线")
	if err != nil || result.Intent.ContractVersion != ContractVersionV1 || result.AgentResponse.ContractVersion != AgentContractVersionV1 || len(result.AgentResponse.ResponseModes) != 2 {
		t.Fatalf("mixed result=%#v err=%v", result, err)
	}
}

func TestOrchestratorDerivesResponseModesFromServiceTags(t *testing.T) {
	intent, err := json.Marshal(validIntent())
	if err != nil {
		t.Fatal(err)
	}
	// The planner model claims trend-only, but the service classifier has
	// already determined that this is a mixed request. The server must own the
	// outer response mode and normalize it to trend+guidance.
	wrapped := append([]byte(`{"contract_version":"ai-trend-agent-v1","response_modes":["trend"],"trend_intent":`), intent...)
	wrapped = append(wrapped, '}')
	provider := &scriptedToolProvider{turns: []scriptedToolTurn{
		{ToolCalls: []ToolCall{{ID: "summary", Name: ToolBatchTrendSummary, Params: []byte(`[{"dimension":"technology","value":"go","range":"month"}]`)}}, InputTokens: 1, OutputTokens: 1},
		{Intent: wrapped, InputTokens: 1, OutputTokens: 1},
	}}
	registry, err := NewToolRegistry([]ToolDefinition{{Name: ToolBatchTrendSummary, Handler: func(context.Context, json.RawMessage) (json.RawMessage, error) {
		return []byte(`[{"curve":{"dimension":"technology","value":"go"},"average_daily_active_jobs":12}]`), nil
	}}})
	if err != nil {
		t.Fatal(err)
	}
	orchestrator := Orchestrator{
		ToolAnalyzer: provider,
		Registry:     registry,
		ServiceTags:  []ServiceTag{ServiceTagGuidance, ServiceTagTrend},
	}
	result, err := orchestrator.RunWithInput(context.Background(), "比较 Go，并说明如何修改")
	if err != nil {
		t.Fatal(err)
	}
	if len(result.ServiceTags) != 2 || result.ServiceTags[0] != ServiceTagTrend || result.ServiceTags[1] != ServiceTagGuidance {
		t.Fatalf("service tags = %#v", result.ServiceTags)
	}
	if len(result.AgentResponse.ResponseModes) != 2 || result.AgentResponse.ResponseModes[0] != ResponseModeTrend || result.AgentResponse.ResponseModes[1] != ResponseModeGuidance {
		t.Fatalf("response modes = %#v", result.AgentResponse)
	}
}

func TestOrchestratorRequiresTrendSummaryBeforeFinalIntent(t *testing.T) {
	final, err := json.Marshal(validIntent())
	if err != nil {
		t.Fatal(err)
	}
	provider := &scriptedToolProvider{turns: []scriptedToolTurn{
		{Intent: final},
		{ToolCalls: []ToolCall{{ID: "summary", Name: ToolBatchTrendSummary, Params: []byte(`[{"dimension":"technology","value":"go","range":"month"}]`)}}, InputTokens: 2, OutputTokens: 1},
		{Intent: final},
	}}
	registry, err := NewToolRegistry([]ToolDefinition{{Name: ToolBatchTrendSummary, Handler: func(context.Context, json.RawMessage) (json.RawMessage, error) {
		return []byte(`[{"curve":{"dimension":"technology","value":"go"},"average_daily_active_jobs":12}]`), nil
	}}})
	if err != nil {
		t.Fatal(err)
	}
	orchestrator := Orchestrator{ToolAnalyzer: provider, Registry: registry}
	result, err := orchestrator.RunWithInput(context.Background(), "比较 Go 和 Python 的岗位数量")
	if err != nil {
		t.Fatal(err)
	}
	if result.Intent.ContractVersion != ContractVersionV1 || len(result.ToolResults) != 1 || result.ToolResults[0].Name != ToolBatchTrendSummary {
		t.Fatalf("result = %#v", result)
	}
}

type budgetToolProvider struct {
	finalized bool
	toolTurns int
}

func (provider *budgetToolProvider) AnalyzeIntent(context.Context, string, *ContractError) ([]byte, error) {
	return nil, errors.New("budget provider uses tool turns")
}

func (provider *budgetToolProvider) PlanTrendTools(_ context.Context, _ string, _ *ContractError, _ []ToolConversation) (ToolPlanningTurn, error) {
	provider.toolTurns++
	return ToolPlanningTurn{ToolCalls: []ToolCall{{ID: "budget", Name: ToolListTechnologyCategories, Params: []byte(`{}`)}}, InputTokens: 1, OutputTokens: 1}, nil
}

func (provider *budgetToolProvider) FinalizeAgent(context.Context, string, *ContractError, []ToolConversation) (FinalAgentTurn, error) {
	provider.finalized = true
	return FinalAgentTurn{}, errors.New("final delivery requires trend evidence")
}

func TestOrchestratorFailsAtToolBudgetWithoutTrendEvidence(t *testing.T) {
	provider := &budgetToolProvider{}
	registry, err := NewToolRegistry([]ToolDefinition{{Name: ToolListTechnologyCategories, Handler: func(context.Context, json.RawMessage) (json.RawMessage, error) {
		return []byte(`[]`), nil
	}}})
	if err != nil {
		t.Fatal(err)
	}
	orchestrator := Orchestrator{ToolAnalyzer: provider, Registry: registry}
	result, err := orchestrator.RunWithInput(context.Background(), "哪些技术？")
	if err == nil || result.Intent.ContractVersion != "" || len(result.ToolResults) != MaxToolCalls-1 || provider.finalized {
		t.Fatalf("result=%#v err=%v provider=%#v", result, err, provider)
	}
}

func TestOrchestratorToolLoopStopsOnCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	provider := &scriptedToolProvider{turns: []scriptedToolTurn{{ToolCalls: []ToolCall{{ID: "cancel", Name: ToolRankValues, Params: []byte(`{"dimension":"technology","expression":"Go","sub_query_id":"q1"}`)}}}}}
	registry, err := NewToolRegistry([]ToolDefinition{{Name: ToolRankValues, Handler: func(ctx context.Context, _ json.RawMessage) (json.RawMessage, error) {
		cancel()
		<-ctx.Done()
		return nil, ctx.Err()
	}}})
	if err != nil {
		t.Fatal(err)
	}
	orchestrator := Orchestrator{ToolAnalyzer: provider, Registry: registry, MaxDuration: time.Second}
	result, err := orchestrator.RunWithInput(ctx, "比较 Go")
	if err == nil || !result.Stopped || !result.Partial {
		t.Fatalf("result=%#v err=%v", result, err)
	}
}

func TestOrchestratorFeedsInvalidToolArgumentsBackToModel(t *testing.T) {
	final, _ := json.Marshal(validIntent())
	provider := &scriptedToolProvider{turns: []scriptedToolTurn{
		{ToolCalls: []ToolCall{{ID: "invalid", Name: "read_sql", Params: []byte(`{}`)}}},
		{ToolCalls: []ToolCall{{ID: "summary", Name: ToolBatchTrendSummary, Params: []byte(`[{"dimension":"technology","value":"go","range":"month"}]`)}}},
		{Intent: final},
	}}
	registry, err := NewToolRegistry([]ToolDefinition{{Name: ToolBatchTrendSummary, Handler: func(context.Context, json.RawMessage) (json.RawMessage, error) {
		return []byte(`[{"curve":{"dimension":"technology","value":"go"},"average_daily_active_jobs":12}]`), nil
	}}})
	if err != nil {
		t.Fatal(err)
	}
	orchestrator := Orchestrator{ToolAnalyzer: provider, Registry: registry}
	result, err := orchestrator.RunWithInput(context.Background(), "哪些技术？")
	if err != nil || result.Intent.ContractVersion != ContractVersionV1 || result.Partial || len(result.ToolResults) != 2 || result.ToolResults[0].SafeError == nil || result.ToolResults[0].SafeError.Code != ErrorInvalidEnum {
		t.Fatalf("result=%#v err=%v", result, err)
	}
}
