# harness9 生态

本页记录与 harness9 有关的**已核实关系**：合并进本仓库的 Provider 集成、发行二进制打包、目录收录，以及项目的 SWE-bench Lite 官方榜单收录。

这里不是采用者名单。生产或研究用途写在 [ADOPTERS.md](ADOPTERS.md)。目录收录、打包配方或 Provider 适配器，都不能证明某个组织在生产环境运行 harness9；除非另有公开来源，也不构成正式合作关系。

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/assets/harness9-ecosystem-dark.png">
    <source media="(prefers-color-scheme: light)" srcset="docs/assets/harness9-ecosystem.png">
    <img alt="harness9 ecosystem: provider integrations, AUR packaging, SWE-bench Lite leaderboard listing, and directory listings" src="docs/assets/harness9-ecosystem.png" width="100%">
  </picture>
</p>

English: [ECOSYSTEM.md](ECOSYSTEM.md)

## 如何阅读这些关系

| 类型 | 含义 |
|---|---|
| **Provider 集成** | `internal/provider/` 中的适配器，让 harness9 调用对应模型 API。 |
| **打包** | 第三方配方，安装 harness9 发行二进制。打包不等于嵌入 SDK。 |
| **官方榜单** | harness9 一次运行登上 SWE-bench Lite 官方榜单。 |
| **目录收录** | awesome-list 或目录站点的提及。收录不是集成，也不是合作。 |
| **SDK 嵌入** | 外部项目导入 `github.com/ZhangShenao/harness9/v2`。 |

## Provider 集成

这些适配器随本仓库发布。贡献者若披露了所属关系，下面按已合并 Pull Request 原文引用。

| Provider | 关系 | 证据 |
|---|---|---|
| OpenAI 与 Anthropic | `internal/provider/` 内置适配器。 | 本仓库源码。 |
| OpenRouter | OpenAI 适配器使用的兼容端点。 | 快速启动与 Provider 代码。 |
| [OrcaRouter](https://orcarouter.ai) | 可选的 OpenAI 兼容网关，由 harness9 维护者接入。这是 Provider 集成，不是已公开的合作关系。 | [PR #115](https://github.com/ZhangShenao/harness9/pull/115)，作者 ZhangShenao |
| [Nodecode](https://nodecode.ai/zero-data-retention) | 可选的 OpenAI 兼容推理 API。贡献者写道：“Disclosure: I am affiliated with Foresight Labs (the team behind Nodecode).” | [PR #127](https://github.com/ZhangShenao/harness9/pull/127)，作者 ThomShark |
| [Atlara](https://atlara.ai) | 可选的 OpenAI 兼容 API。贡献者写道：“Disclosure: I work on Atlara.” | [PR #128](https://github.com/ZhangShenao/harness9/pull/128)，作者 sachinkrgarg |
| [Kunavo](https://kunavo.com) | 可选的对话与工具调用 Provider。贡献者写道：“I operate Kunavo”。 | [PR #130](https://github.com/ZhangShenao/harness9/pull/130)，作者 cooldk |

这些 Provider 的配置见[快速启动指南](https://zhangshenao.github.io/harness9/zh/docs/quick-start)。

## 打包

| 项目 | 关系 | 证据 |
|---|---|---|
| [harness9-bin](https://aur.archlinux.org/packages/harness9-bin) | Arch User Repository 软件包，安装 Linux 发行二进制。撰写本文时版本为 **2.0.0-1**，最后更新于 2026-11-28，安装的是 v2.0.0 的 `harness9` CLI 压缩包。AUR 维护者是 `ahp`。GitHub 用户 [Panahifarah](https://github.com/Panahifarah) 在 [Discussion #154](https://github.com/ZhangShenao/harness9/discussions/154) 中说明自己维护 `harness9-bin`。公开资料显示 Panahifarah 与 AUR `ahp` 均为 Amir Husayn Panahifar。 | [AUR 软件包](https://aur.archlinux.org/packages/harness9-bin)、[PKGBUILD](https://aur.archlinux.org/cgit/aur.git/tree/PKGBUILD?h=harness9-bin)、[Discussion #154](https://github.com/ZhangShenao/harness9/discussions/154) |

[v2.2.0](https://github.com/ZhangShenao/harness9/releases/tag/v2.2.0) 提供 Linux 与 macOS 服务端压缩包，以及 Apple Silicon 桌面应用。AUR 配方仍针对旧的 v2.0.0 CLI 二进制名称。打包这些二进制不等于嵌入 Go SDK。

## 官方榜单

| 项目 | 关系 | 证据 |
|---|---|---|
| [harness9 + Kimi K3 的 SWE-bench Lite 成绩](https://www.swebench.com/index.html) | 已登上官方榜单，成绩 88.67%（266/300，严格 pass@1），与榜首并列，也是开源系统中的最高分。轨迹与日志公开：[SWE-bench-submissions/lite_20260913_harness9_kimi-k3](https://github.com/SWE-bench-submissions/lite_20260913_harness9_kimi-k3)。原始产物：[ZhangShenao/swebench-lite-20260913](https://github.com/ZhangShenao/swebench-lite-20260913)。官方 `submission.yaml` 为 `checked: false`。 | [技术报告](https://zhangshenao.github.io/harness9/zh/blog/swebench-lite-887/) · [experiments 提交 87b306a9](https://github.com/SWE-bench/experiments/commit/87b306a9a0322f4da1c345266a759374d60427ef) |

这个分数属于「框架 + 模型」组合。

## 外部 SDK 嵌入

GitHub 代码搜索 `github.com/ZhangShenao/harness9` 与 `github.com/ZhangShenao/harness9/v2`，以及 [pkg.go.dev imported-by 页面](https://pkg.go.dev/github.com/ZhangShenao/harness9/v2?tab=importedby)，都没有发现导入或嵌入该公开 Go 模块的外部仓库。本仓库之外的命中是目录收录、技能文件镜像，或 AUR 打包配方。

如果你嵌入了 SDK，欢迎把项目加到 [ADOPTERS.md](ADOPTERS.md)。

## 目录收录

这些页面提到了 harness9。它们是收录，不是采用者、集成或合作：

- [Awesome Agentic Atlas — harnesses and runtime infra](https://aaa.jeremyfhall.com/topic/harnesses-runtime-infra/target/mcp/)
- [promacanthus/awesome-golang-ai](https://github.com/promacanthus/awesome-golang-ai)
- [crazy54/awesome-agentic-atlas](https://github.com/crazy54/awesome-agentic-atlas)

## 相关社区文档

- [ADOPTERS.md](ADOPTERS.md)
- [CONTRIBUTING.md](CONTRIBUTING.md)
- [GOVERNANCE.zh-CN.md](GOVERNANCE.zh-CN.md)
- [ROADMAP.md](ROADMAP.md)
- [SECURITY.md](SECURITY.md)
