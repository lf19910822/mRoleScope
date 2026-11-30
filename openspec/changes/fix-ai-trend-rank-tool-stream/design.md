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

Qwen provider 必须与工具会话守卫使用相同的趋势证据定义。成功的
`rank_trend_values` 结果应使 provider 关闭工具、携带有界证据并使用严格的
`ai-trend-agent-v1` JSON Schema 请求最终 Intent，避免排名后退回非结构化工具轮。

`include_secondary` 的业务语义仅属于 `job_family`。Agent Schema 用条件约束禁止
其他维度携带该字段，规划提示词也明确此规则。兼容不完全遵守 Schema 的模型端点时，
仅模型输入使用的解码入口会在严格字段解码后、语义校验前清除项目、技术和地点上的该
字段；未知字段、其他无效组合和对外 `DecodeAgentResponse` 均继续严格拒绝。该规范化
不改变任何 Serving 查询参数或 Draft 曲线。

回归测试应覆盖 Qwen 在成功排名工具后进入严格最终 JSON 阶段，以及工具循环接收带有
项目 `include_secondary` 的最终 Agent 响应时直接生成排名 Draft、没有额外摘要调用或
纠错轮次。

模型有时会把排名工具的 `sub_query_id` 复制进最终 Intent 子问题。该字段在最终 Intent
中与 `id` 重复且没有额外语义，因此模型专用 JSON 规范化会仅在根 Intent 或
`trend_intent` 的 `sub_queries` 项中删除它，再交给严格解码；其他未知字段仍由严格
解码拒绝。提示词明确该字段只可用于工具调用。回归测试覆盖成功项目排名后携带这一
冗余字段仍可产生 Draft，同时证明正式 `DecodeAgentResponse` 继续拒绝它。

同一模型边界还会规范已知的排行工具参数形状：当子问题的 `ranking` 是对象时，扁平
`metric`、`order`、`limit` 仅在其嵌套字段缺失时写入 `ranking`，然后移除扁平副本；
当顶层已有 `time_range` 时，移除子问题中重复的 `time_range`、`range`、开始和结束日期。
这只处理与已完成工具调用对应的冗余表示，不放宽正式 Intent 对其他未知字段或无效
`ranking` 的校验。
