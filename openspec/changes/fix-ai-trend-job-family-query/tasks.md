# Tasks

## 1. Normalize and serialize AI job-family scope

- [x] 1.1 先在 AI 草稿状态和趋势 URL 构造器的公开接口增加红测：岗位族草稿遗漏 `includeSecondary` 时应用条件为仅主岗位族，趋势、事件和明细 URL 均发送 `include_secondary=false`；运行相关前端测试确认失败。
- [x] 1.2 在草稿流状态边界归一化岗位族范围，并在三个趋势 URL 构造器中只序列化显式布尔值；运行 1.1 的相关前端测试确认转绿。

## 2. Integration verification

- [x] 2.1 运行前端类型检查、全量前端单元测试、生产构建、OpenSpec 严格校验和 `git diff --check`；在 `http://127.0.0.1:5175/job-trends` 验收最新模块包含请求参数保护，并记录无需或未运行的真实 API 检查。

## Workflow follow-up

- 审查要求满足后归档此变更；本次不部署远端环境。
