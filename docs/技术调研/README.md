# 技术调研索引

这里保留方案比较、实验设计与阶段性结论。报告中的目录、版本和评测分数对应写作时的项目。查找当前用法请从[文档地图](../README.zh-CN.md)开始。

## 执行与协作

| 研究主题 | 设计记录 | 当前实现 |
|---|---|---|
| 执行循环 | [Agent Loop 调研](agentloop-research.md) | [主循环](../核心功能/agent-loop.md) |
| 规划 | [初始调研](planning-module.md) · [原生方案](planning-native-redesign.md) · [第二版](planning-native-redesign-v2.md) | [计划与任务](../核心功能/planning.md) |
| 任务委派 | [子 Agent 调研](sub-agent-设计调研报告.md) | [子 Agent](../核心功能/sub-agent.md) |
| 上下文与记忆 | [上下文工程](context-engineering.md) · [短期记忆](short-term-memory.md) · [长期记忆](long-term-memory-调研.md) | [上下文管理](../核心功能/context-engineering.md) · [长期记忆](../核心功能/long-term-memory.md) |

## 工具与权限

| 研究主题 | 设计记录 | 当前实现 |
|---|---|---|
| 审批 | [人在回路](human-in-the-loop-research.md) · [权限控制](human-in-the-loop-权限控制.md) | [工具审批](../核心功能/human-in-the-loop.md) |
| 隔离 | [沙箱设计](sandbox-design-research.md) · [文件系统用法](filesystem-usage-in-harness-frameworks.md) | [沙箱](../核心功能/sandbox.md) · [文件访问](../核心功能/file-system.md) |
| 扩展 | [技能调研](Agent-Skills-调研报告.md) · [MCP 调研](mcp-capability-research.md) | [技能](../核心功能/agent-skills.md) · [MCP](../核心功能/mcp.md) |
| 网络 | [搜索能力](web-search-capability.md) | [搜索与抓取](../核心功能/web_search.md) |

## 评测与可观测性

- [测试与可观测性调研](agent-test-eval-observability.md)对应[测试与评估](../核心功能/eval.md)。
- SWE-bench 的历史实验可按[轨迹分析](swebench-轨迹分析与内核优化-v2.md)、[扩样设计](swebench-v4-扩样评测设计.md)、[质量分析](swebench-v4-质量分析与内核优化建议.md)、[提交方案](swebench-lite-官方打榜执行方案.md)依次阅读。复现请以[评测指南](../核心功能/benchmark.md)为准。
