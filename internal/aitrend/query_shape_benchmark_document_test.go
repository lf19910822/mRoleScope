package aitrend

import (
	"os"
	"strings"
	"testing"
)

const (
	queryShapeBenchmarkDocument = "../../Docs/开发指导/AI评测/benchmarks/v2_20261202/Flash查询形状准入Benchmark-v2.md"
	queryShapeSnapshotDocument  = "../../Docs/开发指导/AI评测/benchmarks/v2_20261202/正式筛选快照-v2_20261202.md"
	queryShapeGateDocument      = "../../Docs/开发指导/AI评测/benchmarks/v2_20261202/Flash查询形状准入规则-v2_20261202.md"
)

func TestQueryShapeFlashBenchmarkDocumentHasCompleteCaseMix(t *testing.T) {
	document, err := os.ReadFile(queryShapeBenchmarkDocument)
	if err != nil {
		t.Fatalf("read benchmark document: %v", err)
	}
	contents := string(document)
	for _, testCase := range []struct {
		prefix string
		want   int
	}{
		{prefix: "O-", want: 12},
		{prefix: "X-", want: 12},
		{prefix: "B-", want: 6},
	} {
		if got := strings.Count(contents, "\n### "+testCase.prefix); got != testCase.want {
			t.Fatalf("%s case count = %d, want %d", testCase.prefix, got, testCase.want)
		}
	}

	for _, card := range strings.Split(contents, "\n### ")[1:] {
		if !(strings.HasPrefix(card, "O-") || strings.HasPrefix(card, "X-") || strings.HasPrefix(card, "B-")) {
			continue
		}
		for _, field := range []string{
			"测试目的：", "输入字段：", "预期路由：", "预期语义范围或安全结果：", "正确解题步骤：", "快照引用：",
		} {
			if !strings.Contains(card, field) {
				t.Fatalf("benchmark card %q is missing %q", strings.SplitN(card, "\n", 2)[0], field)
			}
		}
	}
}

func TestQueryShapeFlashBenchmarkDocumentsPreserveSnapshotAndAdmissionGates(t *testing.T) {
	snapshot, err := os.ReadFile(queryShapeSnapshotDocument)
	if err != nil {
		t.Fatalf("read snapshot document: %v", err)
	}
	for _, value := range []string{
		"serving-evaluation-snapshot-v4", "252c22381b41b8872fc8fca21fc72e930f8ff56b05783577490440b64bd192f5",
		"10", "13", "2", "4", "game.genshin-impact", "databases-and-storage", "backend", "上海",
	} {
		if !strings.Contains(string(snapshot), value) {
			t.Fatalf("snapshot document is missing %q", value)
		}
	}
	for _, forbidden := range []string{"daily_series", "Authorization", "Bearer ", "postgres://"} {
		if strings.Contains(string(snapshot), forbidden) {
			t.Fatalf("snapshot document contains forbidden content %q", forbidden)
		}
	}

	gate, err := os.ReadFile(queryShapeGateDocument)
	if err != nil {
		t.Fatalf("read admission-gate document: %v", err)
	}
	for _, requirement := range []string{
		"至少 11 题", "六题都", "strict Schema", "不能把该题改由 Plus 重跑后计为 Flash 通过", "route_correction", "P50、P95",
	} {
		if !strings.Contains(string(gate), requirement) {
			t.Fatalf("admission-gate document is missing %q", requirement)
		}
	}
}
