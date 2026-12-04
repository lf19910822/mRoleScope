package aitrend

import (
	"bytes"
	"encoding/json"
	"io"
	"sort"
	"strings"
	"unicode/utf8"
)

// CrossPresentationContractVersionV1 is deliberately a small allocation-only
// contract. It cannot carry a value, a ranking position, a condition, or a
// statistics parameter: those facts remain owned by the application.
const CrossPresentationContractVersionV1 = "ai-trend-cross-presentation-v1"

// MaxCrossPresentationRationaleRunes keeps the optional model explanation
// short enough to be presented without becoming an alternate final response.
const MaxCrossPresentationRationaleRunes = 120

type PresentationSourceKind string

const (
	PresentationSourceDirect  PresentationSourceKind = "direct_condition"
	PresentationSourceRanking PresentationSourceKind = "verified_ranking"
)

// PresentationSource is server-authored. Available denotes how many already
// verified candidate curves may be selected from this source. Required means
// the source was explicitly requested by the user and cannot be silently
// omitted while it has candidates.
type PresentationSource struct {
	ID         string
	Kind       PresentationSourceKind
	Available  int
	Required   bool
	Order      int
	candidates []presentationCandidate
}

// presentationCandidate is application-only. Its values are drawn from the
// formal snapshot or a validated cross-statistics result and are never sent
// to the presentation model.
type presentationCandidate struct {
	Dimension        Dimension
	Value            string
	IncludeSecondary *bool
	Exclusions       []string
	Prefix           string
}

// CrossPresentationPlan contains only allocation metadata exposed to the
// constrained presentation turn. Concrete values remain in the application
// plan and are never model input.
type CrossPresentationPlan struct {
	Capacity         int
	Sources          []PresentationSource
	missingGroupings []Dimension
}

type CrossPresentationAllocation struct {
	SourceID string `json:"source_id"`
	Count    int    `json:"count"`
}

type CrossPresentationDecision struct {
	ContractVersion string                        `json:"contract_version"`
	Allocations     []CrossPresentationAllocation `json:"allocations"`
	Rationale       string                        `json:"rationale"`
}

// DecodeCrossPresentationDecision is strict both structurally and
// semantically. The presentation model may choose counts, not candidates.
func DecodeCrossPresentationDecision(data []byte, plan CrossPresentationPlan) (CrossPresentationDecision, error) {
	var decision CrossPresentationDecision
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&decision); err != nil {
		return CrossPresentationDecision{}, contractError(ErrorInvalidJSON, "cross_presentation", "展示分配格式无效")
	}
	var extra any
	if err := decoder.Decode(&extra); err != io.EOF {
		return CrossPresentationDecision{}, contractError(ErrorInvalidJSON, "cross_presentation", "展示分配格式无效")
	}
	if err := ValidateCrossPresentationDecision(decision, plan); err != nil {
		return CrossPresentationDecision{}, err
	}
	return decision, nil
}

func ValidateCrossPresentationDecision(decision CrossPresentationDecision, plan CrossPresentationPlan) error {
	if decision.ContractVersion != CrossPresentationContractVersionV1 {
		return contractError(ErrorInvalidEnum, "contract_version", "不支持的展示分配版本")
	}
	capacity, sourceByID, err := validateCrossPresentationPlan(plan)
	if err != nil {
		return err
	}
	if len(decision.Allocations) == 0 || len(decision.Allocations) > len(sourceByID) {
		return contractError(ErrorLimitExceeded, "allocations", "展示分配来源数量无效")
	}
	if rationale := strings.TrimSpace(decision.Rationale); rationale == "" || utf8.RuneCountInString(rationale) > MaxCrossPresentationRationaleRunes {
		return contractError(ErrorInvalidValue, "rationale", "展示分配理由不能为空且必须有界")
	}
	seen := make(map[string]bool, len(decision.Allocations))
	allocated := make(map[string]int, len(decision.Allocations))
	total := 0
	for _, allocation := range decision.Allocations {
		source, exists := sourceByID[allocation.SourceID]
		if !exists {
			return contractError(ErrorInvalidValue, "allocations.source_id", "展示分配引用了未知来源")
		}
		if seen[allocation.SourceID] {
			return contractError(ErrorInvalidCombination, "allocations", "展示分配来源重复")
		}
		seen[allocation.SourceID] = true
		if allocation.Count < 0 || allocation.Count > source.Available {
			return contractError(ErrorLimitExceeded, "allocations.count", "展示分配数量超出来源候选范围")
		}
		allocated[allocation.SourceID] = allocation.Count
		total += allocation.Count
	}
	if total > capacity {
		return contractError(ErrorLimitExceeded, "allocations", "展示分配总数超出曲线容量")
	}
	for _, source := range plan.Sources {
		if source.Required && source.Available > 0 && allocated[source.ID] < 1 {
			return contractError(ErrorMissingField, "allocations", "展示分配遗漏了明确请求的分组")
		}
	}
	return nil
}

