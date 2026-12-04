# GEPA 与 Sentry Skills：提示词与工作流优化调研

**调研日期：** 2026-12-04
**状态：** 选型与试验设计建议；未安装依赖、未发送模型请求、未改动线上或测试环境。
**问题：** 是否借助 `gepa-ai/gepa` 与 `getsentry/skills` 改进 mRoleScope 的提示词迭代、评测与工作流。

## 一、核验方法与来源

本轮浅克隆并阅读两个上游仓库的 `main`，而不是依据二手介绍；下列链接固定到本次读取的提交：

| 项目 | 本次核验提交 | 主要一手来源 |
| --- | --- | --- |
| GEPA | `ce5b0d6e3d6af6c6dbec6de2c54536bbb961d309` | [README](https://github.com/gepa-ai/gepa/blob/ce5b0d6e3d6af6c6dbec6de2c54536bbb961d309/README.md)、[优化 API](https://github.com/gepa-ai/gepa/blob/ce5b0d6e3d6af6c6dbec6de2c54536bbb961d309/src/gepa/optimize_anything.py)、[适配器契约](https://github.com/gepa-ai/gepa/blob/ce5b0d6e3d6af6c6dbec6de2c54536bbb961d309/src/gepa/core/adapter.py)、[运行配置](https://github.com/gepa-ai/gepa/blob/ce5b0d6e3d6af6c6dbec6de2c54536bbb961d309/src/gepa/oa/config.py)、[许可证](https://github.com/gepa-ai/gepa/blob/ce5b0d6e3d6af6c6dbec6de2c54536bbb961d309/LICENSE) |
| Sentry Skills | `a582c51ee29d0f35e6ac321340796f77d43da733` | [README](https://github.com/getsentry/skills/blob/a582c51ee29d0f35e6ac321340796f77d43da733/README.md)、[prompt-optimizer 工作流](https://github.com/getsentry/skills/blob/a582c51ee29d0f35e6ac321340796f77d43da733/skills/prompt-optimizer/SKILL.md)、[维护规格](https://github.com/getsentry/skills/blob/a582c51ee29d0f35e6ac321340796f77d43da733/skills/prompt-optimizer/SPEC.md)、[模型适配说明](https://github.com/getsentry/skills/blob/a582c51ee29d0f35e6ac321340796f77d43da733/skills/prompt-optimizer/references/model-family-notes.md)、[许可证](https://github.com/getsentry/skills/blob/a582c51ee29d0f35e6ac321340796f77d43da733/LICENSE) |

同时核对了本仓库现状：趋势评测已有固定 Serving 快照、结构化轨迹和 Qwen provider，但 [`cmd/ai-evaluation/provider.go`](../../../cmd/ai-evaluation/provider.go) 的真实评测会把一个档案绑定到全部在线趋势角色，不能直接用来评估“仅 `trend.query-route` / `trend.cross-scope` 使用 Flash”的候选提示词；本机默认 `python3` 为 3.8.10。

## 二、先给结论

两者解决的问题不同，应该组合使用，但都**不能替代** mRoleScope 现有的 Go 编排器、strict Schema、服务端接地校验、模型档案登记表或人工发布决策。

| 选择 | 建议 | 原因 |
| --- | --- | --- |
| Sentry `prompt-optimizer` 的工作法 | **立即借鉴，先不整体安装** | 它把“先定义合约和评测，再产生 2–4 个候选，再以同一切片和留出集比较”的纪律写得很完整，与当前“先改 `提示词-v2`、审核后才入代码”的方式完全一致。它是工作流说明，不是运行时依赖。 |
| GEPA | **在专门的离线 POC 中试用** | 它能在确定性评分和失败反馈的驱动下搜索提示词候选，适合已限定的查询形状节点；但前提是先做机器可跑的评测与候选提示词注入 seam。现在直接安装不会自动提升线上表现。 |
| 把任一项目直接加入线上 API/Worker/CVM | **不建议** | GEPA 的搜索会产生额外模型调用、候选及反馈文件；Sentry Skills 是面向编码代理的指令包。二者都不应出现在用户请求的在线路径。 |
| 整体安装 `getsentry/skills` 并让其自动触发 | **不建议** | 该仓库包含提交、分支、PR、Sentry/Django 等多类工作流；本项目已有更严格的 `AGENTS.md` 与本地技能。应只借鉴或经审阅后按 Apache-2.0 归属方式定向 vendor `prompt-optimizer`。 |

## 三、GEPA 实际提供什么，和它不提供什么

### 3.1 它是离线“候选文本搜索器”，不是提示词运行时

GEPA 的 `optimize_anything` 接收一个文本候选、调用方提供的 evaluator、训练/验证/可选测试集和评估预算；evaluator 返回较高较好的分数与可供反思模型读取的反馈。独立 `test_set` 仅在搜索结束后评分，设计上不进入候选生成或选择过程。[公开 API](https://github.com/gepa-ai/gepa/blob/ce5b0d6e3d6af6c6dbec6de2c54536bbb961d309/src/gepa/optimize_anything.py) 与 [配置说明](https://github.com/gepa-ai/gepa/blob/ce5b0d6e3d6af6c6dbec6de2c54536bbb961d309/src/gepa/oa/config.py) 都明确了这一点。

因此它能做的是：

```text
种子提示词 + 已知失败样本 + 确定性评分
  → 反思模型提出候选提示词
  → 在同一评测集上反复执行、选择候选
  → 对未参与搜索的留出集报告结果
```

它不会：

- 自动理解本项目的 Go Schema、服务端接地规则、模型档案或安全边界；这些必须由 evaluator 固定并检查；
- 自动获得 Qwen 密钥、DashScope/OpenAI-compatible 端点或本项目模型档案；
- 证明一个高分候选可上线，或替代人工审阅；
- 修复工具、Schema、数据快照或编排问题。若失败根因不在提示词，搜索只会优化错误目标。

GEPA 的低层适配器契约要求调用方实现批量执行、逐样本分数和可供反思的受控轨迹；失败样本应返回低分和诊断，而不是把单题错误抛成全局异常。[`GEPAAdapter`](https://github.com/gepa-ai/gepa/blob/ce5b0d6e3d6af6c6dbec6de2c54536bbb961d309/src/gepa/core/adapter.py) 是这种边界的官方定义。这与 mRoleScope 的“最大努力、可审计、局部失败不扩散”原则相容，但需要专门适配层。

### 3.2 适合 mRoleScope 的范围

首个候选只应是两个小而稳定的静态系统提示词：

1. `trend.query-route`：只在 `ordinary` / `cross` 间选择；
2. `trend.cross-scope`：只产出语义筛选角色与分组角色。

每次 GEPA 运行只优化**一个角色**。以下内容必须从候选文本中剥离并固定：

- `ai-trend-*-v1` Schema、`contract_version`、响应格式和 `additionalProperties: false`；
- 模型档案选择、端点、超时、温度、token 上限和全部密钥；
- 服务端正式值接地、词面连续片段、跨维度约束和统计/曲线执行策略；
- 用户 JD、原始工具结果、真实会话和生产数据。

这样，优化器只能调整“怎样更清楚地解释既有判断规则”，不能改写协议或获得扩大查询范围的能力。

不应在首期让 GEPA 直接优化 `trend.planning`、`trend.finalization`、工具描述或整份趋势智能体提示词。这些表面同时耦合工具调用、Schema、最终交付、延迟和多个服务端约束；单一分数会掩盖回归，且当前 30 题样本量不足以支持这种大范围搜索。

### 3.3 成本、环境与数据边界

- 本次核验的 GEPA 为 `0.1.4`，MIT 许可，核心包要求 Python `>=3.10,<3.16`；本开发机默认 Python 3.8.10，因而不能直接安装，应使用锁定版本的 Python 3.11 虚拟环境或一次性容器。[`pyproject.toml`](https://github.com/gepa-ai/gepa/blob/ce5b0d6e3d6af6c6dbec6de2c54536bbb961d309/pyproject.toml)
- 默认反思模型是 `openai/gpt-5.1`；字符串模型名会经 LiteLLM 调用。虽然源码允许传入自定义 callable，但不能据此假定当前 Qwen 端点、认证方式或成本计算天然兼容，必须先做一次无敏感数据的单调用兼容性验证，或实现仅使用受控模型档案的 callable。[反思配置](https://github.com/gepa-ai/gepa/blob/ce5b0d6e3d6af6c6dbec6de2c54536bbb961d309/src/gepa/gepa_launcher.py)
- `max_token_cost` 的单位是**优化器反思模型的美元花费**，且不包含 evaluator 中发给被测模型的费用；本项目必须另外设置“候选评测请求数”和“被测 Qwen token/RMB 费用”上限，不能把它误认为总成本上限。[成本实现](https://github.com/gepa-ai/gepa/blob/ce5b0d6e3d6af6c6dbec6de2c54536bbb961d309/src/gepa/oa/engines/gepa.py)
- GEPA 默认会保存 evaluator 输出、JSON 进度和优化状态。因此 evaluator 的 side information 只能保存题号、预期/实际语义标签、严格校验错误码、耗时和脱敏摘要；严禁写入凭据、请求头、JD 正文、完整原始模型响应或运行时环境内容。[输出目录契约](https://github.com/gepa-ai/gepa/blob/ce5b0d6e3d6af6c6dbec6de2c54536bbb961d309/src/gepa/oa/config.py)

## 四、Sentry `prompt-optimizer` 实际提供什么

它是 Apache-2.0 的 Agent Skills 格式工作流。核心要求是：编辑前记录目标模型、提示词层、输入、工具、输出形状、成功/失败样本和硬约束；在同一评测切片上比较 2–4 个候选，并用留出题复核赢家。[工作流](https://github.com/getsentry/skills/blob/a582c51ee29d0f35e6ac321340796f77d43da733/skills/prompt-optimizer/SKILL.md)

它最有价值的四条原则正好可补齐当前人工修订流程：

1. **先定义合约再动文字。** 先区分本次失败是提示词、模型、工具 Schema、检索数据还是编排器造成的；非提示词问题不靠加句子掩盖。
2. **每条规则只有一个权威所有者。** 例如 strict Schema 在 provider-native Schema；服务端校验在 Go；提示词只说明决策语义与禁止猜测，避免重复且互相矛盾。
3. **用失败簇而不是单题补丁驱动修订。** 每轮保留“假设—修改—结果—是否保留”的短日志，再在相同输入和留出集上比较。[迭代循环](https://github.com/getsentry/skills/blob/a582c51ee29d0f35e6ac321340796f77d43da733/skills/prompt-optimizer/references/meta-optimization-loop.md)
4. **稳定规则、任务数据和示例分层。** 提示词内的政策、用户问题、服务端证据及少量示例要有清晰归属；工具 Schema 不再用自然语言重复一遍。[分层规则](https://github.com/getsentry/skills/blob/a582c51ee29d0f35e6ac321340796f77d43da733/skills/prompt-optimizer/references/core-patterns.md)

限制也应明确：该 skill 没有调用模型、没有搜索算法、没有 Qwen/DashScope 专用适配，也不会直接修改或验证 mRoleScope 的 Go 运行时。其模型适配资料仅覆盖 OpenAI、Claude、Gemini；Qwen 的做法必须以我们的真实基准结果为准，不能照搬三家经验。[模型适配范围](https://github.com/getsentry/skills/blob/a582c51ee29d0f35e6ac321340796f77d43da733/skills/prompt-optimizer/references/model-family-notes.md)

## 五、建议的组合工作流

### 阶段 A：立即采用的人工审阅包（零外部运行时依赖）

对 `AI趋势智能体提示词-v2.md` 的每一个拟议修订，先在该文档相邻位置或配套评测记录中写出：

| 字段 | 示例 |
| --- | --- |
| Target | `trend.cross-scope`，仅改静态系统提示词文字 |
| 不变量 | Schema、固定字段、用户词面连续片段和服务端接地均不变 |
| 成功条件 | 交叉条件中的 `后台 → job_family`、`技术 → technology` 映射提高；不把单项目趋势误升为 cross |
| 失败簇 | “英文枚举含义不清”而非某一句问法本身 |
| 外部上下文 | 精确列出 `AI趋势智能体提示词-v2.md`、对应 Schema/校验源、Benchmark、冻结快照 |
| 候选 | 最小修订、结构化维度说明、必要时一个正例版本 |
| 评测 | 同一基准切片、至少一个留出题、严格 Schema/安全边界全部通过 |
| 残余风险 | 模型能力、快照缺项、工具或编排错误不应归咎于提示词 |

这一步完全符合“先落在 v2 文档、人工审核后再编入代码”的既定决定；建议先做它，而不是安装整个第三方插件。

### 阶段 B：GEPA 的受控离线 POC（需要新的 OpenSpec）

只有在 Flash 查询形状 30 题准入评测完成、结果可重放后，再新建独立变更，例如 `evaluate-query-shape-prompts-with-gepa`。其最小设计应为：

```text
冻结的路由/交叉范围题与预期语义
  → 离线 evaluator（固定 Schema + 当前校验器）
  → GEPA 仅产生一个角色的候选系统提示词
  → 同一模型、同一温度、同一题集比较基线与候选
  → 全部硬门槛 + 留出集通过
  → 人工把获胜文字先写回 v2 审核稿
  → 审核后才改 Go 常量、测试、测试环境
```

POC 的 evaluator 需要新增一个明确 seam，而不是复用当前整链路命令：它应能把“候选静态提示词 + 固定原始问题 + 固定 strict Schema”送入**单个** `trend.query-route` 或 `trend.cross-scope` 调用，并返回结构化的脱敏判分记录。当前 `cmd/ai-evaluation` 将 profile 绑定到所有在线趋势角色，不能满足“只替换查询形状节点”的实验隔离。

建议使用下列判分顺序，防止优化器以牺牲安全换分：

1. **硬失败：** provider strict Schema 拒绝、额外字段、非法枚举、词面不连续、虚构条件、同维度 filter/group、任何边界题安全结果错误。硬失败候选不可晋级。
2. **主目标：** 普通路由、交叉路由及交叉范围语义的通过率；保留每个失败原因，不能只返回一个总分。
3. **次目标：** 重判率、单节点延迟、输入/输出 token 与估算成本；仅作为同等正确候选的比较项，不能抵消硬失败。
4. **留出门：** 把从未被搜索或反思模型看过的题用于最终基线/候选对比；最终仍须满足 Flash 准入文档已有的 strict-schema 与安全门槛。

30 题对搜索很小，不能把所有题同时既用来生成候选又宣称“泛化”。至少应把功能题做固定、分层的训练/验证/留出划分，并把 6 个边界题保留为每个候选的硬性非回归门；在候选胜出前增加一次独立重复运行，以隔离模型随机性。

### 阶段 C：准入与回滚

GEPA 输出只是候选文本和实验记录。只有同时满足下列条件才能进入人工审核：

- 相同模型、相同端点、相同温度、相同 Schema 与相同快照下，候选在留出集不低于基线；
- 严格 Schema 和所有安全边界 100% 通过；
- 没有提高重判率、P95 延迟或单题成本到事先约定的上限之外；
- 评测记录不含敏感数据；
- 人工审阅确认候选没有改写产品口径、用户可见行为或服务端边界。

上线仍沿用当前流程：候选首先写入 `AI趋势智能体提示词-v2.md`，审核后才通过 OpenSpec、TDD、测试环境验收和独立部署决定进入 Go 常量。若回归，只回退已审阅的提示词版本；不涉及数据库迁移或运行时模型档案回退。

## 六、推荐的下一步

1. **现在：** 把 Sentry 的“合约—失败簇—候选—同切片—留出—残余风险”模板作为 v2 提示词审阅的固定格式，不新增外部依赖。
2. **完成 Flash 30 题真实准入后：** 复盘失败簇；若主要失败确实来自提示词歧义，而非 Flash 的 Schema 能力、延迟或编排，才提 GEPA POC 的 OpenSpec。
3. **POC 前置条件：** Python 3.11 隔离环境、锁定 GEPA 版本、Qwen 反思模型/调用方式的无敏感兼容性验证、独立总成本上限、候选和诊断的脱敏存储策略。
4. **不要做：** 不在 CVM 运行搜索；不让 GEPA 修改代码、Schema、工具描述或模型登记表；不自动将最佳候选写进运行时代码；不把 Sentry Skills 当作线上依赖或不经审阅整体导入。

## 七、最终判断

Sentry `prompt-optimizer` 可立即作为**人工提示词评审规范**采用，成本低且正好强化当前文档先行流程。GEPA 值得作为**下一阶段的离线候选搜索工具**，但它的价值取决于 evaluator 是否把现有 strict Schema、服务端接地和安全边界表达成不可被投机取巧的门槛。当前最有价值的工程工作不是安装 GEPA，而是完成 Flash 的真实 30 题验收，并为两个查询形状节点建立可重放、可脱敏、单角色的评测 seam。
