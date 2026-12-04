package aitrend

import "testing"

func TestCrossPresentationDecisionRejectsUnsafeOrIncompleteAllocations(t *testing.T) {
	plan := CrossPresentationPlan{
		Capacity: MaxCurves,
		Sources: []PresentationSource{
			{ID: "direct-backend", Kind: PresentationSourceDirect, Available: 1, Required: true, Order: 0},
			{ID: "technology-ranking", Kind: PresentationSourceRanking, Available: 6, Required: true, Order: 1},
			{ID: "project-ranking", Kind: PresentationSourceRanking, Available: 6, Required: true, Order: 2},
		},
	}
	valid := `{"contract_version":"ai-trend-cross-presentation-v1","allocations":[{"source_id":"direct-backend","count":1},{"source_id":"technology-ranking","count":4},{"source_id":"project-ranking","count":3}],"rationale":"优先保留明确范围，并为两个明确分组保留代表性趋势。"}`
	if _, err := DecodeCrossPresentationDecision([]byte(valid), plan); err != nil {
		t.Fatalf("valid bounded presentation decision rejected: %v", err)
	}

	cases := map[string]string{
		"unknown field":            `{"contract_version":"ai-trend-cross-presentation-v1","allocations":[{"source_id":"direct-backend","count":1,"value":"backend"}],"rationale":"x"}`,
		"unknown source":           `{"contract_version":"ai-trend-cross-presentation-v1","allocations":[{"source_id":"untrusted","count":1},{"source_id":"technology-ranking","count":4},{"source_id":"project-ranking","count":3}],"rationale":"x"}`,
		"over capacity":            `{"contract_version":"ai-trend-cross-presentation-v1","allocations":[{"source_id":"direct-backend","count":1},{"source_id":"technology-ranking","count":5},{"source_id":"project-ranking","count":4}],"rationale":"x"}`,
		"over source availability": `{"contract_version":"ai-trend-cross-presentation-v1","allocations":[{"source_id":"direct-backend","count":2},{"source_id":"technology-ranking","count":3},{"source_id":"project-ranking","count":3}],"rationale":"x"}`,
		"omits requested group":    `{"contract_version":"ai-trend-cross-presentation-v1","allocations":[{"source_id":"direct-backend","count":1},{"source_id":"technology-ranking","count":6}],"rationale":"x"}`,
		"unbounded rationale":      `{"contract_version":"ai-trend-cross-presentation-v1","allocations":[{"source_id":"direct-backend","count":1},{"source_id":"technology-ranking","count":4},{"source_id":"project-ranking","count":3}],"rationale":"这是一段故意写得非常非常非常非常非常非常非常非常非常非常非常非常非常非常非常非常非常非常非常非常非常非常非常非常非常非常非常非常非常非常非常非常非常非常非常非常非常非常非常非常非常非常非常非常非常非常非常非常非常非常非常非常非常非常非常非常非常长的理由。"}`,
	}
	for name, raw := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := DecodeCrossPresentationDecision([]byte(raw), plan); err == nil {
				t.Fatalf("unsafe presentation decision accepted: %s", raw)
			}
		})
	}
}

func TestCrossPresentationUsesModelOnlyForCompetingOverflowAndHasDeterministicFallback(t *testing.T) {
	underCapacity := CrossPresentationPlan{Capacity: MaxCurves, Sources: []PresentationSource{
		{ID: "direct-backend", Kind: PresentationSourceDirect, Available: 1, Required: true, Order: 0},
		{ID: "technology-ranking", Kind: PresentationSourceRanking, Available: 2, Required: true, Order: 1},
	}}
	if ShouldRequestCrossPresentation(underCapacity) {
		t.Fatal("simple plan must not invoke the presentation model")
	}

	plan := CrossPresentationPlan{Capacity: MaxCurves, Sources: []PresentationSource{
		{ID: "direct-backend", Kind: PresentationSourceDirect, Available: 1, Required: true, Order: 0},
		{ID: "technology-ranking", Kind: PresentationSourceRanking, Available: 6, Required: true, Order: 1},
		{ID: "project-ranking", Kind: PresentationSourceRanking, Available: 6, Required: true, Order: 2},
	}}
	if !ShouldRequestCrossPresentation(plan) {
		t.Fatal("competing over-capacity sources must request presentation allocation")
	}
	decision := DeterministicCrossPresentationDecision(plan)
	if err := ValidateCrossPresentationDecision(decision, plan); err != nil {
		t.Fatalf("deterministic fallback is invalid: %v", err)
	}
	got := map[string]int{}
	for _, allocation := range decision.Allocations {
		got[allocation.SourceID] = allocation.Count
	}
	if got["direct-backend"] != 1 || got["technology-ranking"] < 1 || got["project-ranking"] < 1 {
		t.Fatalf("fallback did not retain direct and requested sources: %#v", decision)
	}
}
