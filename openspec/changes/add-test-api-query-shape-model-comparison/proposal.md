# Proposal

## Why

`qwen3.7-flash` 已获当前工作区授权，且可能以显著更低成本提供查询形状所需的严格 JSON Schema 能力。现有测试 API 只能以默认 `qwen-plus` 运行完整 DEBUG 请求；为了比较两者，若直接读取运行时密钥并构造请求会违反密钥边界。

## What Changes

- 为已受控、仅测试 API 的 AI DEBUG 请求增加可选的查询形状模型选择，且只允许 `qwen-plus`（JSON Object 基线）与 `qwen3.7-flash`（strict JSON Schema 候选）。
- 保持默认与所有正常用户请求为 `qwen-plus`；模型选择仅影响该次 DEBUG 请求的无工具查询形状回合，不影响服务分类、工具规划、最终交付或正式 API。
- 保持现有 DEBUG 来源、大小、时限和脱敏约束；对不支持的模型值在调用模型前拒绝。
- 使用固定的普通、交叉与需纠偏问题集，在测试 API 上记录仅含模型名、请求配置、HTTP 状态、用量、路由和纠偏枚举的对比结果，不保存提示词、模型正文、JD、SQL 或凭据。

## Capabilities

### New Capabilities

无。

### Modified Capabilities

- `test-api-debug-toggle`: 受控测试 API DEBUG 调用可为单次查询形状比较选择固定白名单模型，且维持现有隔离与审计边界。

## Impact

- `internal/httpserver` 的 DEBUG 请求契约和测试。
- `internal/aitrend` 的查询形状模型选择边界、DEBUG 元数据和测试。
- 测试 API 的受控 DEBUG 验收记录；不修改正式运行时配置、模型密钥、数据库模型或公网监听。
