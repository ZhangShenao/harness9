# harness9 Web（SSE 控制台）

使用 Mac 时可直接从[桌面端](../docs/核心功能/desktop-app.md)进入内置控制台。首次使用选择「免密钥体验 SSE」。示例会填入输入框，确认后发送。真实模型模式下 Bash 在宿主机运行。

[English](README.md) | 简体中文

标准前后端分离的 Agent 客户端：React 18 + TypeScript + Vite。

`harness9-server` 与公开 Go SDK 共用 `internal/agentengine`。内置工具（包括 bash）在本地进程执行；服务没有 Docker / Seatbelt 沙箱选项。

使用 Node.js 22，从仓库根目录分别执行各组命令。[配置模型](../docs/核心功能/quick_start.md)后可去掉 `--mock`。

## 开发

```bash
# 1. 启动后端（另开终端）
go run ./cmd/harness9-server --mock --addr 127.0.0.1:8787

# 2. 启动前端
cd web
npm ci
npm run dev
```

打开服务启动时打印的 Vite URL（`http://localhost:5173/?token=...`）。Vite 会把 `/runs`、`/api`、`/healthz` 代理到 `127.0.0.1:8787`。页面会保存 token，并在后续 API 请求中携带。

## 生产构建

```bash
cd web
npm ci
npm run build
cd ..
go run ./cmd/harness9-server --mock --static web/dist
```

然后访问启动日志中的控制台 URL（`http://127.0.0.1:8787/?token=...`）。

## 嵌入 macOS 客户端

`desktop/` 的 Wails App 已内置入口（侧栏「⚡ SSE 控制台」/菜单「SSE」）。构建后执行：

```bash
./scripts/package-sse-console.sh
```

脚本会把 `harness9-server` 与 `web/dist` 打入 `Contents/Resources`，然后重新 ad-hoc 签名。

## 客户端要点

| 文件 | 职责 |
|------|------|
| `src/lib/sse.ts` | EventSource 订阅、终止关闭、指数退避重连、Last-Event-ID 续传 |
| `src/lib/dedup.ts` | 按 `seq_id` 去重 |
| `src/lib/rafBuffer.ts` | requestAnimationFrame 合批 text.delta |
| `src/hooks/useAgentRun.ts` | AgentEvent → 消息 / 工具卡片 / 时间线状态机 |
| `src/components/ProcessPanel.tsx` | 实时执行过程与 Token 用量 |

## 测试

```bash
cd web
npm ci
npm test
npm run build
```

## 环境变量

- `VITE_API_BASE`：后端地址（默认空，走同源 / Vite 代理）
- `VITE_BACKEND`：Vite 代理目标（默认 `http://127.0.0.1:8787`）
- `VITE_API_TOKEN`：页面 URL 未带 `?token=` 时可选用的 API token
