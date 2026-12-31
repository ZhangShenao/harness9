# harness9 治理

[English](GOVERNANCE.md) | 简体中文

本文说明 **harness9** 如何做决策、如何凭贡献获得职责，以及项目在准备 [Apache Software Foundation（ASF）Incubator](https://incubator.apache.org/) 就绪过程中如何保持厂商中立。治理遵循 Apache Way：社区优先于代码、任人唯贤、公开透明、共识决策，并且不依附于任何单一雇主。

仓库目前使用 MIT 许可证。改用 Apache-2.0 的事项单独记录在 [[HIP] Proposal: Relicense harness9 from MIT to Apache-2.0](https://github.com/ZhangShenao/harness9/issues/149)，并且需要贡献者同意。本文不修改 `LICENSE`。

相关文档：

- [CONTRIBUTING.zh-CN.md](CONTRIBUTING.zh-CN.md) — 环境准备、Pull Request、DCO 与编码规范
- [CODE_OF_CONDUCT.zh-CN.md](CODE_OF_CONDUCT.zh-CN.md) — 社区标准与执行
- [SECURITY.zh-CN.md](SECURITY.zh-CN.md) — 漏洞报告
- [ROADMAP.zh-CN.md](ROADMAP.zh-CN.md) — 公开里程碑

## 原则

1. **社区优先于代码。** 健康协作高于任何单项功能或雇主优先级。
2. **任人唯贤。** 职责来自持续、高质量的公开工作，而不是职位或公司。
3. **公开。** 除私密安全报告外，设计讨论、评审和决策都在公开的 GitHub Issue、Discussion 与 Pull Request 中进行。
4. **懒惰共识。** 日常工作在合理评审窗口后若无持续反对，即可推进。
5. **厂商中立。** 任何雇主、云厂商、模型服务或分发渠道都不拥有项目方向。接口保持可移植。
6. **组织多样性。** 可持续的维护者基础应包含来自不同组织的成员。在候选人同样合格时，提名应扩大这种组合。

在项目拥有至少三名来自不同组织的 Committer 之前，现任维护者按本文在公开讨论中执行，并把决策记录在对应 Issue 或 Pull Request 中。

## 角色

任何人都可以使用 harness9、提交 Issue、参与 Discussion 并提出变更。下列角色可以叠加：Committer 同时也是 Reviewer 和 Contributor。

### Contributor（贡献者）

Contributor 是任何参与项目的人。常见工作包括：

- 缺陷报告、复现与功能讨论
- 代码、测试、文档、评估或打包相关的 Pull Request
- 评审意见、翻译与社区支持

每个提交都必须包含开发者原创声明 `Signed-off-by` 尾注，详见 [CONTRIBUTING.zh-CN.md](CONTRIBUTING.zh-CN.md)。Contributor 不需要写权限。

### Reviewer / Triage（评审 / 分流）

Reviewer 帮助维护公开队列。他们可以给 Issue 加标签、做分流、请求修改、指导首次贡献者，并建议合并。仅凭该角色不会获得合并权限。

Contributor 在满足以下条件时，可被提名为 Reviewer / Triage：

- 持续给出建设性的公开评审、Issue 分流或文档修正
- 了解贡献流程、DCO 与行为准则
- 能与其他组织或背景的成员尊重协作

提名由一名 Committer 在公开 Issue 中提出。Committer 之间达成懒惰共识即可确认。在设立正式名册之前，Reviewer 记录在提名讨论中。

### Committer / Module Maintainer（提交者 / 模块维护者）

Committer 拥有写权限，可以合并其所维护模块的 Pull Request。Module Maintainer 是主要负责某一命名领域的 Committer，例如公开 Go SDK、Provider、工具、沙箱后端、MCP、评估、Web 控制台或文档。

Reviewer，或具有同等公开记录的 Contributor，在满足以下条件时，可被提名为 Committer / Module Maintainer：

- 在一个或多个模块中持续提交高质量贡献与评审
- 具备可靠的技术判断，包括测试、兼容性、安全与许可证意识
- 习惯指导他人并记录决策
- 愿意维护厂商中立的默认行为，并遵守行为准则

提名由一名 Committer 在公开 Issue 中提出，并至少开放 72 小时。需要现任 Committer 达成共识。任何有依据的反对都必须先得到处理。若两名候选人同样合格，Committer 应优先选择能提升多组织多样性的提名。

Committer 应当：

- 评审并合并其模块中的工作，且不用合并权限绕过对自己重大变更的评审
- 保持公开讨论文明、聚焦
- 披露利益冲突（见下文）
- 参与影响其模块的 HIP 讨论

## 决策方式

讨论与决策使用公开的 GitHub Issue、Discussion 与 Pull Request。私下渠道可以协调事务，但不能替代项目决策的公开记录。

### 日常变更采用懒惰共识

大多数工作属于日常变更：缺陷修复、测试、文档、保持公开行为不变的内部重构，以及符合既有设计的小功能。

1. 向 `master` 发起聚焦的 Pull Request。
2. 留出评审时间。第一天的沉默不等于同意；非紧急变更通常等待 72 小时。
3. 若无持续反对，Committer 可以合并。
4. `-1` 反对必须给出技术理由。作者与评审者应设法解决。无法解决的反对升级为 Committer 投票。

紧急安全修复遵循 [SECURITY.zh-CN.md](SECURITY.zh-CN.md)，可以在更短时间内合并，并在协调披露后补充公开说明。

### 重大变更采用投票

重大变更需要明确的公开投票。例如新增或移除受支持的 Provider 或沙箱后端、改变默认安全姿态、引入必需依赖，或调整发布流程。

Committer 使用以下投票：

- `+1` — 同意
- `+0` — 无意见
- `-1` — 反对，并附技术理由

当现任 Committer 中多数投出 `+1`，且没有未解决的 `-1` 时，重大变更通过。投票至少开放 72 小时；若影响外部用户，则开放七天。若项目仍只有一名 Committer，该维护者在 Issue 中记录决策与理由；一旦确认更多 Committer，投票规则即全面生效。

### 改进提案（HIP）

架构变更、新的公开 SDK 接口、协议扩展，以及破坏性的配置或行为变更，需要提交 Harness Improvement Proposal。

1. 开一个标题为 `[HIP] <short title>` 的 GitHub Issue 或 Discussion。当前示例是 [Issue #149](https://github.com/ZhangShenao/harness9/issues/149) 中的再许可讨论。
2. 内容包括：
   - 动机与问题陈述
   - 提议设计与公开 API
   - 考虑过的替代方案
   - 兼容性与迁移影响
   - 安全与许可证考虑
3. HIP 至少公开讨论七天。
4. 在 HIP 讨论中处理反对意见。破坏性变更及其他重大结果使用上文的 Committer 投票。
5. 实现用的 Pull Request 引用已接受的 HIP。若变更属于架构或破坏性变更，合并代码不能跳过 HIP。

日常缺陷修复不需要 HIP。若无法判断某项变更是否属于日常工作，请先开 HIP，或在 Issue 中询问，再编写大型补丁。

[功能请求模板](.github/ISSUE_TEMPLATE/feature_request.yml) 与 [CONTRIBUTING.zh-CN.md](CONTRIBUTING.zh-CN.md) 使用相同的 `[HIP]` 标题和必填章节。

## 卸任与 Emeritus（荣退）

任何角色持有人都可以在公开 Issue 中声明卸任。Committer 也应卸下自己已无法履行的合并职责。

若 Committer 或 Reviewer 连续六个月没有公开项目活动，可在公开通知并再等待 30 天仍无恢复活动后，转为 Emeritus。Emeritus 成员保留过往贡献的认可，可以继续评论和贡献，但不再拥有有约束力的投票或合并权限。

Emeritus 成员可通过与新任命相同的提名和共识流程恢复活跃角色。

因违反行为准则而被免职的处理遵循 [CODE_OF_CONDUCT.zh-CN.md](CODE_OF_CONDUCT.zh-CN.md)，与 Emeritus 状态无关。

## 利益冲突与厂商中立

harness9 以公开方式开发，任何单一雇主都不能控制路线图、品牌或兼容性承诺。

- 当雇佣、外包或经济利益与某项提案、评审或投票相关时，应予披露。
- 若某项决策会独特地有利于你的雇主或产品，且你无法公正评审，应回避有约束力的投票。你仍可提供技术事实。
- 未经公开 HIP 与共识，不得加入把用户锁定到单一厂商的默认值、遥测、商标或必需服务。
- Provider 适配器与打包说明属于生态文档，不授予治理权力。
- 安全报告在协调披露前保持私密，详见 [SECURITY.zh-CN.md](SECURITY.zh-CN.md)。

## 修改本文

修改本治理模型属于重大变更。请在公开 Issue 中提出，至少讨论七天，并使用 Committer 投票。在确认更多 Committer 之前，现任维护者可以合入澄清性修订，但不得削弱厂商中立、任人唯贤的晋升路径，或架构与破坏性变更必须走 HIP 的要求。

## 认可

贡献者会出现在发行说明和项目历史中。晋升为 Reviewer 或 Committer，既是对持续公开工作的认可，也是对更广泛社区的责任。
