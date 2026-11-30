# Tasks

## Rank tool stream

- [x] 1.1 增加红测，复现 `rank_trend_values` 被 HTTP 层拒绝。
- [x] 1.2 加入白名单并过滤安全参数。
- [x] 1.3 增加红测，复现项目全维度排名后直接返回最终 Intent 被错误拒绝。
- [x] 1.4 将成功的 `rank_trend_values` 纳入工具会话的趋势证据守卫，保留失败处理和
  现有草稿校验。

## Verification

- [x] 2.1 运行相关 Go 测试、全量 Go 质量门、OpenSpec 严格校验和 diff 检查。
- [ ] 2.2 部署后用真实业务问题确认排名工具能够继续进入趋势摘要和 Draft。
