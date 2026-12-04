package aitrend

import "testing"

func TestDecodeQueryRouteDecisionAcceptsOnlyRoute(t *testing.T) {
	decision, err := DecodeQueryRouteDecision([]byte(`{
		"contract_version":"ai-trend-query-route-v1",
		"route":"cross"
	}`))
	if err != nil {
		t.Fatal(err)
	}
	if decision.Route != QueryRouteCross {
		t.Fatalf("route = %q", decision.Route)
	}

	for name, raw := range map[string]string{
		"statistic": `{"contract_version":"ai-trend-query-route-v1","route":"cross","statistic":"current_effective_jobs"}`,
		"limit":     `{"contract_version":"ai-trend-query-route-v1","route":"cross","limit":8}`,
		"sql":       `{"contract_version":"ai-trend-query-route-v1","route":"cross","sql":"SELECT 1"}`,
		"trailing":  `{"contract_version":"ai-trend-query-route-v1","route":"cross"} {"route":"ordinary"}`,
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := DecodeQueryRouteDecision([]byte(raw)); err == nil {
				t.Fatal("route execution field was accepted")
			}
		})
	}
}

func TestDecodeCrossScopeProposalAcceptsOnlySemanticRoles(t *testing.T) {
	query := "后台岗位主要用了哪些技术？"
	proposal, err := DecodeCrossScopeProposal([]byte(`{
		"contract_version":"ai-trend-cross-scope-v1",
		"sub_queries":[{
			"filters":[{"dimension":"job_family","user_term":"后台","role":"include"}],
			"group_by":{"dimension":"technology","user_term":"主要用了哪些技术"}
		}]
	}`), query)
	if err != nil {
		t.Fatal(err)
	}
	if len(proposal.SubQueries) != 1 || proposal.SubQueries[0].GroupBy == nil || proposal.SubQueries[0].GroupBy.Dimension != DimensionTechnology {
		t.Fatalf("proposal = %#v", proposal)
	}

	for name, raw := range map[string]string{
		"statistic":  `{"contract_version":"ai-trend-cross-scope-v1","sub_queries":[{"filters":[{"dimension":"job_family","user_term":"后台","role":"include"}],"group_by":{"dimension":"technology","user_term":"主要用了哪些技术"},"statistic":"current_effective_jobs"}]}`,
		"order":      `{"contract_version":"ai-trend-cross-scope-v1","sub_queries":[{"filters":[{"dimension":"job_family","user_term":"后台","role":"include"}],"group_by":{"dimension":"technology","user_term":"主要用了哪些技术"},"order":"desc"}]}`,
		"limit":      `{"contract_version":"ai-trend-cross-scope-v1","sub_queries":[{"filters":[{"dimension":"job_family","user_term":"后台","role":"include"}],"group_by":{"dimension":"technology","user_term":"主要用了哪些技术"},"limit":8}]}`,
		"curves":     `{"contract_version":"ai-trend-cross-scope-v1","sub_queries":[{"filters":[{"dimension":"job_family","user_term":"后台","role":"include"}],"group_by":{"dimension":"technology","user_term":"主要用了哪些技术"},"independent_curves":true}]}`,
		"identifier": `{"contract_version":"ai-trend-cross-scope-v1","sub_queries":[{"id":"backend-tech","filters":[{"dimension":"job_family","user_term":"后台","role":"include"}],"group_by":{"dimension":"technology","user_term":"主要用了哪些技术"}}]}`,
		"sql":        `{"contract_version":"ai-trend-cross-scope-v1","sub_queries":[{"filters":[{"dimension":"job_family","user_term":"后台","role":"include"}],"group_by":{"dimension":"technology","user_term":"主要用了哪些技术"},"sql":"SELECT 1"}]}`,
		"unowned":    `{"contract_version":"ai-trend-cross-scope-v1","sub_queries":[{"filters":[{"dimension":"job_family","user_term":"不存在的岗位族","role":"include"}],"group_by":{"dimension":"technology","user_term":"主要用了哪些技术"}}]}`,
		"trailing":   `{"contract_version":"ai-trend-cross-scope-v1","sub_queries":[{"filters":[{"dimension":"job_family","user_term":"后台","role":"include"}],"group_by":{"dimension":"technology","user_term":"主要用了哪些技术"}}]} {}`,
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := DecodeCrossScopeProposal([]byte(raw), query); err == nil {
				t.Fatal("invalid cross scope was accepted")
			}
		})
	}
}

