# 安全策略

[English](SECURITY.md) | 简体中文

## 支持的版本

安全修复面向 `master` 上的最新发行线：

| 版本 | 支持情况 |
| ------- | --------- |
| `v2.x`  | 是       |
| `v1.x`  | 仅尽力提供关键安全修复 |

## 报告漏洞

**请不要通过公开的 GitHub Issue 报告安全漏洞。**

请通过以下任一渠道私下报告：

1. **GitHub 私下漏洞报告**（首选）：在 [https://github.com/ZhangShenao/harness9/security/advisories/new](https://github.com/ZhangShenao/harness9/security/advisories/new) 打开草稿公告。
2. **电子邮件**：发送到 `zhangshenaohappy@gmail.com`，主题前缀为 `[SECURITY] harness9`。

请尽量提供以下信息：

- 受影响组件（例如 `internal/sandbox`、`internal/tools/web_safety.go`、`internal/hooks`、`internal/httpapi`、`desktop/`）
- 逐步复现说明或概念验证
- 潜在安全影响（例如沙箱逃逸、SSRF 绕过、路径穿越、任意命令执行、凭据泄漏）
- 任何建议的修复或缓解措施

### 响应时间

- **确认收到**：48 小时内
- **初步分级与严重性评估**：5 个工作日内
- **协同披露**：我们会与你一起确定补丁和发布时间，然后再发布公告。

## 安全架构要点

**harness9** 会在开发者机器和服务器上执行由模型驱动的工具，因此安全是一等设计要求：

- **沙箱隔离**：仅 macOS 桌面端提供（沙箱设置未指定时走 Docker，`SANDBOX_ENABLED=false` 时本地执行，选中 Seatbelt / `sandbox-exec` 时走 Seatbelt）。公开 Go SDK 与 `harness9-server` 的内置工具（包括 bash）在本地进程执行，并且没有沙箱选项。Docker 容器使用 `--cap-drop all`、`--security-opt no-new-privileges:true` 和 `--pids-limit 256`。
- **桌面工作区审批（HITL）**：三级权限钩子（`allow` / `deny` / `ask`）、高风险命令守卫，以及敏感路径保护（`~/.ssh`、`~/.aws` 等）。
- **路径穿越防护**：文件工具会对照配置的工作区根目录校验并解析符号链接。
- **SSRF 防护**：`web_search` 与 `web_fetch` 强制校验 scheme、解析 DNS、拦截私有 / 回环 / 链路本地的 IPv4 与 IPv6，并在每一跳重定向时复检。

SDK 调用方需要自行选择开放的工具。HTTP 服务注册内置工具时不经过桌面端的审批钩子，请只监听回环地址。

`harness9-server` 还会：

- 默认只接受回环 `Host`（`localhost`、`127.0.0.1`、`::1`），以及 `HARNESS9_ALLOWED_HOSTS` 中的名称或非回环监听主机。
- 对所有 HTTP 方法拒绝既不是当前 Host、也不在 CORS 白名单中的浏览器 `Origin`。
- 对 `/runs` 与 `/api` 要求 API token。token 来自 `--token`、`HARNESS9_API_TOKEN`，或启动时随机生成。请打开日志里打印的控制台 URL，以便 Web UI 保存 token。命令行客户端应发送 `Authorization: Bearer <token>`。`/healthz` 保持匿名，供进程探活。

提示词和工具结果可能发送到配置的模型服务。
