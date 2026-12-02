package aitrend

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestQwenIntentProviderToolTurnRoundTrip(t *testing.T) {
	requests := 0
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		requests++
		var body struct {
			Messages []qwenTrendMessage `json:"messages"`
			Tools    []qwenTool         `json:"tools"`
			Format   json.RawMessage    `json:"response_format"`
			Result   string             `json:"result_format"`
			Model    string             `json:"model"`
		}
		if err := json.NewDecoder(request.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		if body.Model != "qwen-plus" {
			t.Fatalf("tool/finalization model = %q, want qwen-plus", body.Model)
		}
		if requests == 1 {
			if body.Result != "message" {
				t.Fatalf("tool turn result format = %q, want message", body.Result)
			}
			if len(body.Tools) == 0 {
				t.Fatal("first model turn did not receive tools")
			}
			if len(body.Format) != 0 {
				t.Fatalf("discovery turn unexpectedly forced response format: %s", body.Format)
			}
			if len(body.Messages) != 2 || body.Messages[1].Role != "user" {
				t.Fatalf("first messages = %#v", body.Messages)
			}
			if body.Messages[0].Role != "system" || body.Messages[0].Content != IntentPromptV1() {
				t.Fatal("first model request did not use the approved planning prompt")
			}
			writeQwenResponse(writer, map[string]any{
				"content": "",
				"tool_calls": []any{map[string]any{
					"id": "call-category", "type": "function",
					"function": map[string]string{"name": string(ToolListTechnologyCategories), "arguments": `{}`},
				}},
			}, 12, 8)
			return
		}
		if requests == 2 {
			if len(body.Format) != 0 {
				t.Fatalf("second discovery turn unexpectedly forced response format: %s", body.Format)
			}
			if len(body.Messages) != 4 || body.Messages[2].Role != "assistant" || body.Messages[3].Role != "tool" || !strings.Contains(body.Messages[3].Content, "programming-languages") {
				t.Fatalf("continued messages = %#v", body.Messages)
			}
			if strings.Contains(body.Messages[1].Content, "候选范围已经通过工具确认") || !strings.Contains(body.Messages[1].Content, "类别值") {
				t.Fatalf("category directory was presented as confirmed candidates: %s", body.Messages[1].Content)
			}
			writeQwenResponse(writer, map[string]any{
				"content": "",
				"tool_calls": []any{map[string]any{
					"id": "call-values", "type": "function",
					"function": map[string]string{"name": string(ToolListCategoryValues), "arguments": `{"category":"programming-languages"}`},
				}},
			}, 18, 9)
			return
		}
		if requests == 3 {
			if len(body.Format) != 0 {
				t.Fatalf("summary planning turn unexpectedly forced response format: %s", body.Format)
			}
			if len(body.Messages) != 6 || body.Messages[4].Role != "assistant" || body.Messages[5].Role != "tool" || !strings.Contains(body.Messages[5].Content, "cpp") {
				t.Fatalf("continued messages = %#v", body.Messages)
			}
			writeQwenResponse(writer, map[string]any{
				"content": "",
				"tool_calls": []any{map[string]any{
					"id": "call-summary", "type": "function",
					"function": map[string]string{"name": string(ToolBatchTrendSummary), "arguments": `[{"dimension":"technology","value":"cpp","range":"month"}]`},
				}},
			}, 21, 13)
			return
		}
		if !strings.Contains(string(body.Format), `"type":"json_schema"`) || !strings.Contains(string(body.Format), AgentContractVersionV1) {
			t.Fatalf("final evidence turn did not request Agent schema: %s", body.Format)
		}
		if strings.Contains(string(body.Format), `"uniqueItems"`) || strings.Contains(string(body.Format), `"contains"`) || strings.Contains(string(body.Format), `"minContains"`) || strings.Contains(string(body.Format), `"maxContains"`) {
			t.Fatalf("final evidence turn used Qwen-incompatible array schema keywords: %s", body.Format)
		}
		if body.Result != "" || len(body.Tools) != 0 {
			t.Fatalf("final evidence turn retained tool protocol fields: result=%q tools=%d", body.Result, len(body.Tools))
		}
		if len(body.Messages) != 3 || body.Messages[2].Role != "user" || !strings.Contains(body.Messages[2].Content, "average_daily_active_jobs") {
			t.Fatalf("continued messages = %#v", body.Messages)
		}
		writeQwenResponse(writer, map[string]any{
			"content": `{"contract_version":"ai-trend-agent-v1","response_modes":["trend"],"trend_intent":{"contract_version":"ai-trend-draft-v1","sub_queries":[{"id":"languages","dimension":"technology","expressions":["cpp"],"ranking":{"metric":"avg_daily_active_jobs","order":"desc","limit":1}}],"time_range":{"kind":"month"},"output":{"series_metric":"daily_active_jobs","chart_type":"line"}}}`,
		}, 21, 13)
	}))
	defer server.Close()
	provider := &QwenIntentProvider{apiKey: "test-key", endpoint: server.URL, httpClient: server.Client()}
	turn, err := provider.PlanTrendTools(context.Background(), "使用最多的编程语言是什么", nil, nil)
	if err != nil || len(turn.ToolCalls) != 1 || turn.ToolCalls[0].Name != ToolListTechnologyCategories || turn.InputTokens != 12 || turn.OutputTokens != 8 {
		t.Fatalf("first turn = %#v err=%v", turn, err)
	}
	history := []ToolConversation{{
		Calls:   turn.ToolCalls,
		Results: []ToolCallResult{{Name: ToolListTechnologyCategories, Payload: json.RawMessage(`[{"value":"programming-languages","label":"编程语言"}]`), Available: true}},
	}}
	turn, err = provider.PlanTrendTools(context.Background(), "使用最多的编程语言是什么", nil, history)
	if err != nil || len(turn.ToolCalls) != 1 || turn.ToolCalls[0].Name != ToolListCategoryValues || turn.InputTokens != 18 || turn.OutputTokens != 9 {
		t.Fatalf("second turn = %#v err=%v", turn, err)
	}
	history = append(history, ToolConversation{
		Calls:   turn.ToolCalls,
		Results: []ToolCallResult{{Name: ToolListCategoryValues, Payload: json.RawMessage(`[{"value":"cpp","label":"C++"}]`), Available: true}},
	})
	turn, err = provider.PlanTrendTools(context.Background(), "使用最多的编程语言是什么", nil, history)
	if err != nil || len(turn.ToolCalls) != 1 || turn.ToolCalls[0].Name != ToolBatchTrendSummary || turn.InputTokens != 21 || turn.OutputTokens != 13 {
		t.Fatalf("summary turn = %#v err=%v", turn, err)
	}
	history = append(history, ToolConversation{
		Calls:   turn.ToolCalls,
		Results: []ToolCallResult{{Name: ToolBatchTrendSummary, Payload: json.RawMessage(`[{"curve":{"dimension":"technology","value":"cpp"},"average_daily_active_jobs":42}]`), Available: true}},
	})
	finalTurn, err := provider.FinalizeAgent(context.Background(), "使用最多的编程语言是什么", nil, history)
	if err != nil || len(finalTurn.Intent) == 0 || finalTurn.InputTokens != 21 || finalTurn.OutputTokens != 13 {
		t.Fatalf("final turn = %#v err=%v", finalTurn, err)
	}
	if requests != 4 {
		t.Fatalf("provider requests = %d, want 4", requests)
	}
}

