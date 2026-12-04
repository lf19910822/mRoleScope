package aitrend

import (
	"bytes"
	"encoding/json"
	"strings"
	"unicode/utf8"
)

const QueryShapeContractVersionV1 = "ai-trend-query-shape-v1"

// QueryRouteContractVersionV1 describes the compact model decision that only
// selects ordinary planning or a semantic cross-scope request.
const QueryRouteContractVersionV1 = "ai-trend-query-route-v1"

// CrossScopeContractVersionV1 describes only user-confirmable cross roles.
// Execution policy remains application-owned.
const CrossScopeContractVersionV1 = "ai-trend-cross-scope-v1"

type QueryRoute string

const (
	QueryRouteOrdinary QueryRoute = "ordinary"
	QueryRouteCross    QueryRoute = "cross"
)

type QueryRouteDecision struct {
	ContractVersion string     `json:"contract_version"`
	Route           QueryRoute `json:"route"`
}

// CrossScopeProposal is deliberately limited to semantic wording that can be
// grounded in the same formal snapshot. It cannot carry any execution policy.
type CrossScopeProposal struct {
	ContractVersion string               `json:"contract_version"`
	SubQueries      []CrossScopeSubQuery `json:"sub_queries"`
}

type CrossScopeSubQuery struct {
	Filters []QueryShapeFilter  `json:"filters"`
	GroupBy *QueryShapeGrouping `json:"group_by"`
}

func DecodeQueryRouteDecision(data []byte) (QueryRouteDecision, error) {
	var decision QueryRouteDecision
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&decision); err != nil {
		return QueryRouteDecision{}, contractError(ErrorInvalidJSON, "query_route", "查询路由格式无效")
	}
	if decoder.More() {
		return QueryRouteDecision{}, contractError(ErrorInvalidJSON, "query_route", "查询路由格式无效")
	}
	if err := ValidateQueryRouteDecision(decision); err != nil {
		return QueryRouteDecision{}, err
	}
	return decision, nil
}

func ValidateQueryRouteDecision(decision QueryRouteDecision) error {
	if decision.ContractVersion != QueryRouteContractVersionV1 {
		return contractError(ErrorInvalidEnum, "contract_version", "不支持的查询路由版本")
	}
	switch decision.Route {
	case QueryRouteOrdinary, QueryRouteCross:
		return nil
	default:
		return contractError(ErrorInvalidEnum, "route", "不支持的查询路由")
	}
}

func DecodeCrossScopeProposal(data []byte, query string) (CrossScopeProposal, error) {
	var proposal CrossScopeProposal
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&proposal); err != nil {
		return CrossScopeProposal{}, contractError(ErrorInvalidJSON, "cross_scope", "交叉范围格式无效")
	}
	if decoder.More() {
		return CrossScopeProposal{}, contractError(ErrorInvalidJSON, "cross_scope", "交叉范围格式无效")
	}
	if err := ValidateCrossScopeProposal(proposal, query); err != nil {
		return CrossScopeProposal{}, err
	}
	return proposal, nil
}

func ValidateCrossScopeProposal(proposal CrossScopeProposal, query string) error {
	if proposal.ContractVersion != CrossScopeContractVersionV1 {
		return contractError(ErrorInvalidEnum, "contract_version", "不支持的交叉范围版本")
	}
	if len(proposal.SubQueries) == 0 || len(proposal.SubQueries) > maxQueryShapeSubQueries {
		return contractError(ErrorLimitExceeded, "sub_queries", "交叉范围子问题数量超出范围")
	}
	normalizedQuery := normalizeExpression(query)
	if normalizedQuery == "" {
		return contractError(ErrorMissingField, "query", "用户问题不能为空")
	}
	for _, subQuery := range proposal.SubQueries {
		if err := validateCrossScopeSubQuery(subQuery, normalizedQuery); err != nil {
			return err
		}
	}
	return nil
}

