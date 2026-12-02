# Spec Delta

## Purpose

让趋势请求能够由 AI 识别交叉查询的语义形状，并在应用验证后安全地使用当前有效岗位交叉统计，而不把受限问题退化为全局趋势排名。

## ADDED Requirements

### Requirement: Trend requests receive an AI query-shape decision

服务类别包含 `trend` 的请求 SHALL 在任何确定性跨维规则和普通趋势规划前获得一次 AI 查询形状决定。该决定 SHALL 区分普通趋势与当前岗位交叉统计，并支持同一请求中的多个有序子问题；确定性规则 SHALL 作为验证、重判和回退证据，而不得跳过这次决定。

#### Scenario: A natural cross-dimension ranking is recognized
- **WHEN** 用户询问“后台岗位主要用了哪些技术”且服务类别包含 `trend`
- **THEN** 系统 SHALL 将岗位族作为筛选维度、技术关键词作为分组维度，进入当前岗位交叉统计路径

#### Scenario: An ordinary trend remains ordinary
- **WHEN** 用户仅请求“C++ 的岗位数量趋势”且没有其他筛选维度
- **THEN** 系统 SHALL 保留既有单维趋势规划，不得凭空创建交叉统计

#### Scenario: Separate sub-questions retain order
- **WHEN** 一个趋势请求包含两个可确认的交叉统计子问题
- **THEN** 系统 SHALL 保持每个子问题的筛选条件（包括排除）、分组维度、排序指标、顺序和展示顺序，不得相互合并、交换或泄漏条件

#### Scenario: Deterministic evidence does not bypass query-shape planning
- **WHEN** 用户原话已经被确定性规则识别为高置信跨维请求且服务类别包含 `trend`
- **THEN** 系统 SHALL 仍先获得一次 AI 查询形状决定，再将确定性证据用于验证、重判或安全回退

### Requirement: AI query-shape proposals are semantically bounded

交叉查询形状 SHALL 表达筛选维度、对应用户原词、每项筛选的包含或排除角色、分组维度、统计目标、排序指标、展示数量及独立曲线意图。AI SHALL 只提议语义角色，不得提交 SQL、数据库标识、JD 原文或直接统计执行参数。

#### Scenario: A cross proposal supplies filter and grouping roles
- **WHEN** AI 将一个趋势请求判定为交叉统计
- **THEN** 系统 SHALL 获得可分别验证的筛选角色和分组角色，而非仅获得一组未区分用途的维度

#### Scenario: Unsafe proposal content is rejected
- **WHEN** AI 的查询形状包含任意 SQL、岗位标识、原始 JD 内容或未受支持的执行参数
- **THEN** 系统 SHALL 拒绝该形状，且不得将该内容发送到 Serving 聚合或用户流式事件

### Requirement: Query-shape has an entitlement-safe structured transport profile

Qwen 查询形状初判和唯一允许的重判 SHALL 使用当前北京工作区已获授权的 `qwen-plus`、`response_format.type=json_object`，并 SHALL 省略 `max_tokens` 及 `tools`。应用 SHALL 对返回内容执行既有版本化严格解码和语义验证；JSON Object 仅保证有效 JSON，不得被当作执行授权。普通工具规划和最终交付 SHALL 保持既有模型/工具配置，不得为此将工具调用和结构化输出合并到同一次模型调用。

#### Scenario: An ordinary request receives a schema-conformant decision
- **WHEN** 用户仅请求“C++ 的岗位数量趋势”
- **THEN** 查询形状回合 SHALL 以无工具、无 `max_tokens` 的 JSON Object 配置返回内容；应用只在其通过严格解码后采用 ordinary 决定，随后进入既有单维趋势规划

#### Scenario: A cross request keeps strict schema separate from tools
- **WHEN** 用户询问“后台岗位主要用了哪些技术”
- **THEN** 查询形状回合 SHALL 使用上述 JSON Object 配置；其后的交叉统计仍由应用执行，且该回合不得发送任何工具定义

#### Scenario: An unavailable query-shape call does not block an unscoped trend
- **WHEN** 查询形状初判不可用或未通过严格解码，且应用未从用户原话和正式快照确认完整交叉范围
- **THEN** 系统 SHALL 记录 `unavailable` 路由并继续既有普通趋势工具规划；不得将该不可用决定当作筛选条件、交叉统计或全局替代答案

#### Scenario: Closed JSON Object compatibility is normalized before validation
- **WHEN** JSON Object 输出的 ordinary 子问题只有一个属于用户原话的 `include` 条件，或 cross 子问题以 `count` 表示统计目标
- **THEN** 系统 MAY 分别归一化为空 ordinary 条件和 `current_effective_jobs`，随后仍 SHALL 执行完整本地严格校验与正式快照验证；任何 exclude、多条件、未知枚举、未知字段或未出现在用户原话的条件 SHALL 被拒绝