func TestQwenDoesNotExposeCrossToolAfterTrendSummary(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		var body struct {
			Messages []qwenTrendMessage `json:"messages"`
			Tools    []qwenTool         `json:"tools"`
			Format   json.RawMessage    `json:"response_format"`
		}
		if err := json.NewDecoder(request.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		for _, tool := range body.Tools {
			if tool.Function.Name == string(ToolCrossStatistics) {
				t.Fatalf("model received application-only cross tool: %#v", body.Tools)
			}
		}
		if len(body.Tools) != 0 || len(body.Format) == 0 || !strings.Contains(body.Messages[0].Content, "模型不得调用或构造 query_current_job_statistics") {
			t.Fatalf("cross planning boundary was not enforced: %#v", body)
		}
		for _, phrase := range []string{"当前已发布有效岗位", "默认数量为 8", "不得把全局岗位族排名", "本次请求中成功返回的目录结果"} {
			if !strings.Contains(body.Messages[0].Content, phrase) {
				t.Fatalf("model planning context missing %q", phrase)
			}
		}
		writeQwenResponse(writer, map[string]any{"content": `{"contract_version":"ai-trend-agent-v1","response_modes":["trend"],"trend_intent":{"contract_version":"ai-trend-draft-v1","sub_queries":[{"id":"java","dimension":"technology","expressions":["java"],"ranking":{"metric":"avg_daily_active_jobs","order":"desc","limit":1}}],"time_range":{"kind":"month"},"output":{"series_metric":"daily_active_jobs","chart_type":"line"}}}`}, 4, 2)
	}))
	defer server.Close()
	provider := &QwenIntentProvider{apiKey: "test-key", endpoint: server.URL, httpClient: server.Client()}
	history := []ToolConversation{{Calls: []ToolCall{{ID: "summary", Name: ToolBatchTrendSummary, Params: json.RawMessage(`[]`)}}, Results: []ToolCallResult{{Name: ToolBatchTrendSummary, Payload: json.RawMessage(`[]`), Available: true}}}}
	turn, err := provider.FinalizeAgent(withCrossRequired(context.Background(), true), "上海 Java 岗位有多少", nil, history)
	if err != nil || len(turn.Intent) == 0 {
		t.Fatalf("cross planning turn=%#v err=%v", turn, err)
	}
}

func TestQwenFinalizesAfterRankTrendValues(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		var body struct {
			Messages []qwenTrendMessage `json:"messages"`
			Tools    []qwenTool         `json:"tools"`
			Format   json.RawMessage    `json:"response_format"`
			Result   string             `json:"result_format"`
		}
		if err := json.NewDecoder(request.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		if len(body.Tools) != 0 || body.Result != "" || !strings.Contains(string(body.Format), AgentContractVersionV1) {
			t.Fatalf("rank evidence did not request a strict final Agent response: %#v", body)
		}
		if !strings.Contains(body.Messages[0].Content, "include_secondary 只适用于 job_family") || !strings.Contains(body.Messages[0].Content, "sub_query_id 只用于 rank_trend_values 工具调用") || !strings.Contains(body.Messages[0].Content, "ranking 内的 metric、order、limit") || !strings.Contains(string(body.Format), `"if"`) || !strings.Contains(string(body.Format), `"job_family"`) {
			t.Fatalf("final Agent constraints omit the secondary-family scope: prompt=%q format=%s", body.Messages[0].Content, body.Format)
		}
		if len(body.Messages) != 3 || body.Messages[2].Role != "user" || !strings.Contains(body.Messages[2].Content, "avg_daily_active_jobs") {
			t.Fatalf("rank evidence was not provided as final context: %#v", body.Messages)
		}
		writeQwenResponse(writer, map[string]any{"content": `{"contract_version":"ai-trend-agent-v1","response_modes":["trend"],"trend_intent":{"contract_version":"ai-trend-draft-v1","sub_queries":[{"id":"projects","dimension":"project","expressions":["*"],"ranking":{"metric":"avg_daily_active_jobs","order":"desc","limit":8}}],"time_range":{"kind":"month"},"output":{"series_metric":"daily_active_jobs","chart_type":"line"}}}`}, 4, 2)
	}))
	defer server.Close()
	provider := &QwenIntentProvider{apiKey: "test-key", endpoint: server.URL, httpClient: server.Client()}
	history := []ToolConversation{{
		Calls:   []ToolCall{{ID: "rank", Name: ToolRankTrendValues, Params: json.RawMessage(`{"dimension":"project","range":"month","metric":"avg_daily_active_jobs","limit":8,"sub_query_id":"projects"}`)}},
		Results: []ToolCallResult{{Name: ToolRankTrendValues, Payload: json.RawMessage(`[{"value":"alpha","label":"Alpha","avg_daily_active_jobs":3}]`), Available: true}},
	}}
	turn, err := provider.FinalizeAgent(context.Background(), "哪些项目的岗位最多？", nil, history)
	if err != nil || len(turn.Intent) == 0 || turn.InputTokens != 4 || turn.OutputTokens != 2 {
		t.Fatalf("rank final turn=%#v err=%v", turn, err)
	}
}

