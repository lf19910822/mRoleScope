package aitrend

import (
	"testing"

	"mrolescope/internal/jdserving"
)

func TestDecodeQueryShapeDecisionAcceptsBoundedCrossShape(t *testing.T) {
	decision, err := DecodeQueryShapeDecision([]byte(`{
		"contract_version":"ai-trend-query-shape-v1",
		"sub_queries":[{
			"id":"backend-technologies",
			"kind":"cross",
			"filters":[{"dimension":"job_family","user_term":"后台","role":"include"}],
			"group_by":{"dimension":"technology","user_term":"主要用了哪些技术"},
			"statistic":"current_effective_jobs",
			"order":"desc",
			"limit":8,
			"independent_curves":true
		}]
	}`), "后台岗位主要用了哪些技术？")
	if err != nil {
		t.Fatal(err)
	}
	if len(decision.SubQueries) != 1 || decision.SubQueries[0].Kind != QueryShapeCross || decision.SubQueries[0].Filters[0].Role != QueryShapeInclude {
		t.Fatalf("decision = %#v", decision)
	}
}

func TestDecodeQueryShapeDecisionRejectsUnboundedOrUnsafeShapes(t *testing.T) {
	valid := `{"contract_version":"ai-trend-query-shape-v1","sub_queries":[{"id":"one","kind":"cross","filters":[{"dimension":"job_family","user_term":"后端","role":"include"}],"group_by":{"dimension":"technology","user_term":"哪些技术"},"statistic":"current_effective_jobs","order":"desc","limit":8,"independent_curves":true}]}`
	cases := map[string]string{
		"unknown execution field":   `{"contract_version":"ai-trend-query-shape-v1","sub_queries":[{"id":"one","kind":"cross","filters":[],"group_by":{"dimension":"technology","user_term":"哪些技术"},"statistic":"current_effective_jobs","order":"desc","limit":8,"independent_curves":true,"sql":"SELECT * FROM jobs"}]}`,
		"job identifier":            `{"contract_version":"ai-trend-query-shape-v1","sub_queries":[{"id":"one","kind":"cross","filters":[],"group_by":{"dimension":"technology","user_term":"哪些技术"},"statistic":"current_effective_jobs","order":"desc","limit":8,"independent_curves":true,"job_id":"raw-job"}]}`,
		"unrestricted limit":        `{"contract_version":"ai-trend-query-shape-v1","sub_queries":[{"id":"one","kind":"cross","filters":[{"dimension":"job_family","user_term":"后端","role":"include"}],"group_by":{"dimension":"technology","user_term":"哪些技术"},"statistic":"current_effective_jobs","order":"desc","limit":0,"independent_curves":true}]}`,
		"unowned user term":         `{"contract_version":"ai-trend-query-shape-v1","sub_queries":[{"id":"one","kind":"cross","filters":[{"dimension":"job_family","user_term":"后端","role":"include"}],"group_by":{"dimension":"technology","user_term":"不存在的技术"},"statistic":"current_effective_jobs","order":"desc","limit":8,"independent_curves":true}]}`,
		"unsupported statistic":     `{"contract_version":"ai-trend-query-shape-v1","sub_queries":[{"id":"one","kind":"cross","filters":[{"dimension":"job_family","user_term":"后端","role":"include"}],"group_by":{"dimension":"technology","user_term":"哪些技术"},"statistic":"daily_jd_rows","order":"desc","limit":8,"independent_curves":true}]}`,
		"cross group equals filter": `{"contract_version":"ai-trend-query-shape-v1","sub_queries":[{"id":"one","kind":"cross","filters":[{"dimension":"job_family","user_term":"后端","role":"include"}],"group_by":{"dimension":"job_family","user_term":"后端"},"statistic":"current_effective_jobs","order":"desc","limit":8,"independent_curves":true}]}`,
	}
	for name, raw := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := DecodeQueryShapeDecision([]byte(raw), "后端岗位哪些技术最多？"); err == nil {
				t.Fatal("invalid shape was accepted")
			}
		})
	}
	if _, err := DecodeQueryShapeDecision([]byte(valid), "后端岗位哪些技术最多？"); err != nil {
		t.Fatalf("valid shape rejected: %v", err)
	}
}

