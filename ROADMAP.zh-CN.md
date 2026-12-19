# harness9 公开路线图

[English](ROADMAP.md) | 简体中文

本路线图列出 **harness9** 从生产可用的 Go Agent Harness，走向厂商中立、社区治理、并以 **Apache Software Foundation（ASF）Incubator** 就绪为目标的技术与社区里程碑。

欢迎对下列每一项提出反馈和贡献，见 [CONTRIBUTING.zh-CN.md](CONTRIBUTING.zh-CN.md) 与[公开 Issue](https://github.com/ZhangShenao/harness9/issues)。

---

## 里程碑 1：开源基础与公开 Go SDK（2026 Q4 – 2027 Q1）

- [x] 标准 Go 模块路径（`github.com/ZhangShenao/harness9/v2`），支持直接 `go get`
- [x] 最小且稳定的公开 Go SDK（`package harness9`），包装事件驱动的 `AgentEngine`、Provider 与工具
- [x] 开源治理套件（`CONTRIBUTING.md`、`CODE_OF_CONDUCT.md`、`SECURITY.md`、`ADOPTERS.md`、Issue / PR 模板）
- [x] CI 中的自动 DCO 签署与 ASF Category A/B 依赖许可证合规检查
- [ ] 扩展公开 SDK 易用性：可插拔权限钩子、沙箱选项、MCP 集成辅助，以及更丰富的 `examples/`
- [ ] 补齐全部导出包的英文 API 文档与 `pkg.go.dev` 示例

## 里程碑 2：生态与多平台运行时（2027 Q1 – Q2）

- [ ] **Provider**：原生 Ollama（本地模型）、Google Gemini 与 AWS Bedrock 适配器
- [ ] **Sandbox**：在 macOS Seatbelt 与 Docker 之外，增加 Linux 原生沙箱后端（`bubblewrap` / `nsjail`）
- [ ] **MCP**：Streamable HTTP 与 SSE 传输支持（`internal/mcp`），以及 resource / prompt 原语
- [ ] **Observability**：让 Span 与 Metrics 对齐最新的 OpenTelemetry GenAI 语义约定
- [ ] **Eval Suite**：把密封黄金数据集从 29 例扩展到 60+ 例，覆盖多轮恢复、MCP 与沙箱边界
- [ ] **Web Console**：主题、对话导出，以及 `web/` 中的交互式工具审批流程

## 里程碑 3：社区多样性与 ASF Incubator 就绪（2027 Q2 – Q4）

- [ ] **多组织维护者基础**：发展到 3–5 名来自不同组织的活跃模块维护者
- [ ] **公开采用者**：在 [ADOPTERS.md](ADOPTERS.md) 记录 5 个以上生产 / 研究采用者。Provider 集成与打包留在 [ECOSYSTEM.md](ECOSYSTEM.md)，不计入该目标。
- [ ] **知识产权与许可证**：协调贡献者同意 Apache-2.0 再许可、完整 SPDX 许可证头，以及 `NOTICE` 文件生成
- [ ] **品牌 / 商标**：完成 Podling Name Search（PNS）清查
- [ ] **治理**：建立公开 RFC（`HIP`）流程和定期公开社区同步
- [ ] **ASF Incubator 提案**：招募 Champion 与 3 名以上 IPMC Mentor，并向 `general@incubator.apache.org` 提交正式提案