func TestQwenIntentProviderAddsRepairInstructionAfterModelCorrectableToolError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		var body struct {
			Messages []qwenTrendMessage `json:"messages"`
		}
		if err := json.NewDecoder(request.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		if len(body.Messages) < 2 || !strings.Contains(body.Messages[1].Content, "上一轮工具调用失败") || !strings.Contains(body.Messages[1].Content, "修正参数") {
			t.Fatalf("repair instruction missing from model prompt: %#v", body.Messages)
		}
		writeQwenResponse(writer, map[string]any{"content": "", "tool_calls": []any{map[string]any{
			"id": "call-formal-category", "type": "function",
			"function": map[string]string{"name": string(ToolListCategoryValues), "arguments": `{"category":"databases-and-storage"}`},
		}}}, 4, 2)
	}))
	defer server.Close()
	provider := &QwenIntentProvider{apiKey: "test-key", endpoint: server.URL, httpClient: server.Client()}
	history := []ToolConversation{{
		Calls:   []ToolCall{{ID: "bad-category", Name: ToolListCategoryValues, Params: json.RawMessage(`{"category":"database"}`)}},
		Results: []ToolCallResult{{Name: ToolListCategoryValues, Available: false, SafeError: &SafeError{Code: ErrorInvalidValue, Field: "category", Message: "technology category must be a current formal category value or label"}}},
	}}
	turn, err := provider.PlanTrendTools(context.Background(), "哪些数据库？", nil, history)
	if err != nil || len(turn.ToolCalls) != 1 || turn.ToolCalls[0].Name != ToolListCategoryValues {
		t.Fatalf("corrective tool turn=%#v err=%v", turn, err)
	}
}

func TestQwenIntentProviderDoesNotTreatBackendFailureAsParameterCorrection(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		var body struct {
			Messages []qwenTrendMessage `json:"messages"`
		}
		if err := json.NewDecoder(request.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		if strings.Contains(body.Messages[1].Content, "修正参数") {
			t.Fatalf("backend failure was presented as parameter correction: %#v", body.Messages[1])
		}
		writeQwenResponse(writer, map[string]any{"content": "", "tool_calls": []any{map[string]any{
			"id": "retry-summary", "type": "function",
			"function": map[string]string{"name": string(ToolBatchTrendSummary), "arguments": `[{"dimension":"project","value":"alpha","range":"month"}]`},
		}}}, 4, 2)
	}))
	defer server.Close()
	provider := &QwenIntentProvider{apiKey: "test-key", endpoint: server.URL, httpClient: server.Client()}
	history := []ToolConversation{{
		Calls:   []ToolCall{{ID: "summary", Name: ToolBatchTrendSummary, Params: json.RawMessage(`[]`)}},
		Results: []ToolCallResult{{Name: ToolBatchTrendSummary, Available: false, SafeError: &SafeError{Code: ErrorBackendFailure, Field: "serving", Message: "tool execution failed"}}},
	}}
	if _, err := provider.PlanTrendTools(context.Background(), "哪些项目？", nil, history); err != nil {
		t.Fatal(err)
	}
}

func TestQwenIntentProviderClassifiesServiceModesWithStrictNoToolRequest(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		var body struct {
			Messages []qwenTrendMessage `json:"messages"`
			Tools    []qwenTool         `json:"tools"`
			Format   json.RawMessage    `json:"response_format"`
			Max      int                `json:"max_tokens"`
		}
		if err := json.NewDecoder(request.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		if len(body.Messages) != 2 || len(body.Tools) != 0 || body.Max != 180 || !strings.Contains(body.Messages[0].Content, "service_tags") || !strings.Contains(string(body.Format), ServiceModeContractVersionV1) {
			t.Fatalf("classification request = %#v format=%s", body, body.Format)
		}
		writeQwenResponse(writer, map[string]any{"content": `{"contract_version":"ai-trend-service-mode-v1","service_tags":["guidance","trend"]}`}, 41, 8)
	}))
	defer server.Close()
	provider := &QwenIntentProvider{apiKey: "test-key", endpoint: server.URL, httpClient: server.Client()}
	classification, input, output, err := provider.ClassifyServiceModes(context.Background(), "比较 Go 和 Python，并说明如何修改")
	if err != nil || input != 41 || output != 8 || len(classification.ServiceTags) != 2 || classification.ServiceTags[0] != ServiceTagTrend || classification.ServiceTags[1] != ServiceTagGuidance {
		t.Fatalf("classification=%#v usage=%d/%d err=%v", classification, input, output, err)
	}
}

