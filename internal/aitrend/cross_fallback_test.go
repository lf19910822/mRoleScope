package aitrend

import (
	"context"
	"errors"
	"testing"

	"mrolescope/internal/jdserving"
)

func TestSafeFallbackPlanKeepsOnlyIndependentlyVerifiedDirectConditions(t *testing.T) {
	snapshot := crossTestSnapshot()
	union := buildCrossScopeEvidence("后端岗位或上海岗位主要用了哪些技术", snapshot)
	plan, err := BuildSafeFallbackPlan(union, snapshot, CrossFallbackUnsupportedUnion)
	if err != nil {
		t.Fatal(err)
	}
	if plan.Limitation != CrossFallbackUnsupportedUnion || len(plan.Intent.SubQueries) != 2 {
		t.Fatalf("union fallback = %#v", plan)
	}
	got := map[string]bool{}
	for _, query := range plan.Intent.SubQueries {
		got[string(query.Dimension)+":"+query.Expressions[0]] = true
		if query.Dimension == DimensionTechnology {
			t.Fatalf("unverified technology ranking leaked into union fallback: %#v", plan.Intent)
		}
	}
	if !got["job_family:backend"] || !got["location:上海"] {
		t.Fatalf("verified independent curves missing: %#v", plan.Intent)
	}

	statisticsFailure := buildCrossScopeEvidence("上海 Java 岗位有多少", snapshot)
	if _, err := BuildSafeFallbackPlan(statisticsFailure, snapshot, CrossFallbackUnavailableStatistics); err != nil {
		t.Fatalf("statistics failure should retain direct curves: %v", err)
	}
}

type failingCrossRunnerSummary struct{}

func (failingCrossRunnerSummary) ReadTrendSummary(context.Context, jdserving.TrendQuery) (jdserving.TrendSummary, error) {
	return jdserving.TrendSummary{}, errors.New("synthetic trend curve read failure")
}

func TestCrossRunnerSafeFallbackStopsForCancellationOrUnreadableCurve(t *testing.T) {
	snapshot := crossTestSnapshot()
	for name, test := range map[string]struct {
		ctx     context.Context
		summary jdserving.TrendSummaryReader
		wantErr bool
	}{
		"cancelled":  {ctx: func() context.Context { ctx, cancel := context.WithCancel(context.Background()); cancel(); return ctx }(), summary: crossRunnerSummary{}, wantErr: true},
		"unreadable": {ctx: context.Background(), summary: failingCrossRunnerSummary{}},
	} {
		t.Run(name, func(t *testing.T) {
			reader := &fakeCrossBatchReader{}
			provider := &crossRunnerMustNotPlanProvider{}
			runner, err := NewTrendRunner(provider, crossRunnerOptions{options: snapshot.options, reader: reader}, test.summary, nil)
			if err != nil {
				t.Fatal(err)
			}
			var drafts int
			err = runner.Run(test.ctx, "后端岗位或上海岗位主要用了哪些技术", func(event StreamEvent) error {
				if event.Type == StreamEventDraft {
					drafts++
				}
				return nil
			})
			if test.wantErr && !errors.Is(err, context.Canceled) {
				t.Fatalf("cancellation error = %v", err)
			}
			if !test.wantErr && err != nil {
				t.Fatal(err)
			}
			if drafts != 0 || len(reader.queries) != 0 {
				t.Fatalf("unsafe fallback continued: drafts=%d stats=%#v", drafts, reader.queries)
			}
		})
	}
}

func TestSafeFallbackPlanRejectsUnknownOrExclusionOnlyScope(t *testing.T) {
	snapshot := crossTestSnapshot()
	for name, scope := range map[string]crossScopeEvidence{
		"unknown project": buildCrossScopeEvidence("不存在项目主要用了哪些技术", snapshot),
		"exclusion only":  buildCrossScopeEvidence("排除 Java 的技术排名", snapshot),
		"no scope":        {},
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := BuildSafeFallbackPlan(scope, snapshot, CrossFallbackUnverifiedScope); err == nil {
				t.Fatalf("unsafe fallback scope was accepted: %#v", scope)
			}
		})
	}
	if _, err := BuildSafeFallbackPlan(buildCrossScopeEvidence("后端岗位或上海岗位主要用了哪些技术", snapshot), nil, CrossFallbackUnverifiedScope); err == nil {
		t.Fatal("missing formal snapshot was accepted for fallback")
	}
	if _, err := BuildSafeFallbackPlan(crossScopeEvidence{clauses: []crossScopeClause{{text: "后端岗位", uncertain: true}}}, snapshot, CrossFallbackUnverifiedScope); err == nil {
		t.Fatal("conflicting scope was accepted for fallback")
	}
}
