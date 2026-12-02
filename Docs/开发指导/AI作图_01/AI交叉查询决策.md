# AI 交叉查询路由规格

## Problem Statement

用户用自然语言提出带上下文的排名问题时，系统可能把跨维度问题错误地当作普通单维趋势。例如，“后台岗位主要用了哪些技术？”要求在当前有效岗位中以岗位族“后端”为筛选条件、按技术关键词分组并排名；现有流程在固定文本规则没有命中时，会退回通用趋势规划，并可能使用全局技术排名。

这会同时造成三类问题：用户收到的文字结论并未按其限定范围统计；不必要的全局技术排名会逐项计算大量技术词，带来明显延迟；生成的独立技术趋势曲线容易被误解为交叉条件的历史趋势。

系统已有当前有效岗位的受限交叉统计和独立单维趋势曲线能力，但进入交叉统计的语义路由主要依赖固定规则。用户需要 AI 能够理解未被规则穷举的自然表达，同时仍由应用控制正式值解析、Serving 聚合和数据访问权限。

## Solution

当服务类别分类包含 `trend` 时，系统在普通趋势工具规划前执行一次 AI 查询形状规划。AI 判定本次请求是普通趋势还是交叉统计，并按子问题表达筛选维度、分组维度、用户原词、统计目标、展示数量和独立曲线策略。

应用使用本次请求的正式快照验证 AI 提议的语义形状，解析用户原词，保留用户范围，并且独占交叉统计执行权。AI 不直接调用交叉统计、不构造数据库请求，也不接触 JD 原文、岗位标识、SQL 或凭据。

规则识别保留为校验和兜底，而不是唯一入口。当 AI 的普通趋势判断与高置信跨维证据冲突时，应用向 AI 发起一次带有精确用户片段和维度角色的重判；若重判仍不一致、无效或超时，应用不再循环修正，而是以已确认的证据接管并继续正确的交叉统计流程。

交叉统计的文字排名与趋势草稿独立交付。交叉统计选择出的前若干正式技术关键词可生成最多八条独立技术趋势曲线；系统必须明确这些曲线不表示筛选条件与技术关键词的历史交集。

## User Stories

1. As a 趋势看板用户, I want to ask “后台岗位主要用了哪些技术”, so that I receive a ranking that is actually limited to backend job-family matches.
2. As a 趋势看板用户, I want natural phrases such as “主要用了哪些技术” and “常用什么技术” to be understood as a technology grouping request, so that I do not need to memorize fixed query wording.
3. As a 趋势看板用户, I want questions with one filtering dimension and another grouping dimension to use current-job cross statistics, so that the ranking reflects the requested intersection.
4. As a 趋势看板用户, I want the text result to identify current effective-job statistics, so that I do not confuse it with historical daily trend metrics.
5. As a 趋势看板用户, I want the top ranked formal values to become editable draft curves, so that I can use the ranking as a starting point for my chart configuration.
6. As a 趋势看板用户, I want independent curves to be labeled as independent trends, so that I do not mistake them for unsupported historical intersections.
7. As a 趋势看板用户, I want a valid cross-statistics answer even when the AI initially misroutes an obvious cross-dimension request, so that one model mistake does not turn a scoped question into a global answer or an unnecessary failure.
8. As a 趋势看板用户, I want uncertain or unresolvable user conditions to remain constrained rather than being broadened to a global query, so that the system does not silently change what I asked.
9. As a product operator, I want the application to validate every AI-proposed cross query against the formal Serving snapshot, so that only supported dimensions and values reach aggregate reads.
10. As a product operator, I want the application to retain ownership of statistics execution, so that an AI response cannot issue SQL, access raw JD data, or bypass query limits.
11. As a product operator, I want a correction prompt to name the conflicting user phrases and their semantic roles, so that the AI can make a grounded one-time re-evaluation rather than receiving an opaque retry request.
12. As a product operator, I want correction to be bounded to one retry, so that ambiguous model output cannot create an unbounded latency or cost loop.
13. As a product operator, I want a high-confidence application fallback after an unsuccessful correction, so that clearly scoped questions still enter the correct cross-statistics path.
14. As a maintainer, I want ordinary trend planning and semantic cross-query routing to have separate contracts, so that a change in one phase cannot be mistaken for a final trend intent or a database operation.
15. As a maintainer, I want multiple cross-statistics sub-questions to retain their own filters and grouping dimensions, so that conditions from one question cannot leak into another.
16. As a maintainer, I want audit-safe route outcomes and correction reasons, so that routing defects can be diagnosed without retaining model reasoning, raw JD content, or credentials.
17. As a maintainer, I want the scoped question to avoid the global technology ranking path, so that cross-dimension questions do not incur unnecessary per-technology trend reads.

## Implementation Decisions

