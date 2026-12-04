# Tasks

## 1. 展示分配合约、模型角色与提示词

- [x] 1.1 为 `ai-trend-cross-presentation-v1` 编写红测，覆盖严格 JSON 解码、未知来源、越界配额、遗漏仍有候选的明确分组、有界理由和确定性后备触发条件；以 `go test ./internal/aitrend -run CrossPresentation` 验证红测。
- [x] 1.2 在 `internal/aimodel`、趋势模型注册校验和 Qwen provider 中新增 `trend.cross-presentation` 角色、strict-schema/non-streaming 能力要求、请求/响应使用量与非秘密档案身份审计；以 registry、provider strict-response 和缺失绑定 fail-closed 测试验证。
- [x] 1.3 在 `Docs/开发指导/AI评测/提示词库/AI趋势智能体提示词-v2.md` 编写展示分配回合的人工审阅源，明确它只能分配服务端来源数量、不能选择值或改变统计事实；同步运行时 Prompt/Schema 与一致性测试，并运行 `go generate ./internal/aitrend` 及相关 `go test`。

## 2. 同范围多分组交叉统计

- [x] 2.1 先为“后端岗位主要用了哪些技术和哪些项目”添加红测，证明相同筛选范围可验证地对应两个不同 `group_by`，且重复、缺失、未确认或偷换筛选的 Scope 会被拒绝；以 `go test ./internal/aitrend -run 'CrossScope|QueryRoute'` 验证。
- [x] 2.2 扩展正式范围证据、Scope 应用和交叉计划校验，使一个 clause 保留有序去重的多个分组请求，并让每个分组继承同一正式筛选/排除条件；验证两个统计查询均使用后端范围，不能静默退化为单一项目或技术分组。
- [x] 2.3 扩展交叉统计执行与文本交付，以分别展示所有已验证分组的排名、局部失败限制和相同范围口径；用 fixture 测试一个分组成功、另一个失败时不把部分结果称为完整回答。

## 3. 已验证候选的曲线展示分配

- [x] 3.1 实现由直接条件和已验证排名组成的 `PresentationSource`/候选计划，确保具体曲线始终来自服务端正式值与排名顺序；以单元测试验证全局最多 8 条、直接条件保留、每个明确分组至少一条和没有未验证值泄漏。
- [x] 3.2 接入展示分配 AI 回合，仅在多来源候选超过容量时调用；对有效配额构建 `Draft`，对超时、契约错误或非法配额使用“直接条件优先、每组至少一条、按原话顺序轮转”的确定性分配，并以 runner 测试验证不会超限或改变统计。
- [x] 3.3 将经验证的分配理由写入用户可见的草稿说明/交付文本，并让无模型的简单或确定性回退使用中性容量说明；验证不暴露模型、Schema、档案或内部错误，且现有前端可消费既有 partial draft 事件而无需伪造数据。

## 4. 通用交叉失败的安全部分草稿

- [x] 4.1 为 SafeFallbackPlan 添加红测，覆盖不支持的跨维度并集、统计读取失败、局部成功、未知项目、仅排除条件、无可读曲线和用户取消；以 `go test ./internal/aitrend -run 'Cross.*Fallback|Union'` 验证。
- [x] 4.2 在所有可恢复的交叉计划、统计和草稿失败路径中使用 SafeFallbackPlan，生成 `DraftPartial` 与限制说明；验证 B-06 只交付后端和上海独立曲线、不执行并集统计、不生成技术排名，且最终为部分结果。
- [x] 4.3 保留取消、无正式快照、冲突/未知范围和单维度曲线读取失败的停止边界；通过 runner 测试验证这些情形不会继续执行回退、生成全局曲线或把不可计算数量写成零。

## 5. 全流 DEBUG 与 Benchmark 阅卷

- [x] 5.1 为 DEBUG/审计增加脱敏交付终态摘要，记录最终流状态、限制类别、统计分组摘要和 Draft 曲线维度/来源数量；以序列化测试验证不含模型 JSON、Prompt、JD、请求头、凭据或 Trace 标识。
- [x] 5.2 更新 `v3_20261204` benchmark 说明、答题卡和受控评测汇总，使 B-05 按双分组完整/受限交付判定，使 B-06 按最终限制说明、独立曲线和 `StreamDone` 判定；验证中间 `ai_cross` 不能单独作为成功或失败。
- [x] 5.3 为候选/基线真实评测记录目录指纹前后核验、模型档案身份、完整终态和脱敏摘要；以测试模拟目录变化和缺失终态，确认它们不能产生准入通过结论。

## 6. 集成验收与交付

- [x] 6.1 运行 `gofmt`、`go test ./...`、`make test`、`go build ./cmd/api`、`make deploy-config-check` 和 `git diff --check`，并如实记录任何因缺少本地测试数据库而跳过的集成测试。
- [x] 6.2 运行 `openspec validate add-cross-presentation-fallback --strict`，核对 proposal、design、三份 capability spec 与任务清单一致。
- [x] 6.3 在隔离 test API 部署后启用受控 DEBUG，真实验证 B-05 多分组、B-06 独立曲线降级、未知条件和展示分配失败后备；确认 Langfuse 上传完成、正式服务未变更，随后关闭 DEBUG 并记录脱敏结果。

## Workflow follow-up

- 完成实现、测试、测试环境验收与审阅后，使用 OpenSpec archive 流程归档本变更。
