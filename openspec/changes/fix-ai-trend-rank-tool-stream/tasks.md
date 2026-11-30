# Tasks

## Rank tool stream

- [x] 1.1 增加红测，复现 `rank_trend_values` 被 HTTP 层拒绝。
- [x] 1.2 加入白名单并过滤安全参数。
- [x] 1.3 增加红测，复现项目全维度排名后直接返回最终 Intent 被错误拒绝。
- [x] 1.4 将成功的 `rank_trend_values` 纳入工具会话的趋势证据守卫，保留失败处理和
  现有草稿校验。
- [x] 1.5 增加红测，复现成功项目排名后 Qwen 未进入严格最终 JSON 阶段，以及最终
  Intent 携带无语义 `include_secondary` 时无法生成 Draft。
- [x] 1.6 将排名结果接入 Qwen 的最终 JSON 阶段，收紧 Agent Schema 和提示词，并在
  模型专用解码入口规范化非岗位族 `include_secondary`，保持正式契约严格校验。
- [x] 1.7 增加红测，复现成功排名后模型把工具 `sub_query_id` 复制到最终 Intent，导致
  严格解码耗尽纠错轮次。
- [x] 1.8 在模型专用 JSON 规范化中仅移除最终 Intent 的冗余 `sub_query_id`，同步提示词，
  保持正式契约对未知字段的拒绝。
- [x] 1.9 增加红测，复现成功排名后最终子问题携带扁平 `metric` 和重复时间字段，导致
  严格解码耗尽纠错轮次。
- [x] 1.10 在模型专用 JSON 规范化中将已知排行工具别名收敛为 `ranking` 和顶层时间范围，
  同步提示词并保持其他未知字段严格失败。

## Verification

- [x] 2.1 运行相关 Go 测试、全量 Go 质量门、OpenSpec 严格校验和 diff 检查。
- [x] 2.2 部署后用真实业务问题确认排名工具能够继续进入趋势摘要和 Draft。