func validateCrossScopeSubQuery(subQuery CrossScopeSubQuery, query string) error {
	if len(subQuery.Filters) == 0 || len(subQuery.Filters) > maxQueryShapeFilters || subQuery.GroupBy == nil {
		return contractError(ErrorMissingField, "filters", "交叉范围需要筛选条件和分组")
	}
	if !isCrossDimension(subQuery.GroupBy.Dimension) || !queryShapeTermBelongsToQuery(subQuery.GroupBy.UserTerm, query) {
		return contractError(ErrorInvalidValue, "group_by", "交叉范围分组未在用户问题中确认")
	}
	filterDimensions := make(map[Dimension]struct{}, len(subQuery.Filters))
	seen := make(map[string]struct{}, len(subQuery.Filters))
	for _, filter := range subQuery.Filters {
		if !isCrossDimension(filter.Dimension) {
			return contractError(ErrorInvalidEnum, "filters.dimension", "不支持的交叉范围筛选维度")
		}
		if filter.Role != QueryShapeInclude && filter.Role != QueryShapeExclude {
			return contractError(ErrorInvalidEnum, "filters.role", "筛选条件必须声明包含或排除")
		}
		if !queryShapeTermBelongsToQuery(filter.UserTerm, query) {
			return contractError(ErrorInvalidValue, "filters.user_term", "筛选条件未在用户问题中确认")
		}
		key := string(filter.Dimension) + "\x00" + string(filter.Role) + "\x00" + normalizeExpression(filter.UserTerm)
		if _, duplicate := seen[key]; duplicate {
			return contractError(ErrorInvalidCombination, "filters", "筛选条件重复")
		}
		seen[key] = struct{}{}
		if filter.Role == QueryShapeInclude {
			filterDimensions[filter.Dimension] = struct{}{}
		}
	}
	if _, overlaps := filterDimensions[subQuery.GroupBy.Dimension]; overlaps {
		return contractError(ErrorInvalidCombination, "group_by", "分组维度不得同时作为筛选维度")
	}
	return nil
}

// ApplyCrossScopeProposal grounds model-proposed semantic roles directly in a
// formal snapshot. The proposal contains no execution policy; the application
// derives ranking and display behavior later from the verified user wording.
func ApplyCrossScopeProposal(proposal CrossScopeProposal, query string, snapshot *ServingSnapshot) (crossScopeEvidence, error) {
	if err := ValidateCrossScopeProposal(proposal, query); err != nil {
		return crossScopeEvidence{}, err
	}
	scope := buildCrossScopeEvidence(query, snapshot)
	if snapshot == nil || len(scope.clauses) == 0 {
		return crossScopeEvidence{}, contractError(ErrorUnavailableValue, "scope", "正式筛选范围暂不可用")
	}
	proposedGroupings := make(map[int]map[Dimension]struct{}, len(proposal.SubQueries))
	for _, subQuery := range proposal.SubQueries {
		candidate := QueryShapeSubQuery{Filters: subQuery.Filters}
		clauseIndex, err := queryShapeClauseIndex(candidate, scope, nil)
		if err != nil {
			return crossScopeEvidence{}, err
		}
		clause := &scope.clauses[clauseIndex]
		if len(clause.groupings()) > 0 && !crossScopeHasGrouping(*clause, subQuery.GroupBy.Dimension) {
			return crossScopeEvidence{}, contractError(ErrorInvalidCombination, "group_by", "查询形状与用户确认的分组范围不一致")
		}
		if proposedGroupings[clauseIndex] == nil {
			proposedGroupings[clauseIndex] = make(map[Dimension]struct{})
		}
		if _, duplicate := proposedGroupings[clauseIndex][subQuery.GroupBy.Dimension]; duplicate {
			return crossScopeEvidence{}, contractError(ErrorInvalidCombination, "group_by", "查询形状重复请求同一分组")
		}
		proposedGroupings[clauseIndex][subQuery.GroupBy.Dimension] = struct{}{}
		if len(clause.groupings()) == 0 {
			clause.addGrouping(subQuery.GroupBy.Dimension)
		}
		clause.statistics = crossClauseRequestsStatistics(*clause)
		if !clause.statistics {
			return crossScopeEvidence{}, contractError(ErrorInvalidCombination, "scope", "查询形状不能将纯展示请求变为统计")
		}
	}
	for clauseIndex, received := range proposedGroupings {
		for _, expected := range scope.clauses[clauseIndex].groupings() {
			if _, ok := received[expected]; !ok {
				return crossScopeEvidence{}, contractError(ErrorMissingField, "group_by", "查询形状遗漏了用户请求的分组")
			}
		}
	}
	return scope, nil
}

