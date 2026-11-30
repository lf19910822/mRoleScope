# Spec Delta

## Purpose

确保 AI 生成的岗位族曲线在范围字段缺失时仍能安全应用，并向趋势服务发送可识别的查询参数。

## ADDED Requirements

### Requirement: AI job-family drafts have an explicit scope

系统 SHALL 在接收 AI 趋势草稿后，为每条岗位族曲线保留明确的岗位族范围；缺失或无效范围 MUST 视为仅主岗位族。

#### Scenario: A streamed job-family draft omits the scope

- **WHEN** 流式草稿包含岗位族条件但未提供 `includeSecondary`
- **THEN** 用户应用该曲线时其范围为仅主岗位族

### Requirement: Job-family requests serialize a boolean scope

系统 SHALL 在趋势、趋势事件和趋势明细请求中为岗位族条件发送 `include_secondary=true` 或 `include_secondary=false`，不得发送其他字符串值。

#### Scenario: Applying a defaulted job-family draft

- **WHEN** 用户应用范围缺失的岗位族草稿并请求本季度趋势
- **THEN** 请求 URL 包含 `include_secondary=false`，且 Serving API 不因该参数返回 `invalid_query`
