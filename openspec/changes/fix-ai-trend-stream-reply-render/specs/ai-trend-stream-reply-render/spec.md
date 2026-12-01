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

### Requirement: Activity parameters and summary share one chat scroll surface

系统 SHALL 将工具活动列表限制在 AI 对话面板可用宽度内。长工具参数必须自动换行，活动列表不得出现横向滚动条，也不得建立独立的纵向滚动容器或最大高度。为裁切横向溢出而设置的内层 CSS 不得使纵向 `visible` 计算为 `auto`，从而隐式创建第二根纵向滚动条。展开的工具活动与 AI 摘要必须位于同一个对话滚动区域中。

#### Scenario: Expanded activities with a streamed summary

- **WHEN** 工具活动已展开，且工具记录或摘要总高度超过对话面板可见高度
- **THEN** 参数在面板内换行，面板及活动列表不产生横向滚动，用户通过同一根纵向滚动条连续浏览工具记录和 AI 摘要；工具列表本身不显示独立的滚动轨道或箭头

### Requirement: Draft is visible before summary display completes

系统 SHALL 在收到包含有效曲线的 `draft` 流事件时立即发布待确认草稿，不得等待逐字摘要显示队列排空或 `done` 事件。草稿与摘要可以并行显示。

#### Scenario: Draft arrives while the summary display queue is pending

- **GIVEN** 当前请求已有尚未显示完毕的 `assistant_message` 摘要字符
- **WHEN** 系统收到包含至少一条曲线的 `draft` 事件
- **THEN** 待确认草稿立即显示，摘要继续按既有队列逐字或逐小段追加

### Requirement: Individual draft curves can be applied to configuration

系统 SHALL 不展示草稿曲线的 AI 匹配状态标记或提示。每条草稿曲线 SHALL 提供删除按钮和指向右侧轨道的应用图标；应用图标仅在该曲线条件完整时可点击。条件完整的草稿曲线被应用时，系统必须使用与右侧配置相同的规范化条件口径判重。鼠标进入图标区域 500ms 后，系统 SHALL 显示当前动作说明。

#### Scenario: Incomplete draft condition

- **GIVEN** 一条草稿曲线缺少统计值，或比较维度缺少比较符
- **THEN** 该行的入轨应用图标为灰色且不可点击

#### Scenario: Delayed application affordance

- **GIVEN** 用户将鼠标停留在一条草稿曲线的应用图标区域
- **WHEN** 指针持续停留 500ms
- **THEN** 完整条件显示“应用该条”，不完整条件显示“配置缺失”

#### Scenario: New draft condition

- **GIVEN** 一条完整草稿曲线在右侧配置中不存在
- **WHEN** 用户点击该行的向右应用按钮
- **THEN** 系统创建右侧配置卡片、立即应用该曲线，并展开、滚动和高亮该新增卡片

#### Scenario: Existing draft condition

- **GIVEN** 一条完整草稿曲线已存在于右侧配置中
- **WHEN** 用户点击该行的向右应用按钮
- **THEN** 系统不创建重复曲线或重复请求数据，并展开、滚动和高亮已有配置卡片

### Requirement: Draft application keeps main-page scroll position

系统 SHALL 在定位由草稿应用创建或命中的右侧配置卡时，只滚动右侧配置列表。系统不得使用会滚动主页面祖先的卡片定位方式。

#### Scenario: Applying a draft while the main page is scrolled

- **GIVEN** 主页面已处于任意纵向滚动位置，右侧曲线配置列表可独立滚动
- **WHEN** 用户点击完整草稿曲线的入轨应用图标
- **THEN** 目标配置卡在右侧列表中滚入可见区域并获得高亮，主页面纵向滚动位置保持不变
