# Proposal

## Why

交叉统计目前能安全拒绝部分无法表达的请求，但 B-05 会把“同一筛选范围需要两个分组”错误地回退成成功，B-06 等不可统计请求也不能保留已确认的独立趋势曲线。用户需要完整、可解释的多分组交付，以及在交叉数量不可计算时仍可使用的、不会冒充原条件的部分草稿。

## What Changes

- 新增 `trend.cross-presentation` 受限 AI 回合：仅在存在多个已验证曲线候选且需要在全局 8 条上限内取舍时，按用户原话分配各候选集合的展示名额并给出简短理由。
- 保持统计事实、正式值、排序和具体曲线值完全由服务端决定；展示分配回合只能在服务端提供的候选集合引用与数量上选择，不能新增值、改变范围、排名或统计结论。
- 支持同一已确认筛选范围派生多个不同 `group_by` 的交叉子查询，例如“后端岗位主要用了哪些技术和哪些项目”；分别执行、分别交付文字排名，并在图表容量内由展示分配回合选择独立曲线。
- 将交叉统计的失败交付扩展为统一的安全降级：只要可从用户原话和正式快照验证独立单维度条件，就交付这些条件曲线作为 `partial` 草稿，并明确哪些交叉统计无法计算及曲线不表示原交集或并集。
- 对不支持的跨维度并集，明确不能回答并集排名；可交付其两侧已验证条件的独立趋势，不将它们相加、合并或冒充并集。
- 为展示分配回合增加受控模型角色/严格合约、审计与安全的确定性后备；并让 query-shape benchmark 记录完整流的终态、限制说明和草稿条件，而不是只依据路由阶段标签阅卷。

## Capabilities

### New Capabilities

- `ai-cross-presentation-allocation`: 在服务端验证后的多组曲线候选之间，以严格、受限的 AI 展示分配决定全局曲线容量，并交付可验证的分配理由。
- `ai-cross-safe-degraded-delivery`: 当交叉统计无法完整执行时，交付清楚标注为独立趋势的已验证部分草稿，且不扩大、改写或伪造原交叉语义。
- `ai-trend-terminal-evaluation-evidence`: 为趋势模型评测记录最终流状态、限制说明与草稿语义，使边界题按用户可见结果而非中间路由标签判定。

### Modified Capabilities

- None. The repository's active OpenSpec inventory has no synced capability for the archived cross-statistics or model-registry requirements; this change therefore establishes the durable active specifications for the newly added behavior.

## Impact

- Affected code: `internal/aitrend` cross scope, application planning, curve draft construction, Qwen provider contracts/prompts, debug/audit events, and evaluation helpers/tests.
- Affected configuration: model registry gains a role binding for the presentation-allocation turn, with strict-schema/non-streaming capability validation and existing non-secret accounting.
- Affected documentation: AI trend prompt library, v3 benchmark contract and result-record format.
- No database migration, raw JD exposure, public model selection, or composite trend-curve API is introduced; all fallback curves remain existing independently validated single-dimension series.
