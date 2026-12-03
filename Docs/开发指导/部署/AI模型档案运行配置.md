# AI 模型档案运行配置

## 目的

`MROLESCOPE_AI_MODEL_REGISTRY_JSON` 是 AI 模型身份的唯一运行时来源。它由
CVM 的 root 管理运行时环境文件提供；它不是用户请求字段、数据库配置，也不
包含 API Key、供应商 URL、请求头或提示词。

服务进程启动时读取一次。修改档案或角色绑定后，先完成预检，再以相同镜像重建
受影响服务；不会热更新正在处理的请求。

## 文档格式

可审阅的非敏感示例在
[`deploy/remote-development/ai-model-registry.example.json`](../../../deploy/remote-development/ai-model-registry.example.json)。
示例中的模型和价格仅用于格式验证，运行时值必须经过单独的模型评测与成本核验。

文档必须包含：

- 顶层 `version: "v1"`；
- 每个档案的 `id`、不可变 `version`、`provider`、`model`、能力、Token 上限与计价快照；
- 九个固定绑定：八个趋势角色和 `jd-analysis`。

`trend.planning` 必须声明工具调用；结构化回合必须声明严格 Schema；流式回复
必须声明流式文本；JD 分析还必须声明非流式文本和用量回传。角色可以共用档案。

## 受控更新与回滚

1. 在 root 所有、模式 `0600` 的运行时环境文件中，以单行 JSON 设置
   `MROLESCOPE_AI_MODEL_REGISTRY_JSON`。不要把该文件、实际 API Key 或 URL 提交到仓库。
2. 在已检出的受控源码上运行：

   ```bash
   go run ./cmd/ai-model-profile-preflight -file deploy/remote-development/ai-model-registry.example.json
   ```

   实际发布时，部署助手以同一环境变量运行该预检；失败时只报告“配置无效”，
   不回显原始 JSON。
3. 用 `docker compose config --quiet` 检查 Compose 渲染，再重建 API、相关 Worker
   或评测服务。无效档案会在构造 Provider 前失败。
4. 回滚时恢复上一份已审阅的 registry 文档并重建受影响服务。已经创建的 JD
   候选保留其档案 ID、版本和摘要；不删除数据库列、不回写历史记录。

## 角色边界

- API 仅使用 `trend.*` 绑定。普通 HTTP 请求、查询参数和持久化用户状态不能改绑。
- Worker 仅使用 `jd-analysis` 绑定。Worker 固定操作不接受模型名或档案 ID 参数。
- 真实评测必须以受控 `-profile` 选择一个 registry 中的档案；fixture 评测不需要档案。
- DEBUG 仅可为 query-route 与 cross-scope 指定已批准且兼容的档案 ID，不能传原始模型名。

## JD 受控 Worker：选择、执行与回滚

JD Worker 只解析 registry 的 `jd-analysis` 绑定。`analyze-ai`、复核和输出审计均不接受
模型名、档案 ID、配置 ID、价格、提示词或 SQL 参数；因此一次 Worker 生命周期内使用的档案
只能来自启动时读到的根管理文档。每个新候选会冻结档案 ID、版本、摘要、请求上限和计价摘要，
后续预算、扩展、复核和发布只读取该候选的冻结值。

根管理的 CVM 助手 `mrolescope-ai-analysis` 允许下列固定操作：

| 操作 | Worker 固定子命令 | 作用 |
| --- | --- | --- |
| `prepare-trial` | `analyze-ai prepare-trial` | 用当前 `jd-analysis` 档案创建或复用试跑候选，不外呼模型。 |
| `run-trial` | `analyze-ai run-trial` | 只运行该档案已冻结的候选，发送前保留预算。 |
| `prepare-output-audit-diagnostic` | `analyze-ai prepare-output-audit-diagnostic` | 用同一档案创建独立的诊断候选，不外呼模型。 |
| `run-output-audit-diagnostic` | `analyze-ai run-output-audit-diagnostic` | 只执行该诊断候选。 |
| `expand` / `publish` / `status` | 同名 `analyze-ai` 子命令 | 只针对当前档案可解析到的冻结候选读取或推进机械生命周期。 |
| `review-ai` / `audit-ai` | 无参数 | 在受控终端中复核当前档案冻结候选；不允许模型选择参数。 |

切换或回滚步骤：

1. 将 `jd-analysis` 绑定改为已审阅的档案（回滚则恢复上一份已审阅的文档），并保留旧档案的
   原始 ID、版本和价格快照。
2. 先运行模型档案预检；预检失败时不启动 Worker，也不会建立外呼。
3. 以同一镜像重建相关 Worker 服务。新绑定会形成新的候选；不能复用或改写旧候选。
4. 若新的候选没有通过受控验收，只恢复上一份 registry 并重建 Worker；不要直接 SQL 修改
   候选、预算、复核或发布记录。旧候选与历史 Plus/Flash 审计行仍保持只读可查。

## 受控评测

离线 fixture 评测不需要模型档案，也不得读取 Provider 凭据。真实 Provider 评测必须通过
受控 `-profile <档案 ID>` 选择 registry 内的已批准档案；它不能接受原始模型 ID、Provider
URL 或任意请求参数。Compose 的真实评测服务从
`MROLESCOPE_AI_EVALUATION_PROFILE` 传入该 ID，并与 registry 文档一同预检。

真实评测会把档案 ID、版本、摘要和实际 Provider 模型 ID 写入有界 version、run 与 trace
工件。缺失、不存在或能力不足的档案会在任何 Provider 请求之前失败；契约失败只归属于本次
选择的档案，不会回退或重试另一档案。

## 固定模型文本审计白名单

提交前使用以下命令确认没有重新引入实时模型分支：

```bash
rg -n "qwen-plus|qwen-flash|qwen3\.7-flash|QwenPlus|QwenFlash|AIPlus" \
  internal cmd migrations deploy scripts --glob '!**/*_test.go'
```

该搜索仅允许以下历史或静态说明结果：

| 路径 | 保留原因 |
| --- | --- |
| `internal/jdanalysis/ai_review.go` | 只读历史 Plus/Flash 对照报告；新 Worker 生命周期使用 `ReadAITrialReportForProfile`。 |
| `migrations/000010_*`、`000013_*` | 已发布历史 schema 的原始定义，不能改写。 |
| `migrations/000042_*.down.sql` | 仅在确认没有新档案快照时恢复旧 schema 的可逆迁移定义。 |
| `deploy/remote-development/ai-model-registry.example.json` | 非敏感格式示例，供预检使用，不是运行时选择器。 |
| `scripts/test-check-remote-development-ai-analysis.sh` | 回归测试的否定样本，用于断言不会重新出现固定执行路径。 |

任何新的在线、Worker、评测、迁移升级或部署执行路径命中此搜索都必须被移除，改为解析
受控 registry 的角色绑定；测试夹具中的固定历史值不属于运行时选择机制。