func TestQwenIntentProviderDecidesQueryShapeWithJSONObjectNoToolRequest(t *testing.T) {
	requests := 0
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		requests++
		var body struct {
			Messages []qwenTrendMessage      `json:"messages"`
			Tools    []qwenTool              `json:"tools"`
			Format   qwenTrendResponseFormat `json:"response_format"`
			Max      *int                    `json:"max_tokens"`
			Model    string                  `json:"model"`
		}
		if err := json.NewDecoder(request.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		if body.Model != "qwen-plus" || len(body.Tools) != 0 || body.Max != nil || body.Format.Type != "json_object" || body.Format.JSONSchema != nil {
			t.Fatalf("query shape request is not JSON-object and tool-free: %#v", body)
		}
		if len(body.Messages) != 2 || !strings.Contains(body.Messages[0].Content, "查询形状") || !strings.Contains(body.Messages[1].Content, "后台岗位主要用了哪些技术") {
			t.Fatalf("query shape messages = %#v", body.Messages)
		}
		if requests == 1 {
			if strings.Contains(body.Messages[1].Content, "证据") {
				t.Fatalf("initial query shape request unexpectedly has correction evidence: %q", body.Messages[1].Content)
			}
		} else {
			if !strings.Contains(body.Messages[1].Content, "后台") || !strings.Contains(body.Messages[1].Content, "主要用了哪些技术") || !strings.Contains(body.Messages[1].Content, "filter") || !strings.Contains(body.Messages[1].Content, "group") || strings.Contains(body.Messages[1].Content, "backend") {
				t.Fatalf("query shape correction leaked or omitted evidence: %q", body.Messages[1].Content)
			}
		}
		writeQwenResponse(writer, map[string]any{"content": `{"contract_version":"ai-trend-query-shape-v1","sub_queries":[{"id":"backend-technologies","kind":"cross","filters":[{"dimension":"job_family","user_term":"后台","role":"include"}],"group_by":{"dimension":"technology","user_term":"主要用了哪些技术"},"statistic":"current_effective_jobs","order":"desc","limit":8,"independent_curves":true}]}`}, 23, 9)
	}))
	defer server.Close()

	provider := &QwenIntentProvider{apiKey: "test-key", endpoint: server.URL, httpClient: server.Client()}
	query := "后台岗位主要用了哪些技术？"
	first, input, output, err := provider.DecideQueryShapeUsage(context.Background(), query, nil)
	if err != nil || input != 23 || output != 9 || len(first.SubQueries) != 1 || first.SubQueries[0].Kind != QueryShapeCross {
		t.Fatalf("initial query shape = %#v usage=%d/%d err=%v", first, input, output, err)
	}
	second, err := provider.DecideQueryShape(context.Background(), query, &QueryShapeCorrection{Evidence: []QueryShapeEvidence{
		{UserTerm: "后台", Dimension: DimensionJobFamily, Role: QueryShapeEvidenceFilter},
		{UserTerm: "主要用了哪些技术", Dimension: DimensionTechnology, Role: QueryShapeEvidenceGroup},
	}})
	if err != nil || len(second.SubQueries) != 1 || requests != 2 {
		t.Fatalf("corrected query shape = %#v requests=%d err=%v", second, requests, err)
	}
}

func TestQwenIntentProviderQueryShapeModelStaysScopedToQueryShapeTurns(t *testing.T) {
	type requestProfile struct {
		model      string
		format     string
		schemaName string
		strict     bool
		hasTools   bool
		hasMax     bool
	}
	var models []string
	var profiles []requestProfile
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		var body struct {
			Model          string                  `json:"model"`
			Tools          []qwenTool              `json:"tools"`
			ResultFormat   string                  `json:"result_format"`
			ResponseFormat qwenTrendResponseFormat `json:"response_format"`
			MaxTokens      *int                    `json:"max_tokens"`
		}
		if err := json.NewDecoder(request.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		models = append(models, body.Model)
		profile := requestProfile{model: body.Model, format: body.ResponseFormat.Type, hasTools: len(body.Tools) > 0, hasMax: body.MaxTokens != nil}
		if body.ResponseFormat.JSONSchema != nil {
			profile.schemaName = body.ResponseFormat.JSONSchema.Name
			profile.strict = body.ResponseFormat.JSONSchema.Strict
		}
		profiles = append(profiles, profile)
		switch {
		case body.ResponseFormat.Type == "json_object" || body.ResponseFormat.Type == "json_schema" && body.ResponseFormat.JSONSchema != nil && body.ResponseFormat.JSONSchema.Name == QueryShapeContractVersionV1:
			writeQwenResponse(writer, map[string]any{"content": `{"contract_version":"ai-trend-query-shape-v1","sub_queries":[{"id":"ordinary-1","kind":"ordinary","filters":[],"group_by":null,"statistic":"","order":"","limit":0,"independent_curves":false}]}`}, 7, 3)
		case len(body.Tools) > 0:
			writeQwenResponse(writer, map[string]any{"tool_calls": []any{map[string]any{
				"id": "values", "type": "function", "function": map[string]string{"name": string(ToolListAvailableValues), "arguments": `{"dimension":"technology"}`},
			}}}, 7, 3)
		case body.ResponseFormat.Type == "json_schema" && body.ResponseFormat.JSONSchema != nil && body.ResponseFormat.JSONSchema.Name == ServiceModeContractVersionV1:
			writeQwenResponse(writer, map[string]any{"content": `{"contract_version":"ai-trend-service-mode-v1","service_tags":["trend"]}`}, 7, 3)
		default:
			writeQwenResponse(writer, map[string]any{"content": `{"contract_version":"ai-trend-agent-v1","response_modes":["guidance"]}`}, 7, 3)
		}
	}))
	defer server.Close()

	provider := &QwenIntentProvider{apiKey: "test-key", endpoint: server.URL, httpClient: server.Client()}
	flashContext, err := WithQueryShapeModel(context.Background(), qwenQueryShapeFlashModel)
	if err != nil {
		t.Fatal(err)
	}
	query := "C++ 的岗位数量趋势"
	if _, _, _, err := provider.DecideQueryShapeUsage(flashContext, query, nil); err != nil {
		t.Fatalf("flash initial query shape: %v", err)
	}
	if _, err := provider.DecideQueryShape(flashContext, query, &QueryShapeCorrection{Evidence: []QueryShapeEvidence{{UserTerm: "C++", Dimension: DimensionTechnology, Role: QueryShapeEvidenceFilter}}}); err != nil {
		t.Fatalf("flash corrected query shape: %v", err)
	}
	if _, _, _, err := provider.ClassifyServiceModes(flashContext, query); err != nil {
		t.Fatalf("classification with comparison context: %v", err)
	}
	if _, err := provider.PlanTrendTools(flashContext, query, nil, nil); err != nil {
		t.Fatalf("tool planning with comparison context: %v", err)
	}
	if _, err := provider.FinalizeAgent(flashContext, query, nil, nil); err != nil {
		t.Fatalf("final delivery with comparison context: %v", err)
	}
	if _, err := provider.DecideQueryShape(context.Background(), query, nil); err != nil {
		t.Fatalf("default query shape: %v", err)
	}
	wantModels := []string{
		qwenQueryShapeFlashModel, qwenQueryShapeFlashModel,
		qwenQueryShapeModel, qwenQueryShapeModel, qwenQueryShapeModel, qwenQueryShapeModel,
	}
	if !slices.Equal(models, wantModels) {
		t.Fatalf("models=%#v want=%#v", models, wantModels)
	}
	wantProfiles := []requestProfile{
		{model: qwenQueryShapeFlashModel, format: "json_schema", schemaName: QueryShapeContractVersionV1, strict: true},
		{model: qwenQueryShapeFlashModel, format: "json_schema", schemaName: QueryShapeContractVersionV1, strict: true},
		{model: qwenQueryShapeModel, format: "json_schema", schemaName: ServiceModeContractVersionV1, strict: true, hasMax: true},
		{model: qwenQueryShapeModel, hasTools: true, hasMax: true},
		{model: qwenQueryShapeModel, format: "json_schema", schemaName: AgentContractVersionV1, strict: true, hasMax: true},
		{model: qwenQueryShapeModel, format: "json_object"},
	}
	if !slices.Equal(profiles, wantProfiles) {
		t.Fatalf("profiles=%#v want=%#v", profiles, wantProfiles)
	}
}

