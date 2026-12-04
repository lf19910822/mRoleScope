# 交叉展示分配与安全降级验收记录（2026-12-04）

## 范围

- API：隔离、仅 CVM 回环可达的 test API；修订 `08d341c`。
- 正式 API：未替换，验收结束时仍为修订 `a1247b8`。
- DEBUG：只在测试 API 上受控开启；验收后已关闭，端点复核返回 `404`。
- 审计：每个真实验收运行均确认 Langfuse 上传状态为 `completed`。

本记录只保留有界终态、维度、来源和数量；不保存问题原文、原始模型输出、提示词、JD、请求头、凭据或 Trace 标识。

## 脱敏结果

| 场景 | 路由/终态 | 脱敏交付事实 | 结论 |
| --- | --- | --- | --- |
| B-05：一个范围、两个分组 | `ai_cross` → `success` | 已执行交叉统计；分组为 `technology`、`project`；草稿为 1 条 `job_family/direct_condition`、4 条 `technology/verified_ranking`、3 条 `project/verified_ranking` | 通过：两个明确分组均交付，曲线总数 8。 |
| B-06：跨维度并集 | `ai_cross` → `partial` | 限制为 `unsupported_union`；未执行交叉统计；无统计分组；草稿为 1 条 `job_family/direct_condition` 与 1 条 `location/direct_condition` | 通过：没有把并集改写为交集或排名。 |
| B-03：未知正向条件 | Scope 接地失败 → `failure` | 接地错误为 `invalid_value`；未产生交叉统计、全局排名或草稿后备 | 通过：未知条件未被删除、替换或放宽。 |
| 展示分配提供方故障 | 展示分配 HTTP `404` → `success` | 已执行交叉统计；草稿仍为 1 条直接条件、4 条技术排名、3 条项目排名 | 通过：服务端确定性分配后备保留直接条件及每个明确分组，并将总数限制为 8。 |

## 收尾核对

- 测试 API 健康和就绪检查通过。
- 测试专用的不可用展示分配档案已删除；`trend.cross-presentation` 已恢复为与 `trend.cross-scope` 相同的正式档案绑定。
- 未执行正式发布、迁移、Worker、PostgreSQL 或 Web Edge 的重建。
