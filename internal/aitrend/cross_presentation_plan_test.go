package aitrend

import (
	"testing"

	"mrolescope/internal/jdserving"
)

func TestApplicationCrossPresentationSourcesKeepOnlyVerifiedValuesWithinCapacity(t *testing.T) {
	snapshot := crossPresentationSnapshot()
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
	scope, err := ApplyCrossScopeProposal(proposal, query, snapshot)
	if err != nil {
		t.Fatal(err)
	}
	applicationPlan, err := buildApplicationCrossPlan(scope)
	if err != nil {
		t.Fatal(err)
	}
	records := []crossStatisticsRecord{
		{query: applicationPlan.statistics.SubQueries[0], result: jdserving.CrossStatisticsResult{Total: 20, Groups: []jdserving.CrossStatisticsGroup{{Value: "go", Label: "Go", Count: 9}, {Value: "python", Label: "Python", Count: 8}, {Value: "java", Label: "Java", Count: 7}, {Value: "unity", Label: "Unity", Count: 6}, {Value: "unreal", Label: "Unreal", Count: 5}}}},
		{query: applicationPlan.statistics.SubQueries[1], result: jdserving.CrossStatisticsResult{Total: 20, Groups: []jdserving.CrossStatisticsGroup{{Value: "alpha", Label: "Alpha", Count: 9}, {Value: "beta", Label: "Beta", Count: 8}, {Value: "gamma", Label: "Gamma", Count: 7}, {Value: "delta", Label: "Delta", Count: 6}, {Value: "epsilon", Label: "Epsilon", Count: 5}}}},
	}
	presentation, err := applicationPlan.presentationPlan(records, snapshot)
	if err != nil {
		t.Fatal(err)
	}
	if !ShouldRequestCrossPresentation(presentation) {
		t.Fatalf("presentation sources should compete for capacity: %#v", presentation)
	}
	decision := DeterministicCrossPresentationDecision(presentation)
	intent, err := applicationPlan.trendIntentForPresentation(presentation, decision)
	if err != nil {
		t.Fatal(err)
	}
	if len(intent.SubQueries) > MaxCurves {
		t.Fatalf("curves exceed capacity: %#v", intent.SubQueries)
	}
	got := map[string]bool{}
	for _, subQuery := range intent.SubQueries {
		got[string(subQuery.Dimension)+":"+subQuery.Expressions[0]] = true
		if subQuery.Expressions[0] == "untrusted" {
			t.Fatalf("unverified value leaked into curve intent: %#v", intent)
		}
	}
	if !got["job_family:backend"] || !got["technology:go"] || !got["project:alpha"] {
		t.Fatalf("direct condition or verified requested ranking was dropped: %#v", intent.SubQueries)
	}
}

func crossPresentationSnapshot() *ServingSnapshot {
	snapshot := crossTestSnapshot()
	snapshot.options.Projects = []jdserving.FilterOption{
		{Value: "alpha", Label: "Alpha"}, {Value: "beta", Label: "Beta"}, {Value: "gamma", Label: "Gamma"}, {Value: "delta", Label: "Delta"}, {Value: "epsilon", Label: "Epsilon"},
	}
	return snapshot
}
