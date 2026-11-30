# Proposal

## Why

生产模型已开始使用 `rank_trend_values`，但 HTTP 流安全白名单遗漏该工具。模型完成首轮分析后，发送排名工具的进行中事件会被 HTTP 层拒绝，导致流立即失败，草稿无法生成。

白名单修复后，项目全维度排名仍会在最终 Intent 前失败：`rank_trend_values`
已在内部读取每个候选的趋势摘要并返回有界排名，但工具会话守卫只认可单独的
`read_trend_summary` 或 `batch_trend_summary`。因此它错误要求模型再调用一次冗余
摘要工具，并在模型直接返回最终 Intent 时以 `invalid_combination` 终止。

## What Changes

- 将 `rank_trend_values` 加入安全工具白名单。
- 保留并过滤该工具允许的安全参数，使前端可以展示完整工具调用。
- 增加 HTTP 流回归测试。
- 将成功的 `rank_trend_values` 作为全维度排名场景的趋势证据；其后可直接返回
  最终 Intent，由现有确定性草稿构建与校验继续完成。
- 增加项目排名工具结果直接进入草稿的回归测试。

## Impact

影响 AI 趋势 NDJSON 流的工具事件转发和工具会话完成条件；不改变 Serving 查询、
Draft 结构或提示词。
