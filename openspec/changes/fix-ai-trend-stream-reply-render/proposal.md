# Proposal

## Why

AI 趋势摘要已经以 NDJSON 增量传输，但前端将完整摘要文本作为过渡节点的 key。每个增量都会卸载并重新进入整段回复，造成抖动，无法呈现连续的打字机式输出。

## What Changes

- 将 AI 摘要显示改为稳定的回复节点，流式增量不得触发整段回复的离场和重新进入动画。
- 在前端显示层引入有界的逐字输出队列，将已经收到的 AI 摘要连续追加到可见文本末尾。
- 在收到首段 AI 摘要时立即折叠工具活动列表，让摘要获得对话面板的可用空间。
- 将工具活动列表限制在对话面板宽度内，长参数自动换行且仅允许纵向滚动。
- 在收到有效曲线草稿事件时立即发布草稿，使其可与尚在逐字显示的 AI 摘要并行呈现。
- 在完成、停止、失败和组件卸载时正确清理显示队列，保持已接收文本、草稿和既有请求取消语义。
- 增加覆盖连续流式增量的前端回归测试，验证回复节点不被替换且最终文本完整。

## Capabilities

### New Capabilities

- `ai-trend-stream-reply-render`: 在 AI 趋势草稿面板中稳定、渐进地显示流式摘要回复。

### Modified Capabilities

<!-- No existing repository specs are present; this change introduces the capability above. -->

## Impact

- 影响 `web/src/lib/ai-trend-draft-state.ts` 的摘要显示、草稿发布时间与工具列表展开状态，以及 `web/src/views/JobTrendView.vue` 的 AI 对话回复和活动列表渲染。
- 不改变 AI 趋势 NDJSON 协议、后端模型调用、草稿结构、筛选条件或 Serving 数据。
- 不新增运行时依赖；使用浏览器现有的帧调度能力完成显示。
