# Spec Delta

## Purpose

让无法完整计算的交叉统计仍能最大限度交付已验证的独立趋势，同时清楚保留原请求中未计算或无法确认的语义边界。

## ADDED Requirements

### Requirement: Safe cross failures retain independently verifiable curves

当交叉统计、其范围编译或其分组结果无法完整交付时，系统 SHALL 将用户原话和正式快照中可独立验证的正向条件作为候选趋势曲线；交付状态 SHALL 为部分结果，并说明交叉统计未能计算的范围。

#### Scenario: Unsupported cross-dimension union keeps both direct trends
- **WHEN** 用户询问“后端岗位或上海岗位主要用了哪些技术”，且后端与上海均能解析但跨维度并集不受支持
- **THEN** 系统 SHALL 说明不能计算该并集的技术排名，并交付后端与上海两条独立趋势曲线作为部分结果

#### Scenario: Cross statistics reader fails after formal scope is confirmed
- **WHEN** 交叉统计读取失败但至少一个直接正向条件的单维度趋势可读取
- **THEN** 系统 SHALL 交付可读取的独立条件曲线，并说明交叉数量本次无法计算且不得将其当作零

### Requirement: Degraded curves never impersonate unsupported combinations

部分草稿中的每条曲线 SHALL 单独通过既有曲线条件校验，并明确为独立趋势。系统 SHALL 不把它们相加、合并、标为交集/并集，或在没有已验证交叉分组结果时生成范围内排名曲线。

#### Scenario: Union fallback has no verified technology ranking
- **WHEN** 不支持的并集请求只确认了后端和上海两个直接条件
- **THEN** 草稿不得声称存在“该并集最常见技术”的排名曲线，回复 SHALL 说明两条条件曲线不表示所求并集

#### Scenario: A valid ranked group accompanies a partial fallback
- **WHEN** 一个交叉子查询的排名已验证，另一个交叉子查询失败
- **THEN** 系统可保留来自已验证排名的曲线和直接条件曲线，但 SHALL 标明失败子查询未交付

### Requirement: Unverified or unsafe conditions do not become fallback curves

系统 SHALL 不将未知、冲突、仅排除、未映射或不能读取趋势的条件伪装为可用回退曲线。没有可验证独立条件时，系统 SHALL 只交付受限说明而不生成草稿。

#### Scenario: Unknown project does not create a global or guessed curve
- **WHEN** 用户的交叉请求含有不在正式目录中的项目词，且不存在其他可独立验证的正向条件
- **THEN** 系统 SHALL 不生成项目曲线、全局曲线或猜测的岗位族曲线

#### Scenario: User cancels the request
- **WHEN** 用户在交叉统计执行中取消请求
- **THEN** 系统 SHALL 停止处理，不得在取消后继续生成降级草稿