func TestQwenIntentProviderNormalizesClosedJSONObjectQueryShapeCompatibility(t *testing.T) {
	tests := []struct {
		name          string
		query         string
		content       string
		wantKind      QueryShapeKind
		wantFilters   int
		wantStatistic QueryShapeStatistic
	}{
		{
			name:     "ordinary single include",
			query:    "C++ 的岗位数量趋势",
			content:  `{"contract_version":"ai-trend-query-shape-v1","sub_queries":[{"id":"cpp","kind":"ordinary","filters":[{"dimension":"technology","user_term":"C++","role":"include"}],"group_by":null,"statistic":"","order":"","limit":0,"independent_curves":false}]}`,
			wantKind: QueryShapeOrdinary, wantFilters: 0,
		},
		{
			name:     "cross count alias",
			query:    "后台岗位主要用了哪些技术？",
			content:  `{"contract_version":"ai-trend-query-shape-v1","sub_queries":[{"id":"backend-technologies","kind":"cross","filters":[{"dimension":"job_family","user_term":"后台","role":"include"}],"group_by":{"dimension":"technology","user_term":"主要用了哪些技术"},"statistic":"count","order":"desc","limit":8,"independent_curves":true}]}`,
			wantKind: QueryShapeCross, wantFilters: 1, wantStatistic: QueryShapeCurrentEffectiveJobs,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
				writeQwenResponse(writer, map[string]any{"content": test.content}, 5, 3)
			}))
			defer server.Close()
			provider := &QwenIntentProvider{apiKey: "test-key", endpoint: server.URL, httpClient: server.Client()}
			decision, err := provider.DecideQueryShape(context.Background(), test.query, nil)
			if err != nil || len(decision.SubQueries) != 1 {
				t.Fatalf("decision=%#v err=%v", decision, err)
			}
			subQuery := decision.SubQueries[0]
			if subQuery.Kind != test.wantKind || len(subQuery.Filters) != test.wantFilters || subQuery.Statistic != test.wantStatistic {
				t.Fatalf("normalized query shape=%#v", subQuery)
			}
		})
	}
}

func TestQwenIntentProviderRejectsOpenEndedJSONObjectQueryShapeCompatibility(t *testing.T) {
	tests := []struct {
		name    string
		content string
	}{
		{
			name:    "ordinary exclude",
			content: `{"contract_version":"ai-trend-query-shape-v1","sub_queries":[{"id":"cpp","kind":"ordinary","filters":[{"dimension":"technology","user_term":"C++","role":"exclude"}],"group_by":null,"statistic":"","order":"","limit":0,"independent_curves":false}]}`,
		},
		{
			name:    "ordinary multiple filters",
			content: `{"contract_version":"ai-trend-query-shape-v1","sub_queries":[{"id":"cpp","kind":"ordinary","filters":[{"dimension":"technology","user_term":"C++","role":"include"},{"dimension":"job_family","user_term":"岗位","role":"include"}],"group_by":null,"statistic":"","order":"","limit":0,"independent_curves":false}]}`,
		},
		{
			name:    "ordinary foreign term",
			content: `{"contract_version":"ai-trend-query-shape-v1","sub_queries":[{"id":"cpp","kind":"ordinary","filters":[{"dimension":"technology","user_term":"Go","role":"include"}],"group_by":null,"statistic":"","order":"","limit":0,"independent_curves":false}]}`,
		},
		{
			name:    "unknown cross statistic",
			content: `{"contract_version":"ai-trend-query-shape-v1","sub_queries":[{"id":"backend-technologies","kind":"cross","filters":[{"dimension":"job_family","user_term":"后台","role":"include"}],"group_by":{"dimension":"technology","user_term":"主要用了哪些技术"},"statistic":"total","order":"desc","limit":8,"independent_curves":true}]}`,
		},
		{
			name:    "unknown field",
			content: `{"contract_version":"ai-trend-query-shape-v1","extra":true,"sub_queries":[{"id":"cpp","kind":"ordinary","filters":[],"group_by":null,"statistic":"","order":"","limit":0,"independent_curves":false}]}`,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
				writeQwenResponse(writer, map[string]any{"content": test.content}, 5, 3)
			}))
			defer server.Close()
			provider := &QwenIntentProvider{apiKey: "test-key", endpoint: server.URL, httpClient: server.Client()}
			if _, err := provider.DecideQueryShape(context.Background(), "C++ 的岗位数量趋势", nil); err == nil {
				t.Fatal("open-ended compatibility response was accepted")
			}
		})
	}
}

