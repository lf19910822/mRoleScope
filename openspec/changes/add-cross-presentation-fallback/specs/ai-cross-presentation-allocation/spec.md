# Spec Delta

## Purpose

让一个明确的交叉筛选范围可以产生多个不同维度的可信排名，并在既有八条曲线容量内，以受限且可验证的展示分配呈现这些结果。

## ADDED Requirements

### Requirement: One verified filter scope can produce multiple verified group rankings

当用户在同一已确认筛选范围中明确要求多个不同分组维度时，系统 SHALL 将每个分组作为独立的交叉子查询执行和交付；不得任选一个分组后将部分结果称为完整回答。

#### Scenario: Backend jobs are grouped by technologies and projects
- **WHEN** 用户询问“后端岗位主要用了哪些技术和哪些项目”，且岗位族、技术和项目语义均可确认
- **THEN** 系统分别交付后端范围内的技术排名与项目排名，并保持两份排名使用相同的已确认后端筛选范围

#### Scenario: One requested grouping cannot be verified
- **WHEN** 同一筛选范围中的一个分组无法验证而另一个分组已验证
- **THEN** 系统只交付已验证分组的结果，并明确说明未交付的分组；不得将失败分组静默替换为另一个分组

### Requirement: Presentation allocation is bounded and cannot alter facts

当多个已验证候选集合竞争有限曲线容量时，系统 SHALL 允许受控展示分配回合只选择每个服务端候选集合的展示数量并给出理由。服务端 SHALL 保持正式值、排序、统计范围、具体候选顺序和全局曲线容量的最终控制权。

#### Scenario: Allocation balances two requested rankings
- **WHEN** 技术排名和项目排名均有已验证候选，且加上直接条件曲线后超过八条容量
- **THEN** 系统仅采用有效分配中的数量配额，从各服务端排名的前列生成曲线，并向用户说明该分配理由

#### Scenario: Allocation tries to add an unverified value or exceed capacity
- **WHEN** 展示分配输出引用未知候选、改变排名、遗漏仍有候选的明确请求分组，或使总数超过八条
- **THEN** 系统 SHALL 拒绝该分配并使用确定性的受限分配；不得发送超范围或伪造的曲线

### Requirement: Allocation failure has a deterministic, user-safe fallback

展示分配回合不可用、超时或未通过严格合约时，系统 SHALL 在已验证候选中采用确定性分配，并只以用户可理解的容量说明解释结果；不得暴露模型、合约或内部失败状态。

#### Scenario: Presentation model is unavailable
- **WHEN** 多分组统计已完成但展示分配回合失败
- **THEN** 系统仍在八条容量内交付确定性选择的独立曲线，并说明因图表容量有限而展示了各已验证分组的代表性趋势
