package aitrend

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestAuditRecordIsBoundedAndIrreversible(t *testing.T) {
	created := time.Now()
	record := AuditRecord{RequestHash: HashRequest([]byte("哪些数据库")), ContractVersion: ContractVersionV1, ValidationStatus: "valid", Status: "success", CreatedAt: created, ExpiresAt: created.Add(AuditRetention)}
	if err := record.Validate(); err != nil {
		t.Fatal(err)
	}
	if len(record.RequestHash) != 64 || strings.Contains(record.RequestHash, "数据库") {
		t.Fatalf("request hash = %q", record.RequestHash)
	}
	tooMany := record
	tooMany.ToolCallCount = MaxToolCalls + 1
	if err := tooMany.Validate(); err == nil {
		t.Fatal("unbounded tool count accepted")
	}
	tooManyModes := record
	tooManyModes.ResponseModes = []ResponseMode{ResponseModeTrend, ResponseModeGuidance, ResponseModeTrend}
	if err := tooManyModes.Validate(); err == nil {
		t.Fatal("unbounded response modes accepted")
	}
}

func TestAuditRecordUsesMigrationValidationStatuses(t *testing.T) {
	created := time.Now()
	for _, status := range []string{"not_started", "valid", "invalid", "corrected"} {
		record := AuditRecord{
			RequestHash:      HashRequest([]byte(status)),
			ContractVersion:  ContractVersionV1,
			ValidationStatus: status,
			Status:           "success",
			CreatedAt:        created,
			ExpiresAt:        created.Add(AuditRetention),
		}
		if err := record.Validate(); err != nil {
			t.Fatalf("validation status %q rejected: %v", status, err)
		}
	}
}

func TestAuditRecordStoresBoundedServiceClassificationSummary(t *testing.T) {
	created := time.Now().UTC()
	record := AuditRecord{
		RequestHash: HashRequest([]byte("分类")), ContractVersion: ContractVersionV1, ValidationStatus: "valid", Status: "success",
		ServiceTags: []ServiceTag{ServiceTagTrend, ServiceTagGuidance}, ClassificationStatus: "completed",
		ClassificationInputTokenCount: 12, ClassificationOutputTokenCount: 4, ClassificationDuration: 250 * time.Millisecond,
		CreatedAt: created, ExpiresAt: created.Add(AuditRetention), ResponseModes: []ResponseMode{ResponseModeTrend, ResponseModeGuidance},
	}
	if err := record.Validate(); err != nil {
		t.Fatalf("bounded classification record rejected: %v", err)
	}
	record.ServiceTags = []ServiceTag{ServiceTagTrend, ServiceTagTrend}
	if err := record.Validate(); err == nil {
		t.Fatal("duplicate service tags accepted")
	}
}

func TestAuditRecordStoresOnlyBoundedQueryShapeOutcome(t *testing.T) {
	created := time.Now().UTC()
	for _, outcome := range []struct {
		route      QueryShapeRoute
		correction QueryShapeCorrectionStatus
	}{
		{QueryShapeRouteOrdinary, QueryShapeCorrectionNotNeeded},
		{QueryShapeRouteAICross, QueryShapeCorrectionNotNeeded},
		{QueryShapeRouteRecheckedAICross, QueryShapeCorrectionAccepted},
		{QueryShapeRouteApplicationFallback, QueryShapeCorrectionTimedOut},
		{QueryShapeRouteUnavailable, QueryShapeCorrectionInvalid},
		{}, // pre-migration rows read as safe defaults
	} {
		record := AuditRecord{
			RequestHash: HashRequest([]byte("query-shape")), ContractVersion: ContractVersionV1, ValidationStatus: "valid", Status: "success",
			QueryShapeRoute: outcome.route, QueryShapeCorrectionStatus: outcome.correction,
			CreatedAt: created, ExpiresAt: created.Add(AuditRetention),
		}
		if err := record.Validate(); err != nil {
			t.Fatalf("outcome=%#v err=%v", outcome, err)
		}
	}
	invalid := AuditRecord{RequestHash: HashRequest([]byte("invalid-query-shape")), ContractVersion: ContractVersionV1, ValidationStatus: "valid", Status: "success", QueryShapeRoute: "raw_user_text", QueryShapeCorrectionStatus: "prompt_text", CreatedAt: created, ExpiresAt: created.Add(AuditRetention)}
	if err := invalid.Validate(); err == nil {
		t.Fatal("unbounded query-shape audit values accepted")
	}
}

func TestAuditRecordMapsEveryQueryShapeTerminalWithoutSourceData(t *testing.T) {
	created := time.Now().UTC()
	for _, outcome := range []struct {
		route      QueryShapeRoute
		correction QueryShapeCorrectionStatus
	}{
		{QueryShapeRouteOrdinary, QueryShapeCorrectionNotNeeded},
		{QueryShapeRouteAICross, QueryShapeCorrectionNotNeeded},
		{QueryShapeRouteRecheckedAICross, QueryShapeCorrectionAccepted},
		{QueryShapeRouteApplicationFallback, QueryShapeCorrectionTimedOut},
	} {
		record := newAuditRecord("后台岗位主要用了哪些技术？", OrchestrationResult{
			AgentResponse:   AgentResponse{ContractVersion: AgentContractVersionV1, ResponseModes: []ResponseMode{ResponseModeTrend}},
			QueryShapeRoute: outcome.route, QueryShapeCorrectionStatus: outcome.correction,
		}, nil, 0, 0, nil, created, created.Add(time.Second), nil)
		if err := record.Validate(); err != nil || record.QueryShapeRoute != outcome.route || record.QueryShapeCorrectionStatus != outcome.correction {
			t.Fatalf("outcome=%#v record=%#v err=%v", outcome, record, err)
		}
		data, err := json.Marshal(record)
		if err != nil {
			t.Fatal(err)
		}
		for _, forbidden := range []string{"后台岗位", "主要用了哪些技术", "prompt", "model_response", "jd_body", "sql"} {
			if strings.Contains(strings.ToLower(string(data)), strings.ToLower(forbidden)) {
				t.Fatalf("audit record leaked %q: %s", forbidden, data)
			}
		}
	}
}
