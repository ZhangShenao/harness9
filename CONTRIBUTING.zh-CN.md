# 参与贡献 harness9

[English](CONTRIBUTING.md) | 简体中文

感谢你关注 **harness9**。无论你是修缺陷、增加 LLM Provider、改进文档、扩充评估数据集，还是提出架构变更，都欢迎参与。

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/assets/harness9-developer-flow-dark.png">
    <source media="(prefers-color-scheme: light)" srcset="docs/assets/harness9-developer-flow.png">
    <img alt="harness9 developer flow: install, configure, run, and extend" src="docs/assets/harness9-developer-flow.png" width="100%">
  </picture>
</p>

请从公开 Go SDK 开始（`go get github.com/ZhangShenao/harness9/v2`），然后阅读[快速启动](https://zhangshenao.github.io/harness9/zh/docs/quick-start)、[示例](examples/README.zh-CN.md)和[生态说明](ECOSYSTEM.zh-CN.md)。公开 SDK 没有会话持久化选项，也没有工具授权选项。内置工具（包括 bash）在本地执行。

## 目录

- [行为准则](#行为准则)
- [治理](#治理)
- [开发环境](#开发环境)
- [文档地图](#文档地图)
- [寻找可做的事项](#寻找可做的事项)
- [Pull Request 流程](#pull-request-流程)
- [开发者原创声明（DCO）](#开发者原创声明dco)
- [编码规范](#编码规范)
- [架构提案（HIP / RFC）](#架构提案hip--rfc)
- [社区与认可](#社区与认可)

## 行为准则

所有贡献者和社区成员都应遵守[行为准则](CODE_OF_CONDUCT.zh-CN.md)。

## 治理

项目角色、任人唯贤的晋升路径、懒惰共识、投票以及 `[HIP]` 流程见 [GOVERNANCE.zh-CN.md](GOVERNANCE.zh-CN.md)。

## 开发环境

### 前置条件

- **Go 1.25+**（`go.mod` 指定 `go 1.25.3`）
- **Node.js 22+**（可选，用于 `web/`、`desktop/frontend/` 和 `jscpd` 重复代码检查）
- **Docker**（可选，用于 Docker 沙箱集成测试）

### 克隆并验证

```bash
git clone https://github.com/ZhangShenao/harness9.git
cd harness9

# 构建全部包
go build ./...

# 带竞态检测运行单元测试
go test -race ./...

# 运行密封评估套件（不需要 API Key）
HARNESS9_EVAL_HERMETIC=1 go test ./internal/evals/... ./internal/evals/dataset/... -v -count=1
```

## 文档地图

参阅[双语文档地图](docs/README.zh-CN.md)。请同步修改两种语言的源文件，共用配图放在 `docs/assets/`。使用 Node.js 22 执行与 CI 相同的页面构建和链接检查。

```bash
(cd website && npm ci && npm test && npm run build)
```


| 文档 | 读者 |
|---|---|
| [README.zh-CN.md](README.zh-CN.md) | 项目介绍与安装路径 |
| [快速启动](https://zhangshenao.github.io/harness9/zh/docs/quick-start) | 第一次运行 SDK、桌面端或服务 |
| [examples/README.zh-CN.md](examples/README.zh-CN.md) | 可运行的 SDK 程序 |
| [AGENTS.md](AGENTS.md) | 面向人类与编码 Agent 的仓库约定 |
| [ECOSYSTEM.zh-CN.md](ECOSYSTEM.zh-CN.md) | Provider 集成、打包与目录收录 |
| [ADOPTERS.zh-CN.md](ADOPTERS.zh-CN.md) | 生产、内部或评估用途 |
| [SECURITY.zh-CN.md](SECURITY.zh-CN.md) | 漏洞报告与沙箱边界 |
| [GOVERNANCE.zh-CN.md](GOVERNANCE.zh-CN.md) | 角色、决策方式与 HIP 流程 |
| [ROADMAP.zh-CN.md](ROADMAP.zh-CN.md) | 公开里程碑 |

修改 `docs/核心功能/` 时，请同步更新 `docs/core-features-en/` 中的对应文件。`website/docs/` 下的页面由这些源文件生成。

## 寻找可做的事项

- 查看 [GitHub Issues](https://github.com/ZhangShenao/harness9/issues) 中带有 **`good first issue`** 或 **`help wanted`** 标签的事项。
- 高杠杆贡献方向：
  - **公开 Go SDK**（`harness.go` 与 `examples/`）
  - **LLM Provider**（`internal/provider/`）
  - **内置工具**（`internal/tools/`）
  - **沙箱后端**（`internal/sandbox/`）
  - **MCP 传输与适配器**（`internal/mcp/`）
  - **密封评估数据集用例**（`internal/evals/dataset/`）
  - **Web 控制台与文档**（`web/`、`docs/`）

开始较大改动前，请先在相关 Issue 下留言（或新开一个），对齐设计并避免重复劳动。

## Pull Request 流程

1. Fork 本仓库，并从 `master` 创建描述清晰的功能分支：
   ```bash
   git checkout -b feat/my-feature
   ```
2. 保持 Pull Request 聚焦，便于完整评审。
3. 每个行为变更都要新增或更新单元测试。除非明确标记为 live 测试，所有测试都必须在没有真实 LLM API Key 的情况下确定性通过。
4. 推送前在本地运行格式化与检查：
   ```bash
   gofmt -w .
   go vet ./...
   go test -race ./...
   ```
5. 使用 DCO 签署提交（`git commit -s`）。
6. 按 PR 模板向 `master` 发起 Pull Request，并用英文写清摘要。

## 开发者原创声明（DCO）

每个提交都必须包含 `Signed-off-by` 行，声明你有权按项目许可证提交该贡献：

```bash
git commit -s -m "feat(provider): add Ollama local provider"
```

如果上一次提交忘记签署：

```bash
git commit --amend --no-edit -s
```

签署即表示你同意 [Developer Certificate of Origin v1.1](https://developercertificate.org/)。

## 编码规范

- **简洁优先**：避免不必要的抽象层，保持直接依赖尽量少。
- **格式化**：所有 Go 文件必须通过 `gofmt` 与 `goimports`。
- **错误处理**：显式检查每一个返回的 `error`；用 `fmt.Errorf("context: %w", err)` 包装错误。禁止用 `_` 忽略错误。
- **并发**：处处传递 `context.Context`；每个 goroutine 都要有明确的退出路径；通过 `go test -race ./...`。
- **日志**：使用 `internal/logfmt` 辅助函数，不要直接调用 `log.Printf` / `log.Println`。
- **测试**：优先使用 Go 标准库 `testing` 与表驱动测试（不引入第三方断言框架）。
- **许可证**：只引入 ASF Category A 兼容许可证的第三方依赖（Apache-2.0、MIT、BSD-2-Clause、BSD-3-Clause、ISC）。

## 架构提案（HIP / RFC）

对于重大变更——例如新的公开 SDK 接口、协议扩展或破坏性配置变更——请开一个标题为 `[HIP] <short title>` 的 GitHub Issue 或 Discussion，说明：

1. **动机与问题陈述**
2. **提议设计与公开 API**
3. **考虑过的替代方案**
4. **兼容性与迁移影响**
5. **安全与许可证考虑**

决策遵循 [GOVERNANCE.zh-CN.md](GOVERNANCE.zh-CN.md) 中的懒惰共识、投票与 HIP 规则。

## 社区与认可

所有贡献者都会出现在发行说明和项目历史中。持续提交高质量评审、Issue 和 Pull Request 的贡献者，可按 [GOVERNANCE.zh-CN.md](GOVERNANCE.zh-CN.md) 被提名为 Reviewer 或 Committer / 模块维护者。
