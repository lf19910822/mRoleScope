# Proposal

## Why

真实 DEBUG 表明，趋势请求的首轮模型回复可能只声明 `trend`，却在尚未查询
目录和趋势摘要时遗漏完整 `trend_intent`。当前恢复链能避免把它错误交付为
guidance，但工具规划与最终交付仍共用 `IntentToolTurn`，使阶段职责和错误语义
不够明确。

## What Changes

- 为 AI 趋势会话定义互斥的内部回合合约：工具规划回合只能产生受限工具调用，
  最终交付回合只能产生完整的 Agent 响应。
- 由服务端已确定的 `ServiceTags` 路由回合：纯 guidance 直接进入最终交付；含
  trend 的请求必须先取得允许的趋势证据，再进入最终 Intent 校验。
- 将规划阶段的 JSON 内容、空响应和工具调用混合结果报告为规划合约错误；它们
  不能再被解释为不完整的最终 Agent 响应，也不能把 trend 降级为 guidance。
- 保持现有草稿、流事件、Serving 工具、最终 `AgentResponse` 与前端接口不变，
  且不依赖尚未确认的 Qwen “工具调用与 strict JSON Schema 同请求”能力。

## Capabilities

### New Capabilities

- `ai-trend-turn-protocol`: 定义趋势工具规划、证据就绪和最终 Agent 交付之间的
  阶段合约及其失败语义。

### Modified Capabilities

- None.

## Impact

- 影响 `internal/aitrend/tools.go`、`orchestrator.go`、`qwen_provider.go`、
  `cross_application.go` 及其 provider、orchestrator、runner、DEBUG 回归测试。
- 不改变公开 HTTP 接口、数据库、Serving 查询口径、Draft schema 或前端事件格式。
- Qwen 适配器继续在工具规划回合使用兼容的 message 协议，只在最终交付回合使用
  trend 专用 strict Schema。