func TestApplyCrossScopeProposalSynthesizesApplicationExecutionPolicy(t *testing.T) {
	query := "后台岗位技术排名前3有哪些？"
	proposal, err := DecodeCrossScopeProposal([]byte(`{
		"contract_version":"ai-trend-cross-scope-v1",
		"sub_queries":[{
			"filters":[{"dimension":"job_family","user_term":"后台","role":"include"}],
			"group_by":{"dimension":"technology","user_term":"技术排名"}
		}]
	}`), query)
	if err != nil {
		t.Fatal(err)
	}

	scope, err := ApplyCrossScopeProposal(proposal, query, crossTestSnapshot())
	if err != nil {
		t.Fatal(err)
	}
	plan, err := buildApplicationCrossPlan(scope)
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.statistics.SubQueries) != 1 {
		t.Fatalf("statistics = %#v", plan.statistics)
	}
	statistics := plan.statistics.SubQueries[0]
	if statistics.ID != "scope-1-1" || statistics.Time != CrossTimeCurrent || statistics.GroupBy != DimensionTechnology || statistics.RankingLimit == nil || *statistics.RankingLimit != 3 || len(statistics.Conditions) != 1 || statistics.Conditions[0].Dimension != DimensionJobFamily || len(statistics.Conditions[0].Values) != 1 || statistics.Conditions[0].Values[0] != "backend" {
		t.Fatalf("application did not synthesize cross statistics policy: %#v", statistics)
	}
	if !plan.chart.groupRequested || plan.chart.groupBy != DimensionTechnology || plan.chart.rankingLimit != 3 {
		t.Fatalf("application did not synthesize curve policy: %#v", plan.chart)
	}
}

func TestApplyCrossScopeProposalAllowsOneVerifiedScopeToRequestTwoGroupings(t *testing.T) {
	query := "后端岗位主要用了哪些技术和哪些项目？"
	proposal, err := DecodeCrossScopeProposal([]byte(`{
		"contract_version":"ai-trend-cross-scope-v1",
		"sub_queries":[
			{"filters":[{"dimension":"job_family","user_term":"后端","role":"include"}],"group_by":{"dimension":"technology","user_term":"哪些技术"}},
			{"filters":[{"dimension":"job_family","user_term":"后端","role":"include"}],"group_by":{"dimension":"project","user_term":"哪些项目"}}
		]
	}`), query)
	if err != nil {
		t.Fatal(err)
	}
	scope, err := ApplyCrossScopeProposal(proposal, query, crossTestSnapshot())
	if err != nil {
		t.Fatalf("two verified groupings for one scope rejected: %v", err)
	}
	plan, err := buildApplicationCrossPlan(scope)
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.statistics.SubQueries) != 2 {
		t.Fatalf("statistics queries = %#v", plan.statistics)
	}
	seen := map[Dimension]bool{}
	for _, statistics := range plan.statistics.SubQueries {
		seen[statistics.GroupBy] = true
		if len(statistics.Conditions) != 1 || statistics.Conditions[0].Dimension != DimensionJobFamily || len(statistics.Conditions[0].Values) != 1 || statistics.Conditions[0].Values[0] != "backend" {
			t.Fatalf("grouping did not inherit backend scope: %#v", statistics)
		}
	}
	if !seen[DimensionTechnology] || !seen[DimensionProject] {
		t.Fatalf("missing verified groupings: %#v", plan.statistics)
	}
}

func TestApplyCrossScopeProposalRejectsDuplicateMissingOrChangedSharedScope(t *testing.T) {
	query := "后端岗位主要用了哪些技术和哪些项目？"
	valid := func(grouping string) string {
		return `{"filters":[{"dimension":"job_family","user_term":"后端","role":"include"}],"group_by":{"dimension":"` + grouping + `","user_term":"哪些` + map[string]string{"technology": "技术", "project": "项目"}[grouping] + `"}}`
	}
	for name, raw := range map[string]string{
		"duplicate grouping": `{"contract_version":"ai-trend-cross-scope-v1","sub_queries":[` + valid("technology") + `,` + valid("technology") + `]}`,
		"missing grouping":   `{"contract_version":"ai-trend-cross-scope-v1","sub_queries":[` + valid("technology") + `]}`,
		"changed scope":      `{"contract_version":"ai-trend-cross-scope-v1","sub_queries":[` + valid("technology") + `,{"filters":[{"dimension":"project","user_term":"哪些项目","role":"include"}],"group_by":{"dimension":"project","user_term":"哪些项目"}}]}`,
	} {
		t.Run(name, func(t *testing.T) {
			proposal, err := DecodeCrossScopeProposal([]byte(raw), query)
			if err == nil {
				_, err = ApplyCrossScopeProposal(proposal, query, crossTestSnapshot())
			}
			if err == nil {
				t.Fatalf("unsafe shared-scope proposal accepted: %s", raw)
			}
		})
	}
}

