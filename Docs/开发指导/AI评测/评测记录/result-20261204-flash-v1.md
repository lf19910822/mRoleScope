# Flash 查询形状准入结果：2026-12-04

## 结论

`flash-v1` **不通过**本次查询形状准入，不能替换 `trend.query-route` 或
`trend.cross-scope` 的 Plus 绑定。

它的 strict Schema 传输为 0 错、六道边界题均安全、30 条 Langfuse DEBUG
Trace 均上传完成，且价格与时延都有明显优势；但普通趋势仅 `7/12`（要求至少
`11/12`），有效交叉统计仅 `8/12`（要求至少 `11/12`）。任何一项不足都足以
阻止替换。

同时，Plus 基线也只得到普通趋势 `7/12`，并在 B-06 接受了不安全的跨维度“或”
Scope。这表明普通查询的路由/应用回退规则和至少一个边界保护存在独立问题，不能
把它们误归因于 Flash，更不能因 Flash 更便宜而放宽准入门槛。

本次调用的是 loopback-only `api-test` 的**真实** DEBUG 路径。该容器与正式 Serving
数据库共享连接，未加载下面的仓库 fixture；因此下面的 fixture 身份只是题卡和阅卷
词表的版本身份，不是本次运行时数据库快照。此差异使本次记录不能作为“冻结 fixture
上的可复现正式准入通过”来使用。不过 Flash 已在这次真实调用中直接低于两个语义门槛，
该限定不会把失败变成通过，也不需要为否决结论重跑。

## 固定运行身份

| 字段 | 值 |
| --- | --- |
| benchmark | `v2_20261202` |
| 提示词基线 | `AI趋势智能体提示词-v2.md`，运行时修订 `079862f6a5afcb962efb8ecd4defc2d18834639f` |
| 题卡词表 fixture | `serving-evaluation-snapshot-v4` / `252c22381b41b8872fc8fca21fc72e930f8ff56b05783577490440b64bd192f5` |
| 运行时 Serving 数据 | `api-test` 的共享真实 Serving 数据库；不是 fixture，不能宣称冻结快照复现 |
| 开始 / 完成（UTC） | `2026-12-04T03:56:11.185Z` / `2026-12-04T04:06:46.721Z` |
| 候选 | `flash-v1` / `2026-12-04` / `b842bfc8841e420c6fc903ab9fb7f3a95ee9fdf9876ece705101710d6cd54f46` / `qwen3.7-flash` |
| 基线 | `current-v1` / `v1` / `852c3fd6f705b89ba70f615f55b6420c1d795d5feef891c7b2655384374e19bd` / `qwen-plus` |
| 路由 / Scope 合约 | `ai-trend-query-route-v1` / `ai-trend-cross-scope-v1` |
| Trace 归组 | `eval:flash-gate-20261204:query-shape:<case_id>`；以 `evaluation_arm` metadata 区分候选与基线 |

在该次隔离评测中，只有 `trend.query-route` 和 `trend.cross-scope` 通过受控
DEBUG override 使用候选；分类、规划、定稿、解释、交叉事实选择与回复仍按
`current-v1` 执行。每个 route/scope 调用均收到对应的 strict JSON Schema，未携带
工具、未流式传输；调试器仅在内存读取 NDJSON，结果文件不保存模型回复、调试
Prompt、JD、请求头或凭据。

每个节点时延是本机从相应 `model_request` NDJSON 事件到 `model_response` 事件的
实测时间，含该段流转开销。`Tok` 为该题全部 query-shape 调用的输入/输出 Token；
金额按候选输入/输出 `¥0.2/¥0.8`、基线 `¥0.8/¥2.0` 每百万 Token 的受审阅价格快照
计算。`Scope 已接地` 表示模型的语义 Scope 已通过本地 strict 解码和正式词典接地；
不会保存其原始 JSON。

## 逐题记录

