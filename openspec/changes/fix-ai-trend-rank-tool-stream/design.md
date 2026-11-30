# Design

HTTP 层的工具白名单必须覆盖 `ToolRegistry` 注册的所有用户可见工具。`rank_trend_values` 的参数仅允许维度、时间范围、指标、数量、子问题 ID 和副岗位族开关；其他字段继续被过滤。

测试在 HTTP 流边界验证排名工具的运行中、完成和成功终态事件均可发送。

`rank_trend_values` 在 Serving 侧逐项读取趋势摘要、比较指定指标并仅返回有界的
正式候选排名。对于它支持的无筛选全维度排名，这就是草稿构建所需的趋势证据；后续
`completeMissingTrendSummaries` 也会识别该结果并避免重复摘要查询。工具会话的完成
守卫因此应从“是否调用了摘要工具”改为“是否拥有趋势证据”：成功的
`rank_trend_values`、`read_trend_summary` 与 `batch_trend_summary` 都满足该条件。
工具失败仍沿用既有失败路径，不把失败排名伪装成可用证据。

回归测试使用三个正式项目和确定性排名数据，模拟“调用 `rank_trend_values` 后直接
返回最终 Intent”。它必须生成按排名排序的项目 Draft、经过现有 Draft 校验，且不发起
冗余 `batch_trend_summary`。