func TestQueryShapeDecisionKeepsSubQueryPoliciesIndependent(t *testing.T) {
	decision, err := DecodeQueryShapeDecision([]byte(`{
		"contract_version":"ai-trend-query-shape-v1",
		"sub_queries":[
			{"id":"backend-without-java","kind":"cross","filters":[{"dimension":"job_family","user_term":"后端","role":"include"},{"dimension":"technology","user_term":"Java","role":"exclude"}],"group_by":{"dimension":"technology","user_term":"哪些技术"},"statistic":"current_effective_jobs","order":"desc","limit":3,"independent_curves":true},
			{"id":"frontend","kind":"cross","filters":[{"dimension":"job_family","user_term":"前端","role":"include"}],"group_by":{"dimension":"technology","user_term":"哪些技术"},"statistic":"current_effective_jobs","order":"desc","limit":5,"independent_curves":false}
		]
	}`), "后端岗位排除 Java 后哪些技术最多？前端岗位哪些技术最多？")
	if err != nil {
		t.Fatal(err)
	}
	if len(decision.SubQueries) != 2 || decision.SubQueries[0].Limit != 3 || decision.SubQueries[1].Limit != 5 || len(decision.SubQueries[0].Filters) != 2 || decision.SubQueries[0].Filters[1].Role != QueryShapeExclude || decision.SubQueries[1].IndependentCurves {
		t.Fatalf("sub-query policies leaked: %#v", decision)
	}
}

func TestApplyQueryShapeDecisionKeepsOrderedCrossPoliciesIndependent(t *testing.T) {
	query := "后台岗位排除 Java 后技术排名前3有哪些？前端岗位技术排名前5有哪些？"
	decision, err := DecodeQueryShapeDecision([]byte(`{
		"contract_version":"ai-trend-query-shape-v1",
		"sub_queries":[
			{"id":"backend-without-java","kind":"cross","filters":[{"dimension":"job_family","user_term":"后台","role":"include"},{"dimension":"technology","user_term":"Java","role":"exclude"}],"group_by":{"dimension":"technology","user_term":"技术排名"},"statistic":"current_effective_jobs","order":"desc","limit":3,"independent_curves":true},
			{"id":"frontend","kind":"cross","filters":[{"dimension":"job_family","user_term":"前端","role":"include"}],"group_by":{"dimension":"technology","user_term":"技术排名"},"statistic":"current_effective_jobs","order":"desc","limit":5,"independent_curves":false}
		]
	}`), query)
	if err != nil {
		t.Fatal(err)
	}
	scope, err := applyQueryShapeDecision(decision, query, crossTestSnapshot())
	if err != nil {
		t.Fatal(err)
	}
	plan, err := buildApplicationCrossPlan(scope)
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.statistics.SubQueries) != 2 {
		t.Fatalf("statistics = %#v", plan.statistics)
	}
	first, second := plan.statistics.SubQueries[0], plan.statistics.SubQueries[1]
	if first.GroupBy != DimensionTechnology || first.RankingLimit == nil || *first.RankingLimit != 3 || len(first.Conditions) != 1 || first.Conditions[0].Dimension != DimensionJobFamily || first.Conditions[0].Values[0] != "backend" || len(first.Exclusions) != 1 || first.Exclusions[0].Values[0] != "java" {
		t.Fatalf("first policy = %#v", first)
	}
	if second.GroupBy != DimensionTechnology || second.RankingLimit == nil || *second.RankingLimit != 5 || len(second.Conditions) != 1 || second.Conditions[0].Dimension != DimensionJobFamily || second.Conditions[0].Values[0] != "frontend" || len(second.Exclusions) != 0 {
		t.Fatalf("second policy = %#v", second)
	}
}

