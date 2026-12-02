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
