# Tasks

## 1. 查询形状合约与安全验证

- [x] 1.1 为普通/交叉查询形状、包含/排除条件角色、路由终态和一次性重判状态编写失败用例，并实现版本化的严格解码、枚举/数量限制、原始用户片段归属、子问题内排序绑定和危险字段拒绝；验证 `go test ./internal/aitrend -run 'Test.*QueryShape|Test.*Cross.*Scope'` 通过。
- [x] 1.2 将现有跨维范围证据重构为可供验证器和回退共用的高置信、完整应用计划候选，并覆盖“后台岗位主要用了哪些技术”“后台岗位常用什么技术”、普通 C++ 趋势、含排除和不同排序的多个有序子问题、歧义/未解析条件不扩展为全局查询；验证相应 `cross_scope_test.go` 与 `cross_application` 测试通过。
- [x] 1.3 保持 `cross_statistics` 为应用专用能力，补充回归测试证明查询形状不能携带 SQL、执行参数、JD/岗位标识或绕过正式快照直接读取 Serving；验证 `go test ./internal/aitrend -run 'Test.*(QueryShape|Cross).*Reject|TestOrchestratorRejectsModelCrossStatisticsBeforeHandler'` 通过。

## 2. 无工具的 Qwen 查询形状回合

- [x] 2.1 定义可选的 `QueryShapeProvider` 及带用量的扩展接口，并为 Qwen 适配器实现初判和一次重判的紧凑提示词、strict JSON Schema、输出解码与安全错误映射；验证 provider/contract 单元测试覆盖有效、空、无效及超时响应。
- [x] 2.2 为 Qwen HTTP 适配器添加请求级测试，断言查询形状初判和重判均包含 strict schema、没有 `tools`，且重判仅含服务器生成的用户片段/筛选或分组角色；验证 `go test ./internal/aitrend -run 'TestQwen.*QueryShape|TestQwen.*Planning.*Final'` 通过。
- [x] 2.3 为确定性规则已命中和未命中的趋势请求补充契约测试，确认两者都先执行一次 `QueryShapeProvider`；同时验证缺少该能力的生产趋势 Provider 安全地配置失败而不能绕过 AI 查询形状阶段；验证 `go test ./internal/aitrend -run 'Test.*QueryShape.*(Required|Deterministic|Compatibility)'` 通过。
- [ ] 2.4 为查询形状 Qwen HTTP 请求先补充回归用例：初判/重判固定使用当前获授权的 `qwen-plus` JSON Object、无 `tools` 且省略 `max_tokens`；保持工具规划和最终交付的既有 `qwen-plus` 配置不变。以失败用例实现兼容 profile，并只归一化 ordinary 的单个 in-query include 条件及 cross 的 `count` 别名，再执行本地严格验证；补充 Runner 用例证明不完整/不可用的查询形状只在没有完整交叉证据时安全回到普通工具规划；在受控 DEBUG 中验收普通 C++ 和后台技术交叉请求均不再被查询形状失败阻断。

## 3. Runner 路由、纠正和交付

- [x] 3.1 在 `trend` 分类后、普通工具规划前接入单次快照读取和查询形状决策，将验证后的 AI 交叉形状转换为既有应用侧交叉计划；验证 Runner 测试证明规则未命中的自然表达不再调用全局 `rank_trend_values`，而执行应用侧当前统计。
- [x] 3.2 实现高置信分歧的唯一一次证据重判及终止规则，覆盖第二次普通、无效、Provider 失败和超时都不再重试，并在完整安全计划存在时由应用接管；验证 Runner 测试断言每种路径的模型调用次数、路由终态和无全局替代结果。
- [x] 3.3 将应用侧交叉统计与独立单维曲线保留为两个交付阶段，确保文字明确标注当前有效岗位口径、排名前八可形成独立草稿、说明非历史交集，并保持草稿可编辑且待用户确认；草稿失败时仍发送已验证统计；验证 `go test ./internal/aitrend -run 'Test.*Cross.*(Draft|Curve|Partial|Delivery)'` 通过。
- [x] 3.4 为多子问题路由保持用户顺序，并验证每项筛选（含排除）、分组、metric、order、limit 都不会泄漏到其他子问题；同时验证不完整高置信范围不会臆造交叉/全局结果；验证新增集成测试覆盖有序结果及安全 inability/partial 行为。

## 4. 有界审计与 DEBUG 可诊断性

- [x] 4.1 新增向后兼容的审计 migration（up/down）、`AuditRecord` 字段和持久化映射，仅保存受限的路由/重判枚举；验证 migration 合约测试断言允许值、默认/兼容行为及不存在原文、提示词、模型回答、JD、SQL 或凭据字段。
- [x] 4.2 为查询形状的初判、验证、重判和终态加入有界 DEBUG 事件，且不作为用户可见工具步骤或 Serving 工具计数；验证 DEBUG 测试断言顺序、单次重判、枚举元数据和敏感字段防泄露。
- [x] 4.3 为普通、AI 交叉、重判后 AI 交叉和应用接管四种终态补充审计持久化/校验测试；验证 `go test ./internal/aitrend -run 'Test.*(Audit|Debug|QueryShape)'` 通过。

## 5. 端到端验收与质量门

- [x] 5.1 建立 Runner 端到端回归用例：对“后台岗位主要用了哪些技术？”和“后台岗位常用什么技术”分别断言岗位族=backend 过滤、技术关键词分组、当前有效岗位口径文本与最多八条独立技术曲线；断言这些曲线仍是可编辑待确认草稿且不会自动应用；对“C++ 的岗位数量趋势”断言仍是普通单维趋势；验证 `go test ./internal/aitrend` 通过。
- [x] 5.2 在受控 DEBUG 模式对上述两类请求和一次模拟重判超时执行真实验收，保存仅含允许诊断信息的审计证据，并核对没有模型工具调用 `cross_statistics`、没有全局排名替代 scoped 回答；验证结果写入变更验证记录或现有 DEBUG 审计位置。
- [x] 5.3 运行格式化、完整后端测试、迁移契约检查与差异检查；验证 `gofmt -w $(find cmd internal -name '*.go' -type f)`、`go test ./cmd/... ./internal/...`、`git diff --check` 和 `openspec validate add-ai-cross-query-shape-routing --strict` 均通过。

## Workflow follow-up

- 经实现、评审和用户明确的发布授权后，按照仓库自主镜像发布运行手册部署；发布不属于本次 OpenSpec 规划工件。
- 在实现与验收完成后，使用 OpenSpec 验证并按仓库流程归档本变更。
