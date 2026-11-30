# Proposal

## Why

AI 趋势草稿中的岗位族曲线偶尔缺少 `includeSecondary`。前端将缺失值序列化为字符串 `undefined`，使 Serving API 按契约返回 `400 invalid_query`，用户无法将草稿加入右侧曲线配置。

## What Changes

- 将 AI 趋势草稿中的岗位族范围归一化为明确布尔值；缺失范围默认表示“仅主岗位族”。
- 让趋势、事件和明细请求仅为岗位族发送 `include_secondary=true` 或 `include_secondary=false`，防止运行时异常数据进入 URL。
- 增加草稿应用和请求 URL 的回归测试，覆盖字段缺失的外部 AI 草稿。

## Capabilities

### New Capabilities

- `ai-trend-job-family-query`: 保证 AI 生成的岗位族曲线能以明确范围安全地应用到趋势查询。

### Modified Capabilities

<!-- No existing repository specs are present. -->

## Impact

- 影响 `web/src/lib/ai-trend-draft-state.ts` 的流式草稿输入边界，以及 `web/src/api/jd-api.ts` 的趋势相关 URL 生成。
- 不改变 Serving API 的严格校验、曲线数据、草稿协议版本或部署流程。