// QueryShapeRoute is the bounded terminal route recorded in aggregate audit
// and DEBUG metadata. It deliberately excludes source wording and model
// output.
type QueryShapeRoute string

const (
	QueryShapeRouteNotAttempted        QueryShapeRoute = "not_attempted"
	QueryShapeRouteOrdinary            QueryShapeRoute = "ordinary"
	QueryShapeRouteAICross             QueryShapeRoute = "ai_cross"
	QueryShapeRouteRecheckedAICross    QueryShapeRoute = "rechecked_ai_cross"
	QueryShapeRouteApplicationFallback QueryShapeRoute = "application_fallback"
	QueryShapeRouteUnavailable         QueryShapeRoute = "unavailable"
)

// QueryShapeCorrectionStatus records only the outcome of the one permitted
// correction attempt. Empty remains accepted when reading pre-migration audit
// records and is normalized on new writes.
type QueryShapeCorrectionStatus string

const (
	QueryShapeCorrectionNotNeeded QueryShapeCorrectionStatus = "not_needed"
	QueryShapeCorrectionAccepted  QueryShapeCorrectionStatus = "accepted"
	QueryShapeCorrectionRejected  QueryShapeCorrectionStatus = "rejected"
	QueryShapeCorrectionInvalid   QueryShapeCorrectionStatus = "invalid"
	QueryShapeCorrectionFailed    QueryShapeCorrectionStatus = "failed"
	QueryShapeCorrectionTimedOut  QueryShapeCorrectionStatus = "timed_out"
)

func normalizeQueryShapeRoute(route QueryShapeRoute) QueryShapeRoute {
	if route == "" {
		return QueryShapeRouteNotAttempted
	}
	return route
}

func normalizeQueryShapeCorrectionStatus(status QueryShapeCorrectionStatus) QueryShapeCorrectionStatus {
	if status == "" {
		return QueryShapeCorrectionNotNeeded
	}
	return status
}

func validQueryShapeRoute(route QueryShapeRoute) bool {
	switch normalizeQueryShapeRoute(route) {
	case QueryShapeRouteNotAttempted, QueryShapeRouteOrdinary, QueryShapeRouteAICross, QueryShapeRouteRecheckedAICross, QueryShapeRouteApplicationFallback, QueryShapeRouteUnavailable:
		return true
	default:
		return false
	}
}

func validQueryShapeCorrectionStatus(status QueryShapeCorrectionStatus) bool {
	switch normalizeQueryShapeCorrectionStatus(status) {
	case QueryShapeCorrectionNotNeeded, QueryShapeCorrectionAccepted, QueryShapeCorrectionRejected, QueryShapeCorrectionInvalid, QueryShapeCorrectionFailed, QueryShapeCorrectionTimedOut:
		return true
	default:
		return false
	}
}

const (
	maxQueryShapeSubQueries = MaxCrossSubQueries
	maxQueryShapeFilters    = MaxCrossConditionGroups
	maxQueryShapeTermRunes  = MaxCrossValueRunes
)

type QueryShapeKind string

const (
	QueryShapeOrdinary QueryShapeKind = "ordinary"
	QueryShapeCross    QueryShapeKind = "cross"
)

type QueryShapeFilterRole string

const (
	QueryShapeInclude QueryShapeFilterRole = "include"
	QueryShapeExclude QueryShapeFilterRole = "exclude"
)

type QueryShapeStatistic string

const QueryShapeCurrentEffectiveJobs QueryShapeStatistic = "current_effective_jobs"

// QueryShapeEvidenceRole labels server-confirmed user wording that is sent
// once to correct a route decision. It is intentionally semantic: it cannot
// carry formal values, Serving parameters, or source data.
type QueryShapeEvidenceRole string

const (
	QueryShapeEvidenceFilter QueryShapeEvidenceRole = "filter"
	QueryShapeEvidenceGroup  QueryShapeEvidenceRole = "group"
)