func TestQwenIntentProviderMapsQueryShapeEmptyInvalidAndTimeoutResponses(t *testing.T) {
	t.Run("empty response", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
			writeQwenResponse(writer, map[string]any{"content": ""}, 2, 1)
		}))
		defer server.Close()
		provider := &QwenIntentProvider{apiKey: "test-key", endpoint: server.URL, httpClient: server.Client()}
		_, _, _, err := provider.DecideQueryShapeUsage(context.Background(), "C++ 的岗位数量趋势", nil)
		if contractErr, ok := err.(*ContractError); !ok || contractErr.Code != ErrorMissingField || contractErr.Field != "query_shape" {
			t.Fatalf("err = %#v", err)
		}
	})
	t.Run("invalid response", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
			writeQwenResponse(writer, map[string]any{"content": `{"contract_version":"ai-trend-query-shape-v1","sub_queries":[]}`}, 2, 1)
		}))
		defer server.Close()
		provider := &QwenIntentProvider{apiKey: "test-key", endpoint: server.URL, httpClient: server.Client()}
		_, _, _, err := provider.DecideQueryShapeUsage(context.Background(), "C++ 的岗位数量趋势", nil)
		if contractErr, ok := err.(*ContractError); !ok || contractErr.Code != ErrorLimitExceeded || contractErr.Field != "sub_queries" {
			t.Fatalf("err = %#v", err)
		}
	})
	t.Run("timeout", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
			time.Sleep(100 * time.Millisecond)
		}))
		defer server.Close()
		provider := &QwenIntentProvider{apiKey: "test-key", endpoint: server.URL, httpClient: server.Client()}
		ctx, cancel := context.WithTimeout(context.Background(), 25*time.Millisecond)
		defer cancel()
		_, _, _, err := provider.DecideQueryShapeUsage(ctx, "C++ 的岗位数量趋势", nil)
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("err = %#v", err)
		}
	})
}

func TestQwenIntentProviderUsesServerDeterminedServiceTagsInPlannerPrompt(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		var body struct {
			Messages []qwenTrendMessage `json:"messages"`
		}
		if err := json.NewDecoder(request.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		if len(body.Messages) != 2 || !strings.Contains(body.Messages[1].Content, `service_tags 为 ["trend","guidance"]`) || !strings.Contains(body.Messages[1].Content, "不要重新判断或修改服务类别") {
			t.Fatalf("planner prompt did not carry server tags: %#v", body.Messages)
		}
		writeQwenResponse(writer, map[string]any{"content": "", "tool_calls": []any{map[string]any{
			"id": "call-summary", "type": "function",
			"function": map[string]string{"name": string(ToolBatchTrendSummary), "arguments": `[{"dimension":"technology","value":"go","range":"month"}]`},
		}}}, 4, 2)
	}))
	defer server.Close()
	provider := &QwenIntentProvider{apiKey: "test-key", endpoint: server.URL, httpClient: server.Client()}
	ctx := withServiceTags(context.Background(), []ServiceTag{ServiceTagTrend, ServiceTagGuidance})
	turn, err := provider.PlanTrendTools(ctx, "比较 Go 并说明如何修改", nil, nil)
	if err != nil || len(turn.ToolCalls) != 1 || turn.ToolCalls[0].Name != ToolBatchTrendSummary {
		t.Fatalf("planner turn = %#v err=%v", turn, err)
	}
}

func TestQwenIntentProviderSendsTrendSpecificAgentSchema(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		var body struct {
			ResponseFormat qwenTrendResponseFormat `json:"response_format"`
		}
		if err := json.NewDecoder(request.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		if body.ResponseFormat.JSONSchema == nil {
			t.Fatal("Agent response format does not include a JSON Schema")
		}
		if !agentSchemaRequiresTrendIntent(body.ResponseFormat.JSONSchema.Schema) {
			t.Fatalf("Agent schema does not require trend_intent for trend mode: %s", body.ResponseFormat.JSONSchema.Schema)
		}
		writeQwenResponse(writer, map[string]any{"content": `{"contract_version":"ai-trend-agent-v1","response_modes":["trend"],"trend_intent":{"contract_version":"ai-trend-draft-v1","sub_queries":[{"id":"databases","dimension":"technology","expressions":["mysql"],"ranking":{"metric":"avg_daily_active_jobs","order":"desc","limit":1}}],"time_range":{"kind":"month"},"output":{"series_metric":"daily_active_jobs","chart_type":"line"}}}`}, 4, 2)
	}))
	defer server.Close()
	provider := &QwenIntentProvider{apiKey: "test-key", endpoint: server.URL, httpClient: server.Client()}
	history := []ToolConversation{{
		Calls:   []ToolCall{{ID: "summary", Name: ToolBatchTrendSummary, Params: json.RawMessage(`[{"dimension":"technology","value":"mysql","range":"month"}]`)}},
		Results: []ToolCallResult{{Name: ToolBatchTrendSummary, Available: true, Payload: json.RawMessage(`[{"curve":{"dimension":"technology","value":"mysql"},"average_daily_active_jobs":12}]`)}},
	}}
	if _, err := provider.FinalizeAgent(withServiceTags(context.Background(), []ServiceTag{ServiceTagTrend}), "哪些数据库正在被使用？", nil, history); err != nil {
		t.Fatal(err)
	}
}

