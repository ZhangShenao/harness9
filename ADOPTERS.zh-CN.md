# harness9 采用者

[English](ADOPTERS.md) | 简体中文

本文件列出在生产环境、内部工具或基准评估中使用 **harness9** 的组织、工程团队和研究小组。

Provider 集成、Linux 打包和 awesome-list 收录单独写在 [ECOSYSTEM.zh-CN.md](ECOSYSTEM.zh-CN.md)。这些关系不是生产采用。

如果你正在使用 **harness9**，欢迎把团队加到这里。公开的采用记录能帮助社区安排功能优先级。

## 如何添加你的组织

提交 Pull Request，在下表增加一行，包含：

- **组织 / 项目**：名称与链接
- **用途**：如何使用 `harness9`（例如 Go SDK 嵌入、编码 Agent、SWE-bench 评估、桌面工作台、SSE Agent 服务）
- **联系 / 参考**（可选）：GitHub 账号或公开文章

---

## 采用者列表

| 组织 / 项目 | 用途 | 参考 |
| ---------------------- | -------- | --------- |
| [harness9 SWE-bench Evaluation](https://github.com/ZhangShenao/swebench-lite-20260913) | 已登上 SWE-bench Lite 官方榜单，成绩 88.67%（266/300，Kimi K3，严格 pass@1），与榜首并列，也是开源系统中的最高分。轨迹与日志公开：[SWE-bench-submissions/lite_20260913_harness9_kimi-k3](https://github.com/SWE-bench-submissions/lite_20260913_harness9_kimi-k3)。使用 `cmd/swebench` 的 Go 运行时与 Docker 沙箱 | [技术报告](https://zhangshenao.github.io/harness9/zh/blog/swebench-lite-887/) |
| *你的组织* | *告诉我们你如何运行 harness9* | *提交 PR 添加团队* |

目前还没有已记录的外部生产采用者。GitHub 代码搜索和 [pkg.go.dev](https://pkg.go.dev/github.com/ZhangShenao/harness9/v2?tab=importedby) 没有发现导入该公开 Go 模块的外部项目。Provider 集成与打包见 [ECOSYSTEM.zh-CN.md](ECOSYSTEM.zh-CN.md)。