// QueryShapeEvidence is restricted to a literal fragment from the user's
// question plus its semantic role. It is never persisted in normal audit
// records and is only used for the one bounded model rejudge.
type QueryShapeEvidence struct {
	UserTerm  string                 `json:"user_term"`
	Dimension Dimension              `json:"dimension"`
	Role      QueryShapeEvidenceRole `json:"role"`
}

// QueryShapeCorrection carries a bounded set of server-authored evidence for
// the single allowed rejudge. A nil correction is the initial decision.
type QueryShapeCorrection struct {
	Evidence []QueryShapeEvidence `json:"evidence"`
}

// QueryShapeDecision is the bounded, semantic-only route proposed by the
// model. It deliberately contains user words rather than formal Serving
// values or executable cross-statistics parameters.
type QueryShapeDecision struct {
	ContractVersion string               `json:"contract_version"`
	SubQueries      []QueryShapeSubQuery `json:"sub_queries"`
}

type QueryShapeSubQuery struct {
	ID                string              `json:"id"`
	Kind              QueryShapeKind      `json:"kind"`
	Filters           []QueryShapeFilter  `json:"filters,omitempty"`
	GroupBy           *QueryShapeGrouping `json:"group_by,omitempty"`
	Statistic         QueryShapeStatistic `json:"statistic,omitempty"`
	Order             Order               `json:"order,omitempty"`
	Limit             int                 `json:"limit,omitempty"`
	IndependentCurves bool                `json:"independent_curves"`
}

type QueryShapeFilter struct {
	Dimension Dimension            `json:"dimension"`
	UserTerm  string               `json:"user_term"`
	Role      QueryShapeFilterRole `json:"role"`
}

type QueryShapeGrouping struct {
	Dimension Dimension `json:"dimension"`
	UserTerm  string    `json:"user_term"`
}

func queryShapeRequestsCross(decision QueryShapeDecision) bool {
	for _, subQuery := range decision.SubQueries {
		if subQuery.Kind == QueryShapeCross {
			return true
		}
	}
	return false
}

func DecodeQueryShapeDecision(data []byte, query string) (QueryShapeDecision, error) {
	var decision QueryShapeDecision
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&decision); err != nil {
		return QueryShapeDecision{}, contractError(ErrorInvalidJSON, "query_shape", "查询形状格式无效")
	}
	if decoder.More() {
		return QueryShapeDecision{}, contractError(ErrorInvalidJSON, "query_shape", "查询形状格式无效")
	}
	if err := ValidateQueryShapeDecision(decision, query); err != nil {
		return QueryShapeDecision{}, err
	}
	return decision, nil
}

func ValidateQueryShapeDecision(decision QueryShapeDecision, query string) error {
	if decision.ContractVersion != QueryShapeContractVersionV1 {
		return contractError(ErrorInvalidEnum, "contract_version", "不支持的查询形状版本")
	}
	if len(decision.SubQueries) == 0 || len(decision.SubQueries) > maxQueryShapeSubQueries {
		return contractError(ErrorLimitExceeded, "sub_queries", "查询形状子问题数量超出范围")
	}
	query = normalizeExpression(query)
	if query == "" {
		return contractError(ErrorMissingField, "query", "用户问题不能为空")
	}
	seen := make(map[string]struct{}, len(decision.SubQueries))
	for _, subQuery := range decision.SubQueries {
		if !validCrossSubQueryID(subQuery.ID) {
			return contractError(ErrorInvalidValue, "id", "查询形状子问题标识无效")
		}
		if _, duplicate := seen[subQuery.ID]; duplicate {
			return contractError(ErrorInvalidCombination, "id", "查询形状子问题标识重复")
		}
		seen[subQuery.ID] = struct{}{}
		if err := validateQueryShapeSubQuery(subQuery, query); err != nil {
			return err
		}
	}
	return nil
}