func TestAgentSchemaForGuidanceServiceTagsAllowsIntentFreeEnvelope(t *testing.T) {
	if agentSchemaRequiresTrendIntent(json.RawMessage(agentSchemaForServiceTags([]ServiceTag{ServiceTagGuidance}))) {
		t.Fatal("guidance schema unexpectedly requires trend_intent")
	}
}

func TestQwenIntentProviderRequestsEvidenceAfterInitialTrendContractCorrection(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		var body struct {
			Messages []qwenTrendMessage `json:"messages"`
			Tools    []qwenTool         `json:"tools"`
		}
		if err := json.NewDecoder(request.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		if len(body.Tools) == 0 {
			t.Fatal("initial trend correction did not keep planning tools available")
		}
		if len(body.Messages) != 2 || !strings.Contains(body.Messages[1].Content, "请先调用必要的正式值或趋势摘要工具") || strings.Contains(body.Messages[1].Content, "请只返回修正后的 JSON") {
			t.Fatalf("initial trend correction asked for final JSON instead of evidence: %#v", body.Messages)
		}
		writeQwenResponse(writer, map[string]any{"content": "", "tool_calls": []any{map[string]any{
			"id": "call-summary", "type": "function",
			"function": map[string]string{"name": string(ToolBatchTrendSummary), "arguments": `[{"dimension":"technology","value":"mysql","range":"month"}]`},
		}}}, 4, 2)
	}))
	defer server.Close()
	provider := &QwenIntentProvider{apiKey: "test-key", endpoint: server.URL, httpClient: server.Client()}
	correction := &ContractError{Code: ErrorMissingField, Field: "trend_intent", Message: "trend mode requires a trend Intent"}
	turn, err := provider.PlanTrendTools(withServiceTags(context.Background(), []ServiceTag{ServiceTagTrend}), "哪些数据库正在被使用？", correction, nil)
	if err != nil || len(turn.ToolCalls) != 1 || turn.ToolCalls[0].Name != ToolBatchTrendSummary {
		t.Fatalf("corrected turn = %#v err=%v", turn, err)
	}
}

func agentSchemaRequiresTrendIntent(raw json.RawMessage) bool {
	var schema struct {
		Required   []string `json:"required"`
		Properties map[string]struct {
			Type string `json:"type"`
		} `json:"properties"`
	}
	if err := json.Unmarshal(raw, &schema); err != nil {
		return false
	}
	intent, exists := schema.Properties["trend_intent"]
	return exists && intent.Type == "object" && stringSliceContains(schema.Required, "trend_intent")
}

func stringSliceContains(values []string, expected string) bool {
	for _, value := range values {
		if value == expected {
			return true
		}
	}
	return false
}

func TestQwenIntentProviderMapsClassificationFailures(t *testing.T) {
	tests := []struct {
		name       string
		statusCode int
		body       string
		wantCode   SafeErrorCode
	}{
		{name: "provider failure", statusCode: http.StatusBadGateway, body: `upstream unavailable`, wantCode: ErrorProviderFailure},
		{name: "invalid json", statusCode: http.StatusOK, body: `{"choices":[{"message":{"content":"not-json"}}],"usage":{"prompt_tokens":2,"completion_tokens":1}}`, wantCode: ErrorInvalidJSON},
		{name: "unknown tag", statusCode: http.StatusOK, body: `{"choices":[{"message":{"content":"{\"contract_version\":\"ai-trend-service-mode-v1\",\"service_tags\":[\"trend\",\"export\"]}"}}],"usage":{"prompt_tokens":2,"completion_tokens":1}}`, wantCode: ErrorInvalidEnum},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
				writer.WriteHeader(test.statusCode)
				_, _ = writer.Write([]byte(test.body))
			}))
			defer server.Close()
			provider := &QwenIntentProvider{apiKey: "test-key", endpoint: server.URL, httpClient: server.Client()}
			_, _, _, err := provider.ClassifyServiceModes(context.Background(), "你好")
			if err == nil {
				t.Fatal("classification failure was accepted")
			}
			contractErr, ok := err.(*ContractError)
			if !ok || contractErr.Code != test.wantCode {
				t.Fatalf("classification error = %#v, want %s", err, test.wantCode)
			}
		})
	}
}

func TestQwenIntentProviderPropagatesClassificationTimeout(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		time.Sleep(100 * time.Millisecond)
	}))
	defer server.Close()
	provider := &QwenIntentProvider{apiKey: "test-key", endpoint: server.URL, httpClient: server.Client()}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Millisecond)
	defer cancel()
	_, _, _, err := provider.ClassifyServiceModes(ctx, "你好")
	if err == nil || !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("classification timeout = %v, want deadline exceeded", err)
	}
}

func TestQwenIntentProviderKeepsToolCallsWhenMessageAlsoHasText(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		writeQwenResponse(writer, map[string]any{
			"content": "我会先读取项目候选。",
			"tool_calls": []any{map[string]any{
				"id": "call-projects", "type": "function",
				"function": map[string]string{"name": string(ToolListAvailableValues), "arguments": `{"dimension":"project"}`},
			}},
		}, 10, 4)
	}))
	defer server.Close()
	provider := &QwenIntentProvider{apiKey: "test-key", endpoint: server.URL, httpClient: server.Client()}
	turn, err := provider.PlanTrendTools(context.Background(), "哪些项目岗位最多？并说明怎么修改", nil, nil)
	if err != nil || len(turn.ToolCalls) != 1 || turn.ToolCalls[0].Name != ToolListAvailableValues {
		t.Fatalf("turn = %#v err=%v", turn, err)
	}
}