func TestApplyCrossScopeProposalDerivesRankingPolicyFromVerifiedWording(t *testing.T) {
	for _, testCase := range []struct {
		name                  string
		query                 string
		wantStatisticsLimit   *int
		wantChartRankingLimit int
	}{
		{name: "numbered", query: "后台岗位技术排名前3有哪些？", wantStatisticsLimit: queryRouteIntPointer(3), wantChartRankingLimit: 3},
		{name: "single result", query: "后台岗位技术排名第一名是谁？", wantStatisticsLimit: queryRouteIntPointer(1), wantChartRankingLimit: 1},
		{name: "default", query: "后台岗位技术排名有哪些？", wantChartRankingLimit: DefaultRankingLimit},
		{name: "all", query: "后台岗位技术排名全部有哪些？", wantStatisticsLimit: queryRouteIntPointer(0), wantChartRankingLimit: DefaultRankingLimit},
		{name: "every", query: "后台岗位技术排名所有有哪些？", wantStatisticsLimit: queryRouteIntPointer(0), wantChartRankingLimit: DefaultRankingLimit},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			proposal, err := DecodeCrossScopeProposal([]byte(`{
				"contract_version":"ai-trend-cross-scope-v1",
				"sub_queries":[{
					"filters":[{"dimension":"job_family","user_term":"后台","role":"include"}],
					"group_by":{"dimension":"technology","user_term":"技术排名"}
				}]
			}`), testCase.query)
			if err != nil {
				t.Fatal(err)
			}
			scope, err := ApplyCrossScopeProposal(proposal, testCase.query, crossTestSnapshot())
			if err != nil {
				t.Fatal(err)
			}
			plan, err := buildApplicationCrossPlan(scope)
			if err != nil {
				t.Fatal(err)
			}
			if len(plan.statistics.SubQueries) != 1 {
				t.Fatalf("statistics = %#v", plan.statistics)
			}
			if got := plan.statistics.SubQueries[0].RankingLimit; !sameQueryRouteOptionalInt(got, testCase.wantStatisticsLimit) {
				t.Fatalf("statistics ranking limit = %v, want %v", queryRouteOptionalIntValue(got), queryRouteOptionalIntValue(testCase.wantStatisticsLimit))
			}
			if !plan.chart.groupRequested || plan.chart.groupBy != DimensionTechnology || plan.chart.rankingLimit != testCase.wantChartRankingLimit {
				t.Fatalf("chart policy = %#v", plan.chart)
			}
		})
	}
}

func TestApplyCrossScopeProposalRejectsMissingOrBroadenedFormalConditions(t *testing.T) {
	query := "后端岗位排除 Java 后哪些技术最多？"
	for name, raw := range map[string]string{
		"missing exclusion": `{
			"contract_version":"ai-trend-cross-scope-v1",
			"sub_queries":[{
				"filters":[{"dimension":"job_family","user_term":"后端","role":"include"}],
				"group_by":{"dimension":"technology","user_term":"哪些技术"}
			}]
		}`,
		"broadened exclusion": `{
			"contract_version":"ai-trend-cross-scope-v1",
			"sub_queries":[{
				"filters":[
					{"dimension":"job_family","user_term":"后端","role":"include"},
					{"dimension":"technology","user_term":"Java","role":"include"}
				],
				"group_by":{"dimension":"technology","user_term":"哪些技术"}
			}]
		}`,
	} {
		t.Run(name, func(t *testing.T) {
			proposal, err := DecodeCrossScopeProposal([]byte(raw), query)
			if err == nil {
				_, err = ApplyCrossScopeProposal(proposal, query, crossTestSnapshot())
			}
			if err == nil {
				t.Fatal("missing or broadened formal condition was accepted")
			}
		})
	}
}

func queryRouteIntPointer(value int) *int { return &value }

func sameQueryRouteOptionalInt(actual, expected *int) bool {
	if actual == nil || expected == nil {
		return actual == expected
	}
	return *actual == *expected
}

func queryRouteOptionalIntValue(value *int) any {
	if value == nil {
		return nil
	}
	return *value
}