func validateQueryShapeSubQuery(subQuery QueryShapeSubQuery, query string) error {
	switch subQuery.Kind {
	case QueryShapeOrdinary:
		if len(subQuery.Filters) != 0 || subQuery.GroupBy != nil || subQuery.Statistic != "" || subQuery.Order != "" || subQuery.Limit != 0 || subQuery.IndependentCurves {
			return contractError(ErrorInvalidCombination, "sub_queries", "普通趋势不得包含交叉统计条件")
		}
		return nil
	case QueryShapeCross:
	default:
		return contractError(ErrorInvalidEnum, "kind", "不支持的查询形状类型")
	}
	if len(subQuery.Filters) == 0 || len(subQuery.Filters) > maxQueryShapeFilters || subQuery.GroupBy == nil {
		return contractError(ErrorMissingField, "filters", "交叉统计需要筛选条件和分组")
	}
	if subQuery.Statistic != QueryShapeCurrentEffectiveJobs {
		return contractError(ErrorInvalidEnum, "statistic", "交叉统计仅支持当前有效岗位数量")
	}
	if subQuery.Order != OrderDescending || subQuery.Limit < 1 || subQuery.Limit > 1_000_000 {
		return contractError(ErrorInvalidValue, "ranking", "交叉统计排序或展示数量无效")
	}
	if !isCrossDimension(subQuery.GroupBy.Dimension) || !queryShapeTermBelongsToQuery(subQuery.GroupBy.UserTerm, query) {
		return contractError(ErrorInvalidValue, "group_by", "交叉统计分组未在用户问题中确认")
	}
	filterDimensions := make(map[Dimension]struct{}, len(subQuery.Filters))
	seen := make(map[string]struct{}, len(subQuery.Filters))
	for _, filter := range subQuery.Filters {
		if !isCrossDimension(filter.Dimension) {
			return contractError(ErrorInvalidEnum, "filters.dimension", "不支持的交叉统计筛选维度")
		}
		if filter.Role != QueryShapeInclude && filter.Role != QueryShapeExclude {
			return contractError(ErrorInvalidEnum, "filters.role", "筛选条件必须声明包含或排除")
		}
		if !queryShapeTermBelongsToQuery(filter.UserTerm, query) {
			return contractError(ErrorInvalidValue, "filters.user_term", "筛选条件未在用户问题中确认")
		}
		key := string(filter.Dimension) + "\x00" + string(filter.Role) + "\x00" + normalizeExpression(filter.UserTerm)
		if _, duplicate := seen[key]; duplicate {
			return contractError(ErrorInvalidCombination, "filters", "筛选条件重复")
		}
		seen[key] = struct{}{}
		// A grouping dimension can be excluded from its own ranking (for
		// example, "后端岗位排除 Java 后哪些技术最多"), but it cannot be a
		// positive filter without changing the requested grouping into a
		// different scope.
		if filter.Role == QueryShapeInclude {
			filterDimensions[filter.Dimension] = struct{}{}
		}
	}
	if _, overlaps := filterDimensions[subQuery.GroupBy.Dimension]; overlaps {
		return contractError(ErrorInvalidCombination, "group_by", "分组维度不得同时作为筛选维度")
	}
	return nil
}

func queryShapeTermBelongsToQuery(term, normalizedQuery string) bool {
	term = strings.TrimSpace(term)
	if term == "" || !utf8.ValidString(term) || utf8.RuneCountInString(term) > maxQueryShapeTermRunes {
		return false
	}
	normalizedTerm := normalizeExpression(term)
	if normalizedTerm == "" || strings.ContainsAny(normalizedTerm, "`;{}") {
		return false
	}
	return strings.Contains(normalizedQuery, normalizedTerm)
}

