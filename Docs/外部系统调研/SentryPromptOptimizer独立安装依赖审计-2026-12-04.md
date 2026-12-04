# Sentry `prompt-optimizer` 独立安装依赖审计

**审计日期：** 2026-12-04
**上游固定提交：** [`a582c51ee29d0f35e6ac321340796f77d43da733`](https://github.com/getsentry/skills/tree/a582c51ee29d0f35e6ac321340796f77d43da733)
**结论：** 不建议把“可单独复制”误称为“完整继承上游规范”。该 skill 的**核心执行资料可独立安装**，但上游仓库级作者规范、`skill-writer` 参考资料和 Qwen 适配知识不会随之带入。推荐采用“固定版本的上游 skill + mRoleScope 本地包装约束”的方式，而不是直接把上游流程当作项目规范。

## 1. 被核验的文件与复制边界

Codex 的安装器以选中的 skill 目录为根递归复制；它会检查该目录有 `SKILL.md`，然后使用 `copytree` 复制整个目录树，而不会复制仓库根目录或兄弟 skill。[安装器实现](</root/.codex/skills/.system/skill-installer/scripts/install-skill-from-github.py:169>)

| 上游文件 | 是否会随 `skills/prompt-optimizer` 一起复制 | 用途与结论 |
| --- | --- | --- |
| [`SKILL.md`](https://github.com/getsentry/skills/blob/a582c51ee29d0f35e6ac321340796f77d43da733/skills/prompt-optimizer/SKILL.md) | 是 | 运行时路由：合约、外部上下文、评测、候选比较、留出题与交付包。 |
| [`SPEC.md`](https://github.com/getsentry/skills/blob/a582c51ee29d0f35e6ac321340796f77d43da733/skills/prompt-optimizer/SPEC.md) | 是 | 维护范围、评测、限制与证据模型。 |
| [`SOURCES.md`](https://github.com/getsentry/skills/blob/a582c51ee29d0f35e6ac321340796f77d43da733/skills/prompt-optimizer/SOURCES.md) | 是 | 来源、采纳决策和缺口的溯源记录。注意文件名为大写。 |
| `references/core-patterns.md`、`meta-optimization-loop.md`、`model-family-notes.md`、`transformed-examples.md` | 是 | `SKILL.md` 直接按任务类型路由这些文件；它们是独立使用时的必要操作资料。 |
| [`AGENTS.md`](https://github.com/getsentry/skills/blob/a582c51ee29d0f35e6ac321340796f77d43da733/AGENTS.md)、[`README.md`](https://github.com/getsentry/skills/blob/a582c51ee29d0f35e6ac321340796f77d43da733/README.md)、[`CONTRIBUTING.md`](https://github.com/getsentry/skills/blob/a582c51ee29d0f35e6ac321340796f77d43da733/CONTRIBUTING.md) | 否 | Sentry 仓库的 skill 编写、注册、插件与 PR 规则；不是执行 prompt 优化的直接依赖。 |
| [`skills/skill-writer/SKILL.md`](https://github.com/getsentry/skills/blob/a582c51ee29d0f35e6ac321340796f77d43da733/skills/skill-writer/SKILL.md) 及其 `references/` | 否 | `SOURCES.md` 将它们记录为上游来源；它们用于解释该 skill 如何被编写，不是其日常执行时必须调用的文件。 |
| [`example-workflow-process-skill.md`](https://github.com/getsentry/skills/blob/a582c51ee29d0f35e6ac321340796f77d43da733/skills/skill-writer/references/example-workflow-process-skill.md) | 否 | `SOURCES.md` 中的案例来源；不影响 `prompt-optimizer` 的实际执行。 |

因此，单独安装后以下路径可读且足以运行其明示的步骤：

```text
~/.codex/skills/prompt-optimizer/
  SKILL.md
  SPEC.md
  SOURCES.md
  references/
```

但 `SOURCES.md` 内的上游相对路径只是**溯源记录**，不能在独立目录内解析为本地文件。它们不应被误解为已自动继承的指令。

## 2. 与 mRoleScope 的兼容性

### 可直接采纳的部分

- 先捕获目标、输出合约、失败样本、非目标与硬约束，再修改文字。
- 在同一题集比较少量候选，并以留出题防止“只记住本轮失败题”。
- 让每条规则只有一个权威所有者：provider-native strict Schema、服务端校验和 Prompt 不互相替代。
- 明确识别“模型、工具、Schema 或编排，而非 Prompt”才是瓶颈的情况。
- 不要求或保存模型隐藏思维过程；这与项目的安全审计边界一致。

这与当前 `AI趋势智能体提示词-v2.md` 的角色分离、Schema 边界和“Prompt 不是安全边界”原则相容。

### 需要本地约束的部分

1. **Qwen 是未覆盖的模型族。** 上游 `model-family-notes.md` 仅给出 OpenAI、Claude 与 Gemini 的具体建议；对 Qwen 必须使用本项目真实 benchmark 结果，而不能把三家模型经验当成结论。
2. **远程趋势模型不能读取仓库路径。** 上游建议对能访问工作区的编码 Agent 使用精确文件路径；`trend.query-route`、`trend.cross-scope` 等远程 Qwen 回合不能自行读取 `AGENTS.md` 或 `Docs/`。这些路径只能出现在人/编码 Agent 的评审记录中，不能被当成 Qwen 运行时可用上下文。
3. **本项目规则优先。** 上游根 `AGENTS.md` 要求“创建/修改 skill 时始终使用 `skill-writer`”，并包含 Sentry 的注册与 Claude 插件规则。独立安装不会带入这些规则；即使带入，也不能覆盖 mRoleScope 的 `AGENTS.md`、OpenSpec、凭据边界、发布流程与“先修改 v2 审阅稿、审核后才改代码”的决定。
4. **评测记录须继续脱敏。** 上游循环建议保留输出和轨迹作为证据；mRoleScope 只能保存允许的结构化审计字段、错误码、耗时、token 和脱敏摘要，不能据此保存 JD 正文、凭据、请求头或完整运行时模型载荷。

## 3. 安装选项判断

| 方案 | 判断 | 原因 |
| --- | --- | --- |
| 原样独立安装 `prompt-optimizer` | 可用，但不推荐直接作为默认规范 | 直接引用文件齐全；但易把上游来源记录误当可执行依赖，也没有 Qwen 与项目安全适配。 |
| 整个 `getsentry/skills` 仓库作为插件安装 | 不推荐 | 会同时引入 Sentry 的 Git、PR、Django、插件注册等无关流程。 |
| **固定版本安装 + 本地 mRoleScope 包装 skill** | **推荐** | 外部 skill 提供通用评测纪律；包装 skill 固定 Qwen、严格 Schema、服务端接地、脱敏、v2 文档先行、人工审核与 OpenSpec 边界。 |

推荐的本地包装 skill 只应在用户明确要求“优化 mRoleScope 提示词”时调用，并首先要求：

```text
目标运行时角色 → 当前 v2 文本 → 相关 Schema/校验 → 失败簇
→ 同切片基准 → 候选仅落 v2 → 留出题复核 → 人工审核
```

它不得自动：安装模型 SDK、调用外部模型、改动运行时代码、上传 prompt/trace、变更模型档案、部署，或把仓库路径假装成远程 Qwen 的上下文。

## 4. 最终建议

若用户决定安装，应固定到上表提交，并把它视为“通用方法参考”。在首次用于 mRoleScope 提示词前，再创建一份极薄的本地包装 skill 承担项目边界；包装 skill 只补充缺失约束，不复制上游全文。

在包装 skill 尚未经过审阅前，继续按当前人工流程修改 `AI趋势智能体提示词-v2.md`。这既保留上游工作流的优点，也避免它的 Sentry 专属上下文和模型假设悄然进入项目决策。