func TestQwenPlannerRejectsStructuredFinalPayloadAlongsideToolCalls(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		var body struct {
			Tools  []qwenTool      `json:"tools"`
			Format json.RawMessage `json:"response_format"`
		}
		if err := json.NewDecoder(request.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		if len(body.Tools) == 0 || len(body.Format) != 0 {
			t.Fatalf("planning request mixed tool and strict-final protocols: %#v", body)
		}
		writeQwenResponse(writer, map[string]any{
			"content": `{"contract_version":"ai-trend-agent-v1","response_modes":["trend"]}`,
			"tool_calls": []any{map[string]any{
				"id": "summary", "type": "function",
				"function": map[string]string{"name": string(ToolBatchTrendSummary), "arguments": `[{"dimension":"technology","value":"mysql","range":"month"}]`},
			}},
		}, 12, 8)
	}))
	defer server.Close()
	provider := &QwenIntentProvider{apiKey: "test-key", endpoint: server.URL, httpClient: server.Client()}
	turn, err := provider.PlanTrendTools(context.Background(), "哪些数据库正在使用？", nil, nil)
	contractErr, ok := err.(*ContractError)
	if !ok || contractErr.Code != ErrorInvalidCombination || contractErr.Phase != AgentTurnPhasePlanning || turn.InputTokens != 12 || turn.OutputTokens != 8 {
		t.Fatalf("turn=%#v err=%#v", turn, err)
	}
}

func TestQwenFinalizerRejectsToolCalls(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		var body struct {
			Tools  []qwenTool      `json:"tools"`
			Format json.RawMessage `json:"response_format"`
		}
		if err := json.NewDecoder(request.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		if len(body.Tools) != 0 || !strings.Contains(string(body.Format), AgentContractVersionV1) {
			t.Fatalf("final request did not isolate strict final protocol: %#v", body)
		}
		writeQwenResponse(writer, map[string]any{"content": "", "tool_calls": []any{map[string]any{
			"id": "unexpected", "type": "function",
			"function": map[string]string{"name": string(ToolBatchTrendSummary), "arguments": `[]`},
		}}}, 12, 8)
	}))
	defer server.Close()
	provider := &QwenIntentProvider{apiKey: "test-key", endpoint: server.URL, httpClient: server.Client()}
	turn, err := provider.FinalizeAgent(context.Background(), "哪些数据库正在使用？", nil, []ToolConversation{{
		Calls:   []ToolCall{{ID: "summary", Name: ToolBatchTrendSummary, Params: json.RawMessage(`[]`)}},
		Results: []ToolCallResult{{Name: ToolBatchTrendSummary, Available: true, Payload: json.RawMessage(`[{"curve":{"dimension":"technology","value":"mysql"},"average_daily_active_jobs":12}]`)}},
	}})
	contractErr, ok := err.(*ContractError)
	if !ok || contractErr.Code != ErrorInvalidCombination || contractErr.Phase != AgentTurnPhaseFinalDelivery || turn.InputTokens != 12 || turn.OutputTokens != 8 {
		t.Fatalf("turn=%#v err=%#v", turn, err)
	}
}

func TestQwenIntentProviderFallsBackToGuidanceForInitialPlainText(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		writeQwenResponse(writer, map[string]any{"content": "你好，我可以帮助你分析趋势。"}, 11, 7)
	}))
	defer server.Close()
	provider := &QwenIntentProvider{apiKey: "test-key", endpoint: server.URL, httpClient: server.Client()}
	turn, err := provider.FinalizeAgent(context.Background(), "你好", nil, nil)
	if err != nil || string(turn.Intent) != `{"contract_version":"ai-trend-agent-v1","response_modes":["guidance"]}` || turn.InputTokens != 11 || turn.OutputTokens != 7 {
		t.Fatalf("turn = %#v err=%v", turn, err)
	}
}

func writeQwenResponse(writer http.ResponseWriter, message map[string]any, promptTokens, completionTokens int) {
	writer.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(writer).Encode(map[string]any{
		"choices": []any{map[string]any{"message": message}},
		"usage":   map[string]int{"prompt_tokens": promptTokens, "completion_tokens": completionTokens, "total_tokens": promptTokens + completionTokens},
	})
}

func TestMarshalToolResultForModelOmitsInternalCallMetadata(t *testing.T) {
	data := marshalToolResultForModel(ToolCallResult{
		Name:       ToolBatchTrendSummary,
		CallNumber: 19,
		Payload:    json.RawMessage(`[{"curve":{"value":"cpp"}}]`),
		SafeError:  &SafeError{Code: ErrorBackendFailure, Message: "tool execution failed"},
	})
	if strings.Contains(string(data), "CallNumber") || strings.Contains(string(data), "19") || !strings.Contains(string(data), "cpp") || !strings.Contains(string(data), "backend_failure") {
		t.Fatalf("model tool result leaked or dropped safe data: %s", data)
	}
}

func TestUnwrapIntentEnvelopeAcceptsProviderWrapper(t *testing.T) {
	content := []byte(`{"intent":{"contract_version":"ai-trend-draft-v1"}}`)
	if got := string(unwrapIntentEnvelope(content)); got != `{"contract_version":"ai-trend-draft-v1"}` {
		t.Fatalf("unwrapped intent = %s", got)
	}
	plain := []byte(`{"contract_version":"ai-trend-draft-v1"}`)
	if got := string(unwrapIntentEnvelope(plain)); got != string(plain) {
		t.Fatalf("plain intent changed = %s", got)
	}
	stringEnvelope := []byte(`{"type":"final","intent":"{\"contract_version\":\"ai-trend-draft-v1\"}"}`)
	if got := string(unwrapIntentEnvelope(stringEnvelope)); got != `{"contract_version":"ai-trend-draft-v1"}` {
		t.Fatalf("string intent envelope = %s", got)
	}
	typeEnvelope := []byte(`{"type":"final","contract_version":"ai-trend-draft-v1"}`)
	if got := string(unwrapIntentEnvelope(typeEnvelope)); got != `{"contract_version":"ai-trend-draft-v1"}` {
		t.Fatalf("type intent envelope = %s", got)
	}
}