func validateQueryShapeCorrection(correction *QueryShapeCorrection, query string) error {
	if correction == nil {
		return nil
	}
	if len(correction.Evidence) == 0 || len(correction.Evidence) > maxQueryShapeFilters+1 {
		return contractError(ErrorLimitExceeded, "query_shape_correction", "查询形状重判证据数量超出范围")
	}
	normalizedQuery := normalizeExpression(query)
	seen := make(map[string]struct{}, len(correction.Evidence))
	for _, evidence := range correction.Evidence {
		if !isCrossDimension(evidence.Dimension) || !queryShapeTermBelongsToQuery(evidence.UserTerm, normalizedQuery) {
			return contractError(ErrorInvalidValue, "query_shape_correction", "查询形状重判证据无效")
		}
		if evidence.Role != QueryShapeEvidenceFilter && evidence.Role != QueryShapeEvidenceGroup {
			return contractError(ErrorInvalidEnum, "query_shape_correction", "查询形状重判证据角色无效")
		}
		key := string(evidence.Dimension) + "\x00" + string(evidence.Role) + "\x00" + normalizeExpression(evidence.UserTerm)
		if _, duplicate := seen[key]; duplicate {
			return contractError(ErrorInvalidCombination, "query_shape_correction", "查询形状重判证据重复")
		}
		seen[key] = struct{}{}
	}
	return nil
}

// queryShapeCorrectionForScope extracts only literal user fragments from a
// complete application candidate. It deliberately does not expose the
// snapshot's formal values, generated statistics plan, or relation details.
func queryShapeCorrectionForScope(scope crossScopeEvidence) (*QueryShapeCorrection, bool) {
	evidence := make([]QueryShapeEvidence, 0, maxQueryShapeFilters+1)
	seen := make(map[string]struct{})
	add := func(term string, dimension Dimension, role QueryShapeEvidenceRole) {
		term = strings.TrimSpace(term)
		key := string(dimension) + "\x00" + string(role) + "\x00" + normalizeExpression(term)
		if term == "" {
			return
		}
		if _, exists := seen[key]; exists {
			return
		}
		seen[key] = struct{}{}
		evidence = append(evidence, QueryShapeEvidence{UserTerm: term, Dimension: dimension, Role: role})
	}
	for _, clause := range scope.clauses {
		if !clause.statistics || clause.uncertain || len(clause.groupings()) == 0 {
			continue
		}
		for _, mention := range clause.mentions {
			if mention.start < 0 || mention.end <= mention.start || mention.end > len(clause.text) {
				return nil, false
			}
			add(clause.text[mention.start:mention.end], mention.dimension, QueryShapeEvidenceFilter)
		}
		for _, grouping := range clause.groupings() {
			groupTerm := queryShapeGroupingFragment(clause.text, grouping)
			if groupTerm == "" {
				return nil, false
			}
			add(groupTerm, grouping, QueryShapeEvidenceGroup)
		}
	}
	if len(evidence) < 2 || len(evidence) > maxQueryShapeFilters+1 {
		return nil, false
	}
	return &QueryShapeCorrection{Evidence: evidence}, true
}

func queryShapeGroupingFragment(text string, dimension Dimension) string {
	var candidates []string
	switch dimension {
	case DimensionTechnology:
		candidates = []string{"主要用了哪些技术", "主要用哪些技术", "常用什么技术", "哪些技术", "技术排名", "技术对应", "按技术"}
	case DimensionJobFamily:
		candidates = []string{"按主、副岗位族", "按主副岗位族", "哪些岗位族", "岗位族排名", "按岗位族", "岗位类别"}
	case DimensionProject:
		candidates = []string{"哪些项目", "项目排名", "按项目"}
	case DimensionLocation:
		candidates = []string{"哪些地点", "城市排名", "按地点"}
	}
	for _, candidate := range candidates {
		if strings.Contains(text, candidate) {
			return candidate
		}
	}
	return ""
}