func TestQueryShapeDecisionGroundsBackendTechnologyRouteInFormalSnapshot(t *testing.T) {
	query := "后台岗位主要用了哪些技术？"
	decision, err := DecodeQueryShapeDecision([]byte(`{
		"contract_version":"ai-trend-query-shape-v1",
		"sub_queries":[{
			"id":"backend-technologies",
			"kind":"cross",
			"filters":[{"dimension":"job_family","user_term":"后台","role":"include"}],
			"group_by":{"dimension":"technology","user_term":"主要用了哪些技术"},
			"statistic":"current_effective_jobs",
			"order":"desc",
			"limit":8,
			"independent_curves":true
		}]
	}`), query)
	if err != nil {
		t.Fatal(err)
	}
	scope, err := applyQueryShapeDecision(decision, query, crossTestSnapshot())
	if err != nil {
		t.Fatal(err)
	}
	plan, err := buildApplicationCrossPlan(scope)
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.statistics.SubQueries) != 1 {
		t.Fatalf("statistics plan = %#v", plan.statistics)
	}
	statistics := plan.statistics.SubQueries[0]
	if statistics.GroupBy != DimensionTechnology || len(statistics.Conditions) != 1 || statistics.Conditions[0].Dimension != DimensionJobFamily || len(statistics.Conditions[0].Values) != 1 || statistics.Conditions[0].Values[0] != "backend" {
		t.Fatalf("statistics query = %#v", statistics)
	}
}

func TestApplyQueryShapeDecisionRejectsMissingOrBroadenedFormalConditions(t *testing.T) {
	query := "后端岗位排除 Java 后哪些技术最多？"
	decision, err := DecodeQueryShapeDecision([]byte(`{
		"contract_version":"ai-trend-query-shape-v1",
		"sub_queries":[{
			"id":"backend-technologies",
			"kind":"cross",
			"filters":[{"dimension":"job_family","user_term":"后端","role":"include"}],
			"group_by":{"dimension":"technology","user_term":"哪些技术"},
			"statistic":"current_effective_jobs",
			"order":"desc",
			"limit":8,
			"independent_curves":true
		}]
	}`), query)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := applyQueryShapeDecision(decision, query, crossTestSnapshot()); err == nil {
		t.Fatal("query shape that omitted the confirmed exclusion was accepted")
	}
}

func TestHighConfidenceApplicationCrossPlanRecognizesNaturalTechnologyGrouping(t *testing.T) {
	for _, query := range []string{"后台岗位主要用了哪些技术？", "后台岗位常用什么技术？"} {
		t.Run(query, func(t *testing.T) {
			_, plan, ok := highConfidenceApplicationCrossPlan(query, crossTestSnapshot())
			if !ok || len(plan.statistics.SubQueries) != 1 {
				t.Fatalf("plan=%#v ok=%t", plan, ok)
			}
			query := plan.statistics.SubQueries[0]
			if query.GroupBy != DimensionTechnology || len(query.Conditions) != 1 || query.Conditions[0].Dimension != DimensionJobFamily || len(query.Conditions[0].Values) != 1 || query.Conditions[0].Values[0] != "backend" {
				t.Fatalf("statistics query = %#v", query)
			}
		})
	}
	if _, _, ok := highConfidenceApplicationCrossPlan("C++ 的岗位数量趋势", crossTestSnapshot()); ok {
		t.Fatal("single-dimension ordinary trend was treated as high-confidence cross statistics")
	}
}

func TestHighConfidenceApplicationCrossPlanRequiresDifferentGroupingDimension(t *testing.T) {
	snapshot := crossTestSnapshot()
	snapshot.options.Projects = append(snapshot.options.Projects, jdserving.FilterOption{Value: "bravo", Label: "Beta"})
	for _, query := range []string{
		"比较 Go 和 Python 的岗位数量趋势",
		"比较 Alpha 和 Beta 项目的岗位数量趋势",
		"上海和北京的岗位数量趋势",
	} {
		t.Run(query, func(t *testing.T) {
			if _, _, ok := highConfidenceApplicationCrossPlan(query, snapshot); ok {
				t.Fatalf("same-dimension comparison was treated as high-confidence cross statistics: %q", query)
			}
		})
	}
	if _, _, ok := highConfidenceApplicationCrossPlan("后台岗位主要用了哪些技术？", snapshot); !ok {
		t.Fatal("confirmed filter plus different grouping dimension lost high-confidence cross statistics")
	}
}