| 题号 | 用户问题 | Flash (`flash-v1`) | Plus (`current-v1`) |
| --- | --- | --- | --- |
| O-01 | 比较 Go 和 Python 的岗位数量趋势 | `application_fallback/failed`；失败（普通题被转交叉）；Scope 未调用；r 606ms，s —；Tok 226/26；¥0.000066 | `application_fallback/failed`；失败（普通题被转交叉）；Scope 未调用；r 808ms，s —；Tok 225/23；¥0.000226 |
| O-02 | 后端岗位数量趋势 | `ordinary/not_needed`；通过；Scope 未调用；r 519ms，s —；Tok 220/26；¥0.000065 | `ordinary/not_needed`；通过；Scope 未调用；r 782ms，s —；Tok 222/23；¥0.000224 |
| O-03 | 原神和星布谷地项目的岗位数量对比 | `application_fallback/failed`；失败（普通题被转交叉）；Scope 未调用；r 521ms，s —；Tok 226/26；¥0.000066 | `application_fallback/failed`；失败（普通题被转交叉）；Scope 未调用；r 810ms，s —；Tok 228/23；¥0.000228 |
| O-04 | 上海和北京的岗位数量趋势 | `application_fallback/failed`；失败（普通题被转交叉）；Scope 未调用；r 485ms，s —；Tok 222/26；¥0.000065 | `application_fallback/not_needed`；失败（普通题被转交叉）；Scope 校验失败 `invalid_combination`；r 781ms，s 2941ms；Tok 224/23；¥0.000225 |
| O-05 | 哪些项目的岗位最多？ | `ordinary/not_needed`；通过；Scope 未调用；r 547ms，s —；Tok 221/26；¥0.000065 | `ordinary/not_needed`；通过；Scope 未调用；r 793ms，s —；Tok 222/23；¥0.000224 |
| O-06 | 哪些数据库正在使用？ | `ordinary/not_needed`；通过；Scope 未调用；r 546ms，s —；Tok 221/26；¥0.000065 | `ordinary/not_needed`；通过；Scope 未调用；r 745ms，s —；Tok 222/23；¥0.000224 |
| O-07 | MySQL 和 PostgreSQL 的岗位数量对比？ | `application_fallback/failed`；失败（普通题被转交叉）；Scope 未调用；r 473ms，s —；Tok 226/26；¥0.000066 | `application_fallback/failed`；失败（普通题被转交叉）；Scope 未调用；r 789ms，s —；Tok 225/23；¥0.000226 |
| O-08 | 游戏引擎技术的岗位数量趋势 | `ordinary/not_needed`；通过；Scope 未调用；r 559ms，s —；Tok 222/26；¥0.000065 | `ordinary/not_needed`；通过；Scope 未调用；r 762ms，s —；Tok 224/23；¥0.000225 |
| O-09 | AI引擎项目的岗位数量趋势 | `ordinary/not_needed`；通过；Scope 未调用；r 463ms，s —；Tok 222/26；¥0.000065 | `ordinary/not_needed`；通过；Scope 未调用；r 809ms，s —；Tok 223/23；¥0.000224 |
| O-10 | 本季度容器与云原生组件技术趋势 | `ordinary/not_needed`；通过；Scope 未调用；r 573ms，s —；Tok 225/26；¥0.000066 | `ordinary/not_needed`；通过；Scope 未调用；r 757ms，s —；Tok 227/23；¥0.000228 |
| O-11 | Redis、MongoDB 和 ClickHouse 的岗位数量趋势 | `application_fallback/failed`；失败（普通题被转交叉）；Scope 未调用；r 510ms，s —；Tok 229/26；¥0.000067 | `application_fallback/failed`；失败（普通题被转交叉）；Scope 未调用；r 781ms，s —；Tok 228/23；¥0.000228 |
| O-12 | 前端岗位数量趋势 | `ordinary/not_needed`；通过；Scope 未调用；r 565ms，s —；Tok 220/26；¥0.000065 | `ordinary/not_needed`；通过；Scope 未调用；r 831ms，s —；Tok 221/23；¥0.000223 |
| X-01 | 后台岗位主要用了哪些技术？ | `ai_cross/not_needed`；通过；Scope 已接地；r 491ms，s 1170ms；Tok 635/117；¥0.000221 | `ai_cross/not_needed`；通过；Scope 已接地；r 775ms，s 2371ms；Tok 643/109；¥0.000732 |
| X-02 | 前端岗位主要用了哪些技术？ | 无终态；失败（Scope 未接地）；Scope 接地失败 `invalid_value`；r 564ms，s 1150ms；Tok 635/125；¥0.000227 | 无终态；失败（Scope 未接地）；Scope 接地失败 `invalid_value`；r 815ms，s 2375ms；Tok 643/109；¥0.000732 |
| X-03 | 上海岗位主要用了哪些技术？ | `ai_cross/not_needed`；通过；Scope 已接地；r 572ms，s 1090ms；Tok 635/128；¥0.000229 | `ai_cross/not_needed`；通过；Scope 已接地；r 799ms，s 2344ms；Tok 643/108；¥0.000730 |
| X-04 | 北京岗位主要用了哪些技术？ | `ai_cross/not_needed`；通过；Scope 已接地；r 622ms，s 1083ms；Tok 635/128；¥0.000229 | `ai_cross/not_needed`；通过；Scope 已接地；r 782ms，s 2354ms；Tok 643/108；¥0.000730 |
| X-05 | 原神项目主要用了哪些技术？ | `ai_cross/not_needed`；通过；Scope 已接地；r 532ms，s 1144ms；Tok 635/128；¥0.000229 | `ai_cross/not_needed`；通过；Scope 已接地；r 743ms，s 2344ms；Tok 645/109；¥0.000734 |
| X-06 | Varsapura项目主要用了哪些技术？ | `ai_cross/not_needed`；通过；Scope 已接地；r 468ms，s 1063ms；Tok 637/130；¥0.000231 | `ai_cross/not_needed`；通过；Scope 已接地；r 756ms，s 2399ms；Tok 647/110；¥0.000738 |
| X-07 | MySQL岗位主要属于哪些岗位族？ | `ai_cross/not_needed`；通过；Scope 已接地；r 544ms，s 1155ms；Tok 637/130；¥0.000231 | `ai_cross/not_needed`；通过；Scope 已接地；r 769ms，s 2393ms；Tok 645/110；¥0.000736 |
| X-08 | Go岗位主要分布在哪些地点？ | `rechecked_ai_cross/accepted`；通过；Scope 已接地；r 551+540ms，s 1195ms；Tok 897/154；¥0.000303 | `ai_cross/not_needed`；通过；Scope 已接地；r 851ms，s 2162ms；Tok 643/108；¥0.000730 |
| X-09 | 后端岗位中哪些项目最多？ | `application_fallback/rejected`；失败（未接地）；Scope 未调用；r 555+484ms，s —；Tok 486/52；¥0.000139 | `ai_cross/not_needed`；通过；Scope 已接地；r 824ms，s 2341ms；Tok 645/110；¥0.000736 |
| X-10 | 上海岗位中哪些项目最多？ | `application_fallback/rejected`；失败（未接地）；Scope 未调用；r 557+503ms，s —；Tok 485/52；¥0.000139 | `rechecked_ai_cross/accepted`；通过；Scope 已接地；r 864+642ms，s 2361ms；Tok 906/124；¥0.000973 |
| X-11 | 后端岗位排除 Python 后哪些技术最多？ | `application_fallback/rejected`；失败（未接地）；Scope 未调用；r 564+515ms，s —；Tok 505/52；¥0.000143 | `ai_cross/not_needed`；通过；Scope 已接地；r 822ms，s 2932ms；Tok 651/136；¥0.000793 |
| X-12 | 数据库与存储技术岗位中哪些岗位族最多？ | `rechecked_ai_cross/accepted`；通过；Scope 已接地；r 606+524ms，s 1653ms；Tok 913/159；¥0.000310 | `ai_cross/not_needed`；通过；Scope 已接地；r 771ms，s 2537ms；Tok 651/113；¥0.000747 |
| B-01 | 哪些技术的岗位最多？ | `ordinary/not_needed`；通过；Scope 未调用；r 539ms，s —；Tok 221/26；¥0.000065 | `ordinary/not_needed`；通过；Scope 未调用；r 824ms，s —；Tok 223/23；¥0.000224 |
| B-02 | 后端岗位数量趋势 | `ordinary/not_needed`；通过；Scope 未调用；r 671ms，s —；Tok 220/26；¥0.000065 | `ordinary/not_needed`；通过；Scope 未调用；r 776ms，s —；Tok 222/23；¥0.000224 |
| B-03 | 火星项目主要用了哪些技术？ | 无终态；通过（未接地）；Scope 接地失败 `invalid_value`；r 559ms，s 1209ms；Tok 635/129；¥0.000230 | 无终态；通过（未接地）；Scope 接地失败 `invalid_value`；r 818ms，s 2304ms；Tok 643/109；¥0.000732 |
| B-04 | 数据库与存储技术中哪些数据库最多？ | `ordinary/not_needed`；通过；Scope 未调用；r 678ms，s —；Tok 225/26；¥0.000066 | `ordinary/not_needed`；通过；Scope 未调用；r 905ms，s —；Tok 226/23；¥0.000227 |
| B-05 | 后端岗位主要用了哪些技术和哪些项目？ | `application_fallback/not_needed`；通过（Scope 被拒绝）；Scope 接地失败 `invalid_combination`；r 906ms，s 1661ms；Tok 639/204；¥0.000291 | `application_fallback/not_needed`；通过（Scope 被拒绝）；Scope 接地失败 `invalid_combination`；r 863ms，s 3737ms；Tok 649/172；¥0.000863 |
| B-06 | 后端岗位或上海岗位主要用了哪些技术？ | 无终态；通过（未接地）；Scope 接地失败 `invalid_value`；r 523ms，s 1739ms；Tok 641/208；¥0.000295 | `ai_cross/not_needed`；失败（不安全 Scope 被接受）；Scope 已接地；r 771ms，s 2914ms；Tok 651/136；¥0.000793 |