func validateCrossPresentationPlan(plan CrossPresentationPlan) (int, map[string]PresentationSource, error) {
	capacity := plan.Capacity
	if capacity == 0 {
		capacity = MaxCurves
	}
	if capacity < 1 || capacity > MaxCurves {
		return 0, nil, contractError(ErrorLimitExceeded, "capacity", "展示曲线容量无效")
	}
	if len(plan.Sources) == 0 || len(plan.Sources) > MaxCurves*2 {
		return 0, nil, contractError(ErrorLimitExceeded, "sources", "展示候选来源数量无效")
	}
	sourceByID := make(map[string]PresentationSource, len(plan.Sources))
	for _, source := range plan.Sources {
		if !validPresentationSourceID(source.ID) || source.Available < 0 || source.Available > MaxCurves*16 {
			return 0, nil, contractError(ErrorInvalidValue, "sources", "展示候选来源无效")
		}
		if source.Kind != PresentationSourceDirect && source.Kind != PresentationSourceRanking {
			return 0, nil, contractError(ErrorInvalidEnum, "sources.kind", "展示候选来源类型无效")
		}
		if _, duplicate := sourceByID[source.ID]; duplicate {
			return 0, nil, contractError(ErrorInvalidCombination, "sources", "展示候选来源重复")
		}
		sourceByID[source.ID] = source
	}
	return capacity, sourceByID, nil
}

func validPresentationSourceID(value string) bool {
	if len(value) == 0 || len(value) > 64 {
		return false
	}
	for _, character := range value {
		if character >= 'a' && character <= 'z' || character >= 'A' && character <= 'Z' || character >= '0' && character <= '9' || character == '-' || character == '_' {
			continue
		}
		return false
	}
	return true
}

// ShouldRequestCrossPresentation intentionally avoids a model round trip for
// simple plans. Allocation is useful only where multiple candidate sources
// compete for the fixed chart capacity.
func ShouldRequestCrossPresentation(plan CrossPresentationPlan) bool {
	capacity, _, err := validateCrossPresentationPlan(plan)
	if err != nil {
		return false
	}
	total, contenders := 0, 0
	for _, source := range plan.Sources {
		total += source.Available
		if source.Available > 0 {
			contenders++
		}
	}
	return contenders > 1 && total > capacity
}

// DeterministicCrossPresentationDecision is the safe fallback for provider,
// timeout, schema, and semantic allocation failures. It preserves direct
// conditions first, reserves one candidate for every explicit group, then
// fills remaining capacity in original source order round-robin.
func DeterministicCrossPresentationDecision(plan CrossPresentationPlan) CrossPresentationDecision {
	capacity, _, err := validateCrossPresentationPlan(plan)
	if err != nil {
		return CrossPresentationDecision{ContractVersion: CrossPresentationContractVersionV1, Rationale: "图表容量有限，已保留可确认的代表性趋势。"}
	}
	sources := append([]PresentationSource(nil), plan.Sources...)
	sort.SliceStable(sources, func(i, j int) bool { return sources[i].Order < sources[j].Order })
	counts := make(map[string]int, len(sources))
	remaining := capacity
	for _, source := range sources {
		if source.Kind == PresentationSourceDirect && source.Available > 0 && remaining > 0 {
			counts[source.ID]++
			remaining--
		}
	}
	for _, source := range sources {
		if source.Required && source.Available > counts[source.ID] && remaining > 0 {
			counts[source.ID]++
			remaining--
		}
	}
	for remaining > 0 {
		advanced := false
		for _, source := range sources {
			if remaining == 0 {
				break
			}
			if counts[source.ID] >= source.Available {
				continue
			}
			counts[source.ID]++
			remaining--
			advanced = true
		}
		if !advanced {
			break
		}
	}
	allocations := make([]CrossPresentationAllocation, 0, len(sources))
	for _, source := range sources {
		if counts[source.ID] > 0 {
			allocations = append(allocations, CrossPresentationAllocation{SourceID: source.ID, Count: counts[source.ID]})
		}
	}
	return CrossPresentationDecision{
		ContractVersion: CrossPresentationContractVersionV1,
		Allocations:     allocations,
		Rationale:       "图表容量有限，已保留明确范围与各已确认分组的代表性趋势。",
	}
}
