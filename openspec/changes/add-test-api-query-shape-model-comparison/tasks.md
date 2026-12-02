# Tasks

## 1. Closed DEBUG comparison selector

- [x] 1.1 先在 HTTP DEBUG 边界编写失败用例，覆盖缺省 Plus、显式 Flash、未知模型在调用 Runner 前以 `invalid_request` 拒绝，并实现只在已授权 DEBUG 请求上传递的固定白名单选择；验证 `go test ./internal/httpserver -run 'TestAITrendDebug.*QueryShape.*Model'` 通过。
- [x] 1.2 为请求级上下文选择编写失败用例，覆盖普通请求不可改变模型、初判与一次重判同用候选模型、分类/工具规划/最终交付仍为 Plus，并实现无可变 Provider 状态的选择；验证 `go test ./internal/aitrend -run 'TestQwen.*QueryShape.*Model|TestQwen.*Planning.*Final'` 通过。
- [x] 1.3 先为 Flash 编写失败用例，断言查询形状初判与唯一重判使用同一严格 JSON Schema、无 `tools`、无 `max_tokens`，而 Plus 仍使用 JSON Object；实现版本化的查询形状 Schema 并保持两臂均经本地严格验证；验证 `go test ./internal/aitrend -run 'TestQwen.*QueryShape.*(Model|Schema)'` 通过。

## 2. 有界对比诊断

- [x] 2.1 为查询形状 DEBUG 生命周期增加安全模型标识和输入/输出用量，并编写脱敏/顺序回归用例，确认仅允许模型名、状态、用量、路由和纠偏枚举进入对比证据；验证 `go test ./internal/aitrend -run 'Test.*QueryShape.*Debug|Test.*Debug.*Model'` 通过。
- [x] 2.2 更新受控 DEBUG 验证说明，定义普通、确认交叉和纠偏三类固定问题的 Plus/Flash 对照表，且不记录问题原文、提示词、模型正文、JD、SQL、正式值或凭据；验证 `openspec validate add-test-api-query-shape-model-comparison --strict` 通过。

## 3. 测试 API 真实验收

- [x] 3.1 运行格式化、受影响 Go 测试、完整后端测试、`git diff --check` 与严格 OpenSpec 校验；验证失败项修复后均通过。
- [ ] 3.2 经受控 `--deploy-test-api` 部署后，启用 DEBUG，使用两种允许模型各运行固定比较集一次，只保存模型、结构化请求属性、HTTP 状态、用量、路由、纠偏和耗时；确认测试 API 健康、正式服务未变，随后关闭 DEBUG，并将结果写入 `verification.md`。

## Workflow follow-up

- 在实现、评审和用户确认对比结论后，按仓库流程归档本变更。
