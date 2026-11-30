# Proposal

## Why

生产模型已开始使用 `rank_trend_values`，但 HTTP 流安全白名单遗漏该工具。模型完成首轮分析后，发送排名工具的进行中事件会被 HTTP 层拒绝，导致流立即失败，草稿无法生成。

白名单修复后，项目全维度排名仍会在最终 Intent 前失败：`rank_trend_values`
已在内部读取每个候选的趋势摘要并返回有界排名，但工具会话守卫只认可单独的
`read_trend_summary` 或 `batch_trend_summary`。因此它错误要求模型再调用一次冗余
摘要工具，并在模型直接返回最终 Intent 时以 `invalid_combination` 终止。

真实测试环境进一步表明，成功的排名工具结果没有让 Qwen 进入严格的最终 JSON
阶段；模型可能在最终 Intent 的非岗位族子问题上重复输出
`include_secondary`。该字段对项目、技术和地点没有语义，但当前通用 Agent Schema
允许它，严格契约随后会拒绝整个 Intent，浪费纠错轮次后仍无法生成草稿。

修复上述字段后，同一次真实验收显示另一种工具参数泄漏：模型将
`rank_trend_values` 的 `sub_query_id` 复制到最终 Intent 的子问题中。最终 Intent 已以
`id` 表示该标识，`sub_query_id` 只属于工具参数；严格解码正确拒绝它，但重复纠错后仍
会阻断草稿生成。

字段形状检查还显示，兼容端点会把排行工具的扁平 `metric` 和 `time_range` 复制到最终
子问题，而正式 Intent 要求指标位于 `ranking.metric`、时间位于顶层 `time_range`。
这些字段同样没有新增语义，却会逐字段耗尽纠错轮次。

## What Changes

- 将 `rank_trend_values` 加入安全工具白名单。
- 保留并过滤该工具允许的安全参数，使前端可以展示完整工具调用。
- 增加 HTTP 流回归测试。
- 将成功的 `rank_trend_values` 作为全维度排名场景的趋势证据；其后可直接返回
  最终 Intent，由现有确定性草稿构建与校验继续完成。
- 增加项目排名工具结果直接进入草稿的回归测试。
- 让成功的排名工具结果也触发 Qwen 的严格最终 JSON 阶段，并在提示词与 Schema
  中明确 `include_secondary` 仅适用于 `job_family`。
- 在模型输入边界丢弃非岗位族 `include_secondary` 的无语义值，同时保留正式
  `DecodeAgentResponse` 对该无效组合的严格拒绝。
- 增加真实工具循环下“项目排名后携带无语义副岗位族开关”仍可生成 Draft 的回归测试。
- 明确 `sub_query_id` 仅属于排名工具，并在模型输入边界移除最终 Intent 中该冗余字段；
  对外契约仍拒绝任意未知字段。
- 将最终子问题中已知的排行工具别名 `metric`、`order`、`limit` 规范到 `ranking`，并在
  顶层时间范围已存在时移除重复的工具时间字段；对外契约继续严格拒绝它们。

## Impact

影响 AI 趋势 NDJSON 流的工具事件转发、工具会话完成条件和模型输入规范化；不改变
Serving 查询或 Draft 结构。