- The existing high-level trend-request runner is the primary seam. Callers continue to submit one user query and consume the existing stream and draft outcomes; query-shape routing, formal-value validation, correction, fallback, and application-owned aggregation remain internal behavior.
- Service-mode classification remains narrowly responsible for determining whether the request needs trend capability. A request classified with `trend` invokes a separate AI query-shape planning phase before ordinary trend tool planning.
- Query-shape planning has a dedicated, strict internal contract. It distinguishes ordinary trend from cross statistics and represents cross work as an ordered list of sub-queries, not a flat list of dimensions.
- Each cross sub-query identifies filtering dimensions, the user terms that expressed them, a grouping dimension, the requested statistic or ranking, ranking quantity, and whether verified ranked groups should become independent draft curves.
- AI proposes semantic roles only. The application resolves user terms through the current formal Serving snapshot, applies scope validation, constructs the supported cross-statistics plan, and performs the aggregate read.
- The AI never receives a direct cross-statistics execution capability. It cannot submit arbitrary query text, SQL, internal identifiers, raw JD content, or credentials.
- Existing deterministic term recognition remains available as a high-confidence validation and fallback signal; it MUST NOT skip the separate AI query-shape phase for a request classified as `trend`. An AI cross decision can enter the validated cross path even when deterministic wording rules did not match.
- When an AI ordinary-trend decision conflicts with high-confidence evidence from the user wording and formal snapshot, the application sends exactly one correction request. The correction provides the exact user fragments and the inferred roles, including which fragments form filters and which express grouping.
- Correction evidence is limited to public-safe user wording and dimension-role facts. It excludes internal identifiers, SQL, raw tool payloads, model chain-of-thought, JD content, and credentials.
- If one correction still produces an ordinary decision, invalid data, or a timeout, the application records the disagreement safely and proceeds with the validated application-owned cross-statistics plan. It does not make another correction attempt and does not let global ranking answer the constrained question.
- Current effective-job cross statistics and historical single-dimension trend curves remain separate products. Current cross ranking is used for the textual answer; selected groups may create independent curves under the existing curve contract and curve limit.
- The visible explanation must state that independent curves are not historical intersections. A chart failure does not invalidate verified current statistics, and a statistics failure must never be reported as zero.
- The scope-validation behavior continues to prohibit silent condition removal, widening an unknown value into a global query, or claiming that global ranking satisfies a cross-dimension request.

## Testing Decisions

- Tests will exercise observable request behavior through the existing high-level trend-request runner seam: given a user query, a controlled AI adapter and controlled Serving adapters, assert the resulting operations, facts, draft, and user-visible explanation rather than private helper calls.
- The principal positive test uses “后台岗位主要用了哪些技术？” and verifies that the application executes a backend-job-family filtered, technology-grouped current statistic; it must not execute a global technology ranking.
- A natural-language variation suite covers phrases that mean technology grouping without using only the current fixed-rule wording, including “主要用了哪些技术” and “常用什么技术”.
- Tests cover AI-selected cross routing when deterministic phrase rules do not recognize the expression, proving that AI routing is a genuine entry path rather than a cosmetic annotation.
- Tests cover disagreement handling: an ordinary-trend decision conflicting with high-confidence scope evidence causes one correction containing the original user fragments and dimension roles; a second disagreement triggers application fallback without a second correction or a global answer.
- Tests cover malformed and timed-out correction responses, confirming that they are bounded and that safe application fallback preserves the scoped answer.
- Tests cover multiple sub-queries to ensure each filter, grouping dimension, exclusion, and ranking stays attached to its own request.
- Tests cover formal-value failures and ambiguous mappings to ensure the application does not broaden the request or execute an unverified cross query.
- Tests cover the distinction between current cross-statistics text and independent historical curves, including the required user-facing limitation statement.
- Tests cover partial delivery: verified cross statistics remain deliverable if draft creation fails, while failed aggregate statistics are never rendered as zero.
- Tests extend the project's existing cross-runner, cross-scope, provider-contract, and stream-event test patterns. They assert public outcomes, bounded attempts, and safe audit classifications rather than provider payload internals or database implementation details.

## Out of Scope

- Compound historical trend curves representing intersections such as “backend AND C++”.
- Historical cross-statistics aggregation or presenting current cross statistics as a historical result.
- Allowing AI to execute arbitrary SQL, direct database reads, unrestricted tools, or mutations.
- Exposing raw JD text, job identifiers, internal configuration identifiers, audit payloads, model reasoning, or credentials in AI prompts, user events, or user-facing copy.
- Unbounded correction loops, autonomous dashboard application, or changes to the user's requirement to confirm draft curves before applying them.
- Changing the existing public single-curve trend API solely to represent cross conditions.
- A general performance redesign of global `rank_trend_values`; this specification prevents that path from answering confirmed cross-dimension questions but does not replace its implementation for unrelated global rankings.

## Further Notes

- This document intentionally records a local specification only. Per the current request, it is not published to an Issue Tracker and does not create an OpenSpec change.
- The decision supersedes the earlier assumption that deterministic text recognition is the sole authority for entering current cross statistics. Deterministic recognition remains an important validation and fallback signal.
- The resulting design preserves a small external interface at the trend-request runner seam while concentrating routing, validation, fallback, and Serving access in one internal module sequence.
