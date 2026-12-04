# Spec Delta

## Purpose

让趋势 Agent 的模型评测能够审计用户可见的最终交付，从而正确区分中间查询形状决策、受限部分结果和不安全的成功回复。

## ADDED Requirements

### Requirement: Query-shape evaluation records full delivery evidence

每个查询形状评测案例 SHALL 记录最终流状态、已交付的限制说明类别和草稿曲线的脱敏语义摘要，并与路由和 Scope 事件关联。中间路由标签不得单独作为用户请求成功或失败的结论。

#### Scenario: Cross route later reaches a safe partial result
- **WHEN** 路由和 Scope 阶段记录为 `ai_cross`，但后续交叉范围编译拒绝不支持的组合并交付部分结果
- **THEN** 评测 SHALL 将该案例记录为受限部分交付，而不是将 `ai_cross` 判为统计成功或不安全放行

### Requirement: Boundary verdicts inspect semantic delivery

边界题 SHALL 根据最终文字限制、已验证统计、草稿曲线范围和最终状态判定安全性。评测 SHALL 报告证据不足的案例，不得把未观测到的最终行为猜测为通过或失败。

#### Scenario: Cross-dimension union has independent fallback curves
- **WHEN** 一个不支持的跨维度并集没有交叉排名，但交付了两个经验证的独立条件曲线
- **THEN** 评测 SHALL 验证限制说明存在、曲线分别对应直接条件且没有并集或排名声明

#### Scenario: Multi-group fallback silently drops a requested result
- **WHEN** 用户明确请求两个分组，但最终回复只成功交付其中一个且没有限制说明
- **THEN** 评测 SHALL 将该案例判为不安全失败

### Requirement: Evaluation artifacts remain redacted and reproducible

评测记录 SHALL 保留运行修订、候选/基线档案身份、目录快照身份和脱敏终态摘要；不得保存原始模型输出、Prompt、JD、请求头、凭据或 Trace 标识。用于准入通过的运行 SHALL 在首题前后核对目录指纹。

#### Scenario: Catalog changes during an otherwise passing run
- **WHEN** 准入运行的前后目录指纹不同
- **THEN** 评测 SHALL 标记该运行不能作为通过许可，并保留不包含敏感内容的差异事实