// applyQueryShapeDecision grounds a validated semantic proposal in the same
// formal Serving snapshot used for the later aggregate read. It may add a
// confirmed grouping to an otherwise rule-missed clause, but cannot add or
// remove a formal condition.
func applyQueryShapeDecision(decision QueryShapeDecision, query string, snapshot *ServingSnapshot) (crossScopeEvidence, error) {
	if err := ValidateQueryShapeDecision(decision, query); err != nil {
		return crossScopeEvidence{}, err
	}
	scope := buildCrossScopeEvidence(query, snapshot)
	if snapshot == nil || len(scope.clauses) == 0 {
		return crossScopeEvidence{}, contractError(ErrorUnavailableValue, "scope", "正式筛选范围暂不可用")
	}
	usedClauses := make(map[int]struct{}, len(decision.SubQueries))
	for _, subQuery := range decision.SubQueries {
		if subQuery.Kind != QueryShapeCross {
			continue
		}
		clauseIndex, err := queryShapeClauseIndex(subQuery, scope, usedClauses)
		if err != nil {
			return crossScopeEvidence{}, err
		}
		clause := &scope.clauses[clauseIndex]
		if len(clause.groupings()) > 0 && !crossScopeHasGrouping(*clause, subQuery.GroupBy.Dimension) {
			return crossScopeEvidence{}, contractError(ErrorInvalidCombination, "group_by", "查询形状与用户确认的分组范围不一致")
		}
		if err := validateQueryShapeRanking(subQuery, clause.text); err != nil {
			return crossScopeEvidence{}, err
		}
		if len(clause.groupings()) == 0 {
			clause.addGrouping(subQuery.GroupBy.Dimension)
		}
		clause.statistics = crossClauseRequestsStatistics(*clause)
		if !clause.statistics {
			return crossScopeEvidence{}, contractError(ErrorInvalidCombination, "scope", "查询形状不能将纯展示请求变为统计")
		}
		usedClauses[clauseIndex] = struct{}{}
	}
	return scope, nil
}

func queryShapeClauseIndex(subQuery QueryShapeSubQuery, scope crossScopeEvidence, used map[int]struct{}) (int, error) {
	match := -1
	for index, clause := range scope.clauses {
		if _, alreadyUsed := used[index]; alreadyUsed || clause.uncertain {
			continue
		}
		if !queryShapeFiltersMatchClause(subQuery.Filters, clause) {
			continue
		}
		if !queryShapeMentionsAreComplete(subQuery.Filters, clause) {
			continue
		}
		if match >= 0 {
			return -1, contractError(ErrorInvalidCombination, "scope", "查询形状子问题归属不明确")
		}
		match = index
	}
	if match < 0 {
		return -1, contractError(ErrorInvalidValue, "scope", "查询形状缺少用户确认的正式条件")
	}
	return match, nil
}

func queryShapeFiltersMatchClause(filters []QueryShapeFilter, clause crossScopeClause) bool {
	for _, filter := range filters {
		matched := false
		for _, mention := range clause.mentions {
			if mention.dimension != filter.Dimension || mention.excluded != (filter.Role == QueryShapeExclude) {
				continue
			}
			if strings.Contains(clause.text, normalizeExpression(filter.UserTerm)) {
				matched = true
				break
			}
		}
		if !matched {
			return false
		}
	}
	return true
}

func queryShapeMentionsAreComplete(filters []QueryShapeFilter, clause crossScopeClause) bool {
	for _, mention := range clause.mentions {
		found := false
		for _, filter := range filters {
			if filter.Dimension == mention.dimension && (filter.Role == QueryShapeExclude) == mention.excluded {
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}
	return true
}

func validateQueryShapeRanking(subQuery QueryShapeSubQuery, clause string) error {
	want := DefaultRankingLimit
	if strings.Contains(clause, "全部") || strings.Contains(clause, "所有") {
		want = 0
	} else if limit, ok := crossRequestedRankingLimit(clause); ok {
		want = limit
	} else if isExplicitSingleRankingQuery(clause) {
		want = 1
	}
	if subQuery.Limit != want {
		return contractError(ErrorInvalidCombination, "limit", "查询形状展示数量与用户问题不一致")
	}
	return nil
}

// highConfidenceApplicationCrossPlan is the deterministic safety net used
// only after the model's semantic decision is available. It never infers a
// new scope from the model: the same formal snapshot and user wording must
// already produce a complete, executable application plan.
func highConfidenceApplicationCrossPlan(query string, snapshot *ServingSnapshot) (crossScopeEvidence, applicationCrossPlan, bool) {
	scope := buildCrossScopeEvidence(query, snapshot)
	if !hasHighConfidenceCrossFallbackScope(scope) {
		return scope, applicationCrossPlan{}, false
	}
	plan, err := buildApplicationCrossPlan(scope)
	if err != nil {
		return scope, applicationCrossPlan{}, false
	}
	return scope, plan, true
}
