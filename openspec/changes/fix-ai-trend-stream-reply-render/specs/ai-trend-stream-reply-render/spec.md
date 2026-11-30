# Spec Delta

## Purpose

让 AI 趋势草稿面板将已收到的流式摘要平稳地显示为连续文本，使用户能观察到内容逐步形成而不会看到整段消息反复闪烁或重置。

## ADDED Requirements

### Requirement: Stable streamed reply surface
系统 SHALL 在同一 AI 趋势请求的连续摘要增量到达时保留同一个可见回复节点，并仅扩展其文本内容；不得为每个增量重新播放整段回复的离场或进入动画。

#### Scenario: Consecutive summary increments
- **WHEN** 同一请求连续收到两个或以上 `assistant_message` 文本增量
- **THEN** 已显示回复节点保持挂载，文本在末尾追加，且先前可见文本不淡出、不重置

### Requirement: Progressive character display
系统 SHALL 将已收到的摘要文本通过显示队列渐进追加到回复末尾，并保持原始字符顺序与最终完整内容；单个传输增量包含多个字符时，用户仍可观察到连续的逐字或逐小段推进。

#### Scenario: Multi-character transport increment
- **WHEN** 后端在一个 `assistant_message` 事件中发送多个字符
- **THEN** 回复面板连续显示该文本直到完整，且最终显示内容与所有已接收增量的拼接结果完全一致

### Requirement: Terminal and cancellation behavior preserve visible text
系统 SHALL 在请求成功、部分完成、停止、失败或组件卸载时停止无效显示调度；已经显示的文本必须保留，且新的请求不得显示前一请求尚未消费的摘要字符。

#### Scenario: Stop during progressive display
- **WHEN** 用户在摘要仍在渐进显示时停止当前请求
- **THEN** 面板保留已经显示的部分并标记结果不完整，后续帧不得继续显示已取消请求的待显示文本

#### Scenario: New request after a prior stream
- **WHEN** 用户在前一请求结束或停止后发起新的 AI 趋势请求
- **THEN** 新回复从空白显示队列开始，且不会混入前一请求尚未显示的字符

### Requirement: Activity list yields to the streamed summary
系统 SHALL 在同一请求的首段非空 `assistant_message` 增量到达时折叠工具活动列表。用户在摘要输出期间再次展开列表时，后续摘要增量不得强制改变其选择。

#### Scenario: First summary increment arrives while tool activity is visible
- **GIVEN** 当前请求已有一条或多条工具活动，且工具列表处于展开状态
- **WHEN** 系统收到该请求首段非空 `assistant_message` 增量
- **THEN** 工具列表立即折叠，而不等待 `done` 事件

### Requirement: Activity parameters stay within the chat panel
系统 SHALL 将工具活动列表限制在 AI 对话面板可用宽度内。长工具参数必须自动换行，活动列表不得出现横向滚动条，并可通过纵向滚动查看更多活动。

#### Scenario: Long serialized tool parameters
- **WHEN** 工具活动包含超过对话面板宽度的序列化参数
- **THEN** 参数在面板内换行，面板及活动列表不产生横向滚动

### Requirement: Draft is visible before summary display completes
系统 SHALL 在收到包含有效曲线的 `draft` 流事件时立即发布待确认草稿，不得等待逐字摘要显示队列排空或 `done` 事件。草稿与摘要可以并行显示。

#### Scenario: Draft arrives while the summary display queue is pending
- **GIVEN** 当前请求已有尚未显示完毕的 `assistant_message` 摘要字符
- **WHEN** 系统收到包含至少一条曲线的 `draft` 事件
- **THEN** 待确认草稿立即显示，摘要继续按既有队列逐字或逐小段追加