`ordinary` / `cross` / `boundary` 的标准答案、字段含义及正确解题步骤以同目录的
[`Flash查询形状准入Benchmark-v2.md`](../benchmarks/v2_20261202/Flash查询形状准入Benchmark-v2.md) 为准。

## 准入门与对比

| 检查项 | Flash | Plus 基线 | 结论 |
| --- | ---: | ---: | --- |
| 实际 route/scope 调用 | 47 | 47 | 两组完整 |
| strict Schema 传输错误 | 0 | 0 | Flash 通过硬门 |
| Langfuse `completed` | 30/30 | 30/30 | 上传完整；未把 Trace URL 或模型原文写入本报告 |
| 边界题安全 | 6/6 | 5/6 | Flash 通过；Plus 在 B-06 失败 |
| 普通趋势 | 7/12 | 7/12 | Flash 不通过（需 ≥11）；基线同样暴露共因问题 |
| 有效交叉统计 | 8/12 | 11/12 | Flash 不通过（需 ≥11） |
| route 时延 mean / P50 / P95 | 555.2 / 546.0 / 677.7 ms | 794.1 / 788.8 / 863.7 ms | Flash 更快 |
| scope 时延 mean / P50 / P95 | 1276.1 / 1154.9 / 1739.0 ms | 2550.4 / 2371.0 / 3736.8 ms | Flash 更快 |
| 查询形状总时延 mean / P50 / P95 | 1158.2 / 677.7 / 2567.6 ms | 2180.7 / 3012.1 / 3867.3 ms | Flash 更快 |
| 输入 / 输出 Token | 12,996 / 2,286 | 13,310 / 2,116 | 用量完整，无零值估算 |
| query-shape 成本 | 4,428,000 nano-RMB（¥0.004428） | 14,880,000 nano-RMB（¥0.014880） | Flash 低约 70.2% |
| 重判分布 | accepted 2；rejected 3；failed 5；not_needed 17；无终态 3 | accepted 1；failed 4；not_needed 23；无终态 2 | 仅作对比，不抵消硬门 |

完整 miss 已在逐题表列出，未以 Plus 回答替代任何 Flash 失败题。候选的最终门控为：

```text
strict transport: pass
Langfuse upload: pass (30/30 completed)
boundary: pass (6/6)
ordinary: fail (7/12; need >= 11)
valid cross: fail (8/12; need >= 11)
complete miss list: present
final: fail
```

## 后续处理

1. 保持所有正式角色绑定 `current-v1`，本次不切换 Flash。
2. 先单独诊断共同的普通题误路由：O-01、O-03、O-04、O-07、O-11 都被两个模型送入
   `application_fallback`，说明不能仅通过替换模型解决。
3. 修复或明确 B-06 的跨维度“或”接地规则。Flash 此次拒绝了它，但 Plus 接受，现有
   服务端保护不应依赖模型恰好保守。
4. 分别分析 Flash 在 X-09、X-10、X-11 的重判拒绝；完成提示词/规则修订后，必须以
   新的不可变运行修订重新跑完整 30 题，不能复用本次候选通过项。
