# Proposal

## Why

真实 Agent 调试显示，已被服务分类器判定为 `trend` 的请求会间歇性返回仅含
`response_modes: ["trend"]` 的外层对象。当前 Agent Schema 允许该半截对象，
随后首轮恢复逻辑又将其静默降级为 `guidance`，导致趋势请求没有工具调用、没有
Draft，却以成功结束。

纯指导的初始自然语言输出仍应安全收口为 `guidance`，但不能覆盖分类器已确定的
趋势语义。

## What Changes

- 根据服务端分类生成最终 Agent JSON Schema：包含 `trend` 的请求使用要求完整
  `trend_intent` 的 Schema；纯 `guidance` 继续使用允许省略趋势 Intent 的基础 Schema。
- 初始 Agent 轮无法形成结构化响应且没有工具调用时，仅当服务分类结果不含
  `trend` 才安全降级为 `guidance`，继续正常流式回复。
- 当服务分类结果包含 `trend` 时，初始缺失或无效 `trend_intent` 必须进入已有的
  结构化校正回路并重试，不得降级为 `guidance`。
- 工具调用消息同时带有文本时，忽略该阶段文本并保留工具调用，最终由 Agent 响应统一表达 `trend`/`guidance`。
- 对趋势请求的校正和最终失败保留结构化校验事件；不保存模型原始回复到普通审计。
- 为上述路径增加 provider 和 orchestrator 回归测试。

## Capabilities

### New Capabilities

- `ai-agent-contract-recovery`: Agent 结构化响应失败时的安全降级和工具流程恢复。

### Modified Capabilities

无。

## Impact

- 影响 `internal/aitrend/intent.go`、`internal/aitrend/qwen_provider.go`、
  `internal/aitrend/orchestrator.go` 和 Agent 评测。
- 不保存模型原始回复，不改变凭据、Serving、Draft Schema 或 guidance-only 的产品语义。
