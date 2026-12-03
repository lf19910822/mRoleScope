# 问题描述
目前我们有了AI，可以凭借AI进行AI作图，以及以后拟定会有更多的AI应用。
但是我们目前没有一个完善的评测体系，benchmark。无法回答一下问题：
1. 我们的某次更新/修改是否有效
2. 不同模型之间差异如何
3. 我们对系统的优化无法量化，无法说明：某某指标提高了百分之几。

如果没有一套评测体系，目前只能算作DEMO。且后续的AI功能优化/扩展/测试都十分困难。

因此，我们需要一个评测体系。

# 开发要点
1. 仔细阅读 Docs/开发指导/AI作图_01/第十二章 智能体性能评估.md 中的相关评测体系，调研其评测方案/指标。重点关注BFCL
2. 首期拟定benchmark 30题。且benchmark要先生成供人员审阅的md文档，人员审阅通过后再编入代码。文件生成在Docs/开发指导/AI评测。
3. 每次评测需要审计，比如对失败的题目，要还原处理，思考过程，帮助后期调优者理解错误原因/trace过程。
4. 注意评估成本。不过30道题应该成本不会太大。

# 真实模型评测入口

Benchmark 默认使用离线 fixture，不会调用模型。需要进行真实评测时必须显式指定 Qwen provider：

```sh
go run ./cmd/ai-evaluation \
  -provider qwen \
  -suite trend \
  -cases Docs/开发指导/AI评测/benchmarks/v1/AI趋势智能体Benchmark-v1.md

go run ./cmd/ai-evaluation \
  -provider qwen \
  -suite agent \
  -cases Docs/开发指导/AI评测/benchmarks/v1/AI趋势智能体AgentBenchmark-v1.md
```

运行前由操作者在进程环境中配置 `MROLESCOPE_QWEN_API_KEY` 和 `MROLESCOPE_QWEN_WORKSPACE_ID`。程序只读取它们，不把值写入命令参数、日志、trace 或 report；缺少配置时会在发送请求前失败。

真实评测的模型调用使用 Qwen，工具和曲线数据仍来自评测固定快照。每道题运行三次，报告记录真实工具次数、输入/输出 token、首事件延迟、总耗时和按评测费率估算的成本。两套题分开统计，不写入生产 Serving、用户看板或日常审计。

默认评测快照为 `internal/aitrend/evaluation/testdata/serving-snapshot-v4.json`。该快照包含超过 8 个项目、超过 8 个数据库候选以及零岗位数据库候选，用于实际覆盖曲线容量、跨批次摘要和零值排序边界；它是冻结的评测数据，不代表生产历史数据覆盖率。

## Langfuse 受控评测导出

评测导出默认关闭。远程评测服务从 CVM 的 root-owned
`/etc/mrolescope/secrets/remote-development.env` 读取以下运行时变量；变量值
不得写入命令行、仓库、评测报告或聊天：

```text
MROLESCOPE_LANGFUSE_EVALUATION_ENABLED=true
MROLESCOPE_LANGFUSE_BASE_URL=https://jp.cloud.langfuse.com
MROLESCOPE_LANGFUSE_PROJECT_ID=<Langfuse project ID>
MROLESCOPE_LANGFUSE_PUBLIC_KEY=<Langfuse public key>
MROLESCOPE_LANGFUSE_SECRET_KEY=<Langfuse secret key>
```

只有开关为 `true` 且四项 Langfuse 配置齐全时，Trend/Agent 评测容器才会
尝试上传 Trace。缺少任一项时不会以不完整配置发送请求；本地评测报告仍由
评测程序独立处理。部署后应先做只读 presence 检查并确认开关状态，再决定
是否启动评测。本变更的部署步骤到这里为止，不会自动执行 `run-trend`。

评测 Trace 按题目归入 Session：

```text
eval:<run_id>:<suite>:<case_id>
```

同一道题的三次 repetition 和 retry 共享 Session，可在 Langfuse 的 Sessions
页面按 `evaluation_run_id`、`evaluation_suite`、`evaluation_case_id`、
`evaluation_repetition` 和 `evaluation_retry` metadata 筛选；不同题目或不同
run 使用不同 Session。评测完成后，使用 Langfuse Japan Cloud 项目页面查看
对应 Session，而不是从公开网页端进入评测入口。


# 独立服务类别节点

目前我们的模型有两种服务类别： guidance, trend。区分这两种类别的方法硬编码在提示词中，和上下文，职责混合在一起。
能否独立抽出一个节点专门负责判断服务类别？该节点的输入是用户输入，输出是一张TAG列表。比如{guidance} 或者 {guidance, trend} 之类的。
后续可以根据该节点结构化的输出TAG来修改工作流或拼接提示词。比如 仅[guidance]才添加独立的 样例问题 提示词，让模型为用户提供三个样板问题。如果是其他TAG，完全不让模型看到样例问题提示词。
未来可能会提供其他的服务类别，届时可以扩充这个类别判断节点，再结构化输出新的TAG或TAG组合。

这个节点本身的提示词也应该：
1. 包含角色，职责
2. 对每个TAG作解释并给出样例。比如guidance是什么意思，某种情况下应该选择他
3. 说明不同TAG有时可以同时存在，但同一个TAG只能输出一次。