### Requirement: Application validates and owns cross-statistics execution

应用 SHALL 使用同次请求的正式快照解析用户原词、验证范围并执行受限交叉统计。AI 不得直接调用交叉统计执行能力；无法确认的条件 SHALL 不得被删除、扩展为全局范围或作为已验证条件交付。

#### Scenario: AI selects cross statistics beyond fixed wording rules
- **WHEN** 固定文本规则未识别某种自然表达，但 AI 提议了可由正式快照验证的交叉查询形状
- **THEN** 应用 SHALL 执行经验证的交叉统计，而不是退回全局趋势排名

#### Scenario: A proposed condition cannot be resolved
- **WHEN** 用户原词无法映射到同次正式快照中的受支持范围
- **THEN** 系统 SHALL 阻止该未确认条件对应的交叉统计，不得把它当作无筛选条件执行

#### Scenario: A scoped cross question cannot use a global substitute
- **WHEN** 用户请求带已确认筛选条件的分组排名
- **THEN** 系统 SHALL 不得将全局排名描述为该筛选范围内的统计结果

### Requirement: Cross-route disagreement receives one evidence-based correction

当 AI 选择普通趋势而应用从用户原话和正式快照识别到高置信跨维语义时，系统 SHALL 发起至多一次查询形状重判。重判依据 SHALL 包含精确用户片段及其筛选或分组维度角色。

#### Scenario: Correction identifies the conflicting evidence
- **WHEN** “后台”被确认是岗位族筛选条件且“主要用了哪些技术”表达技术分组，但 AI 选择普通趋势
- **THEN** 重判请求 SHALL 说明这两个片段及其不同维度角色

#### Scenario: Correction omits sensitive internal data
- **WHEN** 系统请求 AI 重判查询形状
- **THEN** 重判依据 SHALL 不包含 SQL、内部标识、未过滤工具结果、模型推理、JD 原文或凭据

### Requirement: High-confidence disagreement falls through to safe application routing

一次重判仍返回普通趋势、无效形状或超时时，系统 SHALL 停止重判，并对已确认的高置信跨维范围执行应用侧交叉统计。该回退 SHALL 不得让全局趋势回答原受限问题。

#### Scenario: A second ordinary decision does not block the scoped result
- **WHEN** AI 在唯一允许的重判后仍选择普通趋势，而应用已确认跨维筛选和分组范围
- **THEN** 应用 SHALL 接管并继续交叉统计，且不得再请求一次重判

#### Scenario: A correction timeout remains bounded
- **WHEN** 唯一的重判调用超时
- **THEN** 系统 SHALL 不再重试重判，并按照已确认范围继续安全的应用侧交叉统计或报告无法验证的范围

### Requirement: Cross-statistics text and independent curves remain distinct

当前有效岗位交叉统计的文字结果与单维历史趋势曲线 SHALL 独立交付。文字结果 SHALL 明确其口径为当前有效岗位统计。交叉排名选出的正式分组值可生成最多八条独立曲线，且系统 SHALL 说明这些曲线不表示历史交集。

#### Scenario: Text identifies the current-statistics scope
- **WHEN** 系统交付当前有效岗位的交叉统计结果
- **THEN** 用户可见文字 SHALL 明确该结果是当前有效岗位统计，而不得将它表述为每日历史趋势指标

#### Scenario: Ranked technologies become independent curves
- **WHEN** 已验证的岗位族筛选和技术关键词分组返回排名前八的技术词
- **THEN** 系统 MAY 生成对应技术词的独立趋势草稿，并说明它们不是岗位族与技术词的历史交集

#### Scenario: Successful independent drafts remain editable and un-applied
- **WHEN** 交叉排名成功且独立曲线草稿创建成功
- **THEN** 每条曲线 SHALL 保持在既有待确认、可编辑的 Draft 流程中，且系统 SHALL 不自动应用到右侧曲线配置

#### Scenario: Statistics survive draft failure
- **WHEN** 当前交叉统计成功而独立曲线草稿无法生成
- **THEN** 系统 SHALL 仍交付已验证的交叉统计，且不得将曲线失败报告为统计值为零

### Requirement: Query-shape routing is safely auditable

系统 SHALL 为查询形状决定、一次重判和应用接管保留有界的审计与 DEBUG 事实。审计 SHALL 支持区分普通路由、AI 交叉路由、重判和接管，但不得保存敏感请求内容或模型推理。

#### Scenario: A fallback route can be diagnosed without data leakage
- **WHEN** 应用在重判失败后接管交叉统计路由
- **THEN** 审计和 DEBUG SHALL 记录安全的路由终态与稳定原因类别，而不记录 JD 原文、SQL、凭据或模型思维内容
