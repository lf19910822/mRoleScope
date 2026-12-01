# Proposal

## Why

测试 API 的 DEBUG 开关是启动期环境配置。当前每次开启或关闭都只能调用
`--deploy-test-api`，从而重复执行完整质量门、构建和推送同一 API 镜像；真实排障
需要一次开启和一次关闭，成本高且与配置变更的风险范围不匹配。

## What Changes

- 新增受控的测试 API DEBUG 开关操作，可从本机用一条命令启用或关闭。
- 在 CVM 上新增 root-owned helper：仅重建隔离的 `api-test` 容器，并复用当前已验证的
  immutable API digest；不得构建、推送、拉取镜像，也不得操作正式 Compose 项目。
- 开关操作原子更新唯一允许改变的 `MROLESCOPE_AI_DEBUG_ENABLED` 配置项；启用时沿用
  现有精确 Docker bridge gateway 来源计算，关闭时移除 DEBUG trusted-source 注入。
- 为操作增加健康、回环绑定、当前 digest、失败恢复和受限记录验证，并在 bootstrap、sudoers、
  本机命令、测试与运行手册中纳入该受控边界。

## Capabilities

### New Capabilities

- `test-api-debug-toggle`: 在不重新发布镜像的前提下，安全切换 loopback-only 测试 API 的
  临时 AI DEBUG 运行状态。

### Modified Capabilities

- None.

## Impact

- Affected deployment assets: `deploy/remote-development/bootstrap.sh`, a new root-owned test API
  DEBUG helper, and the test API deployment boundary checks.
- Affected local operation surface: a new explicit toggle command under `scripts/`.
- Affected documentation and tests: AI DEBUG operational guidance, helper tests, bootstrap asset tests,
  and deployment configuration checks.
- No public API, production service, database schema, image build, Docker Hub push, or formal release
  behavior changes.
