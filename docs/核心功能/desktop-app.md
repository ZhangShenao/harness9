# macOS 桌面端

从 Mac 工作台打开项目、审批工具、查看计划和 Git 差异。内置 SSE 控制台提供独立的 HTTP 会话，离线指南可在未配置模型时阅读。

## 第一次启动

1. 从 [Releases](https://github.com/ZhangShenao/harness9/releases) 选择适合 Mac 的版本，核对校验和。下文描述当前源码，旧版本可能缺少部分入口。需要最新功能时按本文的构建步骤操作。
2. 在欢迎页点「免密钥体验 SSE」，输入消息观察脚本化响应。点「返回」保留进度，点「停止服务」结束体验后再打开项目。
3. 在欢迎页点「设置」选择权限模式和沙箱，再按[模型配置指南](quick_start.md)设置启动环境或项目 `.env`。仅打开信任的文件夹，工作台会读取项目指令、技能和 MCP 配置，并可能启动本地服务。
4. 查看左下角沙箱状态。若提示降级，Bash 可能直接在宿主机执行。通过「设置」调整后端，重启后再次确认。详见[命令执行与沙箱](sandbox.md)。
5. 输入「查看项目入口，先列出测试命令」。检查工具名称和参数后再批准。在「变更」核对整个工作区，包括任务前已有的改动。

## 工作台操作

| 场景 | 操作 |
|---|---|
| 新建和恢复 | ⌘N 新建，⌘K 搜索标题，点会话恢复。铅笔重命名，× 确认后删除。会话库跨项目共享，恢复前先确认当前目录。 |
| 发送与停止 | Enter 发送，Shift+Enter 换行。输入区按 Esc 中断。输入 `/` 选择技能或执行 `/new`、`/compact`。 |
| 查看工具 | 「工具」列出当前会话可调用的工具、技能正文、MCP 服务和后台子代理。MCP 较晚连接时，工具可在下次发送时加入。 |
| 查找记忆 | 「记忆」按重要度列出最多 100 条共享记忆，支持按标题或正文筛选。浏览不会增加使用次数。 |
| 调整权限 | ⌘, 打开设置。保存后重新点击当前会话或新建会话。只读模式仅注册读取文件、目录树、Git 状态和差异、读取技能这五类工具。读取仍需遵循项目审批规则。会话记录仍会写入磁盘。 |
| 保存结果 | 任务结束后复制或导出 Markdown。仅包含用户消息和回答，可能包含展开的技能内容，分享前请检查。 |
| 切换项目 | 停止 SSE 服务、等待任务完成，再点击左上角「切换项目」。 |
| 保留草稿 | 切回同一项目的原会话可恢复未发送的文字。草稿仅存于内存，删除会话或退出客户端后清除。 |
| 查看文档 | 欢迎页和侧栏都可进入「离线指南」。切换中英文，按标题或文件名筛选，按 Esc 返回。 |

---

## 开发与评测

从欢迎页或侧栏打开「开发与评测」，选择可信的项目目录和操作。点击「准备运行」核对配置，再确认执行。运行时可停止，面板显示最近 64 KiB 输出。这些操作由用户直接启动，独立于 Agent 的审批、只读和沙箱设置。

- **Go 测试与静态检查**在宿主机执行 `go test ./...` 或 `go vet ./...`。需要安装 Go。测试会执行项目代码。
- **[离线评估](eval.md)** 在 harness9 源码根目录执行 `go test -count=1 ./internal/evals/dataset`。不需要模型密钥。
- **[SWE-bench](benchmark.md)** 需要 Docker、Git、可信的 JSONL 数据集和模型配置。评测器读取项目 `.env`，调用模型会产生费用。采样数按仓库计算。续跑会跳过已有非空补丁，向 `swebench-results` 追加结果并更新摘要。需要独立结果时请选择新目录。
- **导出提交材料**读取所选目录下的 `swebench-results/predictions.jsonl`，在新的 `swebench-export-*` 目录生成本地产物。请查看 `EXPORT_MANIFEST.md` 中的缺失项。生成补丁后仍需单独进行官方评分。

## 文件结构

```
desktop/                            # 嵌套 Go 模块（Wails 桌面端）
├── go.mod                          # module github.com/ZhangShenao/harness9/v2/desktop + replace ../
├── wails.json                      # Wails 工程配置（产品名/版本/前端构建命令）
├── main.go                         # 入口：Wails 运行时装配 + 日志重定向
├── app.go                          # 绑定层：appservice → 前端方法 + 事件桥
├── sse_console.go                  # 内置 SSE 控制台：启动/复用 harness9-server 子进程
├── build/
│   ├── appicon.png                 # 应用图标（1024x1024）
│   └── bin/harness9.app            # 构建产物（自签名）
└── frontend/                       # React + TypeScript + Vite
    └── src/
        ├── types.ts                # 与 Go DTO 一一对应的类型契约
        ├── store.ts                # zustand 全局状态 + 事件装配（处理 agent:event）
        ├── App.tsx                 # 布局骨架与初始化流程
        └── components/
            ├── Sidebar.tsx         # 会话列表 / 新建任务 / 沙箱与模型状态
            ├── Chat.tsx            # 对话流：Markdown/Thinking/工具卡片/token 条
            ├── Composer.tsx        # 输入区：斜杠补全（/skill + 内置命令）
            ├── ApprovalModal.tsx   # 四选项审批弹窗（多审批排队）
            ├── RightPanel.tsx      # 计划 / 变更 / 工具 / 记忆
            ├── SettingsDialog.tsx  # 设置（模型/权限模式/沙箱后端）
            └── Welcome.tsx         # 工作目录选择页
internal/appservice/                # 应用服务层（核心，见下文）
```

---

## 架构：对标 Codex 的三层设计

Codex 的产品线（CLI / IDE 扩展 / macOS 桌面版）共用一个 Rust core，其上以 JSON-RPC app-server 协议对接多种客户端。harness9 借鉴这一分层：Wails 主工作台仍采用进程内形态；2026-12 新增的 SSE 控制台则是独立的 HTTP/SSE 通道（见 [SSE 协议设计](sse-protocol.md)）。

```
┌─ harness9.app（Wails v2）─────────────────────────────┐
│  React 前端（WKWebView）                               │
│   ▲ agent:event 事件推送        ▼ 绑定方法（命令）       │
│  app.go 薄绑定层（无业务逻辑）                          │
└──────────────┬────────────────────────────────────────┘
               │ 同进程直接调用（desktop 嵌套模块 replace 主模块）
┌──────────────▼────────────────────────────────────────┐
│  internal/appservice —— 应用服务层                      │
│   sharedStack（跨会话共享）+ SessionStack（会话级栈）     │
│   事件泵 · 审批桥 · 会话 CRUD · diff · 设置              │
└──────┬───────────────────┬────────────────────────────┘
       │                   │
  engine / tools /      internal/sandbox
  hooks / memory        （Docker + Seatbelt 双后端）
  （全部复用，零改动）
```

关键取舍：

- **`internal/appservice` 是唯一的装配事实源**。旧终端入口的装配序列（env → observability → skills → provider → sandbox → memory → ltm → tools → mcp → hooks → subagent → compactor → engine）被参数化抽取，桌面端不再复制入口装配代码。
- **嵌套 Go 模块解决 `internal/` 可见性**。Go 的 internal 规则是目录树词法检查：`desktop/go.mod` 通过 `replace github.com/ZhangShenao/harness9/v2 => ../` 引用主模块源码，导入方目录位于主模块树内，因此 `internal/` 可导入；同时嵌套模块被主模块 `go build ./...` 自动跳过。
- **DTO 优先**。服务层全部对外数据结构可 JSON 序列化（`SessionInfoDTO`/`ApprovalData`/`HistoryItem`/`DiffResult` 等）。本次前后端分离已以 HTTP/SSE 独立服务落地（见 [SSE 协议设计](sse-protocol.md)）；如未来需要 JSON-RPC over stdio 的 app-server，这些 DTO 仍可直接复用。

### sharedStack 与 SessionStack

| 栈 | 生命周期 | 内容 |
|----|---------|------|
| sharedStack | Service 级（随 workDir） | provider、OTEL、skills 索引、沙箱环境、memory.Manager、LTM Store/Precis、MCP Manager、公共 hooks（perm/danger/obs） |
| SessionStack | 会话级（打开/新建时重建） | engine、HookRegistry、工具 registry（含 task 工具）、PlanStore、OffloadHook、CompactionOffloader、ProgressiveCompactor、SubAgent Runner |

会话栈整体重建是刻意设计：OffloadHook / FilePlanWriter / CompactionOffloader 都绑定 sessionID，按会话重建保证了 offload 文件与压缩记录的归属永远正确。构造成本只是几次结构体初始化，provider 与沙箱容器等重资源保持共享。

---

## Wails 主工作台事件协议（进程内）

`Service.SendMessage` 以单飞语义启动 `engine.RunStream`，后台 goroutine 持续泵送事件到监听者（桌面端转发为 Wails `EventsEmit("agent:event", evt)`）：

| 事件 Type | 载荷 | 前端渲染 |
|-----------|------|---------|
| `action_delta` | string | 正文流式 Markdown |
| `thinking_delta` | string | 深灰折叠块（流式中自动展开） |
| `tool_start` | `schema.ToolCall` | 工具卡片（running 态） |
| `tool_result` | `engine.ToolResultData` | 卡片回填输出/耗时/错误态 |
| `token_update` | `engine.TokenUpdateData` | 底部 token 计量条（绿/黄/红分档） |
| `compaction` | `memory.CompactionRecord` | 「上下文已压缩」通知条 |
| `sub_agent` | `schema.SubAgentUpdate` | 子代理进度卡片（按 agent 聚合） |
| `approval_required` | **`ApprovalData`**（服务层 DTO，非引擎原始结构） | 审批弹窗入队 |
| `done` / `error` | nil / string | 收尾：固化流式缓冲、刷新 Plan 与 Diff |

两个关键并发设计：

1. **审批不阻塞泵**。引擎事件通道无缓冲；appservice 的泵收到审批事件后登记到 `pendingApprovals` 即继续消费，多工具并发审批天然不死锁，UI 侧排队展示。
2. **应答恰好一次且不阻塞**。`RespondApproval(id, ...)` 把决策送回引擎的 `ResponseCh`；若 run 已被取消（接收方消失），应答在 30s 超时后丢弃，goroutine 随 Service ctx 退出。

前端组装规则（`store.ts`）：流式 delta 进缓冲，工具边界（tool_start / done / error）触发 flush 固化为时间线条目；打开历史会话时由 `HistoryItem` 时间线直接还原（工具调用与结果归并到同一张卡片）。

> 上表是桌面端主工作台的**内部事件**，只服务于 Wails 进程内渲染。新的前后端分离标准协议使用 `task.started` / `text.delta` / `tool.started` / `tool.completed` / `model.finished` / `model.usage` / `run.completed` / `run.failed` / `run.cancelled`，通过 HTTP/SSE 提供给任意客户端，详见 [SSE 协议设计](sse-protocol.md)。

---

## 内置 SSE 控制台

侧栏「SSE 控制台」、菜单和 ⌘⇧S 都在客户端内打开控制台。「浏览器打开」使用同一个服务，新标签页有独立的对话状态。服务绑定随机回环端口，通过 `/healthz` 检查后加载。返回工作台会保留当前页面。服务退出后，内存中的事件会丢失。异常退出时，点击「重新启动」即可按原模式开启新会话。

**执行边界** 真实模型模式的服务端 Bash 在宿主机运行，不继承工作台的只读、审批和沙箱设置。请先确认目录。调试时可在 `~/.harness9/desktop/logs/` 找到 `sse-server.log`。其中的 `sse-console.url` 含访问令牌，请勿分享。

```bash
open desktop/build/bin/harness9.app --args --sse-console --sse-mock --sse-workdir /path/to/repo
```

| 参数 | 说明 |
|------|------|
| `--sse-console` | 启动后自动打开控制台 |
| `--sse-mock` | 使用确定性 Mock Provider（无需 API Key） |
| `--sse-workdir` | SSE 服务的工作目录（读取该目录 `.env`） |

不传 `--sse-mock` 时使用 `<workdir>/.env` 的真实 Provider 配置。

---

## 人类审批（Human-in-the-Loop）

审批弹窗采用四选项语义：

| 选项 | 行为 |
|------|------|
| 允许一次 | `ApprovalResponse{Approved: true}` |
| 总是允许 | `Approved: true, Remember: true` + 写白名单 |
| 拒绝 | `Approved: false`（工具以 IsError 结果回传 LLM） |
| 拒绝并反馈 | `Approved: false, Feedback: "…"`（反馈原文回传 LLM，触发自愈） |

「总是允许」的白名单持久化：bash 按命令首词构造 glob（如 `bash(*git*)`），其余工具按工具名整体放行，写入 `<workDir>/.harness9/settings.json`；`permission.NewFileHook` 每次工具调用重读该文件，规则即时生效。

弹窗顶部按 `RiskLevel`（来自 DangerHook 的 high/medium 或 permission 规则的默认 ask）着色，参数 JSON 以代码块预览。多个审批同时到达时排队逐个处理。

---

## Plan / Diff 审查闭环

对标 Codex 的 review 闭环：

- **Plan 面板**：右侧标签页实时渲染 `PlanStore` 的条目状态（pending ○ / in_progress ◐ / completed ● / cancelled ⊘）与进度条；`done` 事件后自动刷新。桌面端只做展示，规划与执行由引擎驱动。
- **Diff 面板**：`GetSessionDiff` 在 workDir 执行 `git status --porcelain` + `git diff HEAD`（--stat + patch），前端按 `diff --git` 切分为每文件折叠块，+/- 行着色，未跟踪文件单独列出。一期语义是「整个 workDir 的未提交变更」（无 worktree 任务隔离；二期引入后 diff 将按任务分支精确圈定）。

---

## Seatbelt：macOS 原生沙箱（新后端）

参考 Codex 在 macOS 上的做法，新增 `sandbox.SeatbeltEnvironment`（`internal/sandbox/seatbelt.go`），实现既有的 `Environment` 接口：

- 每次 `RunBash` 以 `sandbox-exec -p <profile> bash -c <cmd>` 拉起子进程，profile 为 **deny-by-default**：`(deny default)` + `(import "system.sb")` + 全盘可读 + 进程执行/fork；
- **workspace-write** 档追加可写根（workDir / TMPDIR / ~/.harness9，全部经符号链接解析——macOS 的 /tmp、/var 是指向 /private 的软链，不解析会静默失效）与网络放行；
- **read-only** 档禁写禁网，适合只读探索任务；
- 文件工具（read_file/write_file）仍走宿主 IO + `safePath` 路径沙箱，与 Docker 后端的 bind-mount 语义一致。

与 Docker 后端的关系：Seatbelt 无容器生命周期（不经过 Manager、零守护进程依赖、秒启）。桌面端沙箱设置未指定时走 Docker 路径（`internal/appservice` 把 `""` / `"docker"` 当作 Docker；`SANDBOX_ENABLED=false` 时 bash 在本地执行）。需要 `sandbox-exec` 时在设置页选择 Seatbelt。Docker 提供更强的容器级硬隔离。定位是行为护栏而非对抗性安全边界（与项目 NetworkBlockedHosts 的威胁模型口径一致）。公开 Go SDK 与 `harness9-server` 不使用这些后端。

三处配套语义保证后端一致性：**子代理委派继承父环境**（Seatbelt 下子代理的基础工具显式共享父环境，杜绝"父会话被沙箱约束、委派出去却不受限"的扩权漏洞；Docker 后端仍由 Runner 为每个子代理创建独立容器）；**专属 system prompt 段**（`WithSeatbeltContext` 独立文案，如实告知"运行在真实 macOS、非 root、仅工作区可写"——绝不能复用 Docker 的 "root in Ubuntu、操作不影响真实系统" 文案）；**行为级 eval**（`sandbox_backend` 两用例经真实 sandbox-exec 断言放行与拒绝，拒绝方向以"文件不得落盘"的副作用为凭）。

桌面端设置持久化在 `~/.harness9/desktop/settings.json`（模型 / 权限模式 / 沙箱后端 / 最近工作目录）。生效时机：权限模式下次打开会话生效（会话栈重建时读取），模型与沙箱后端重启生效。API Key 仍由 workDir 的 `.env` 提供，不进设置文件。

---

## 会话管理

| 能力 | 实现 |
|------|------|
| 列表 | `memory.Manager.ListSessions`（updated_at 降序，含标题/消息数） |
| 新建 | 每次启动与「＋新建任务」都创建新会话 |
| 恢复 | `OpenSession` 重建会话栈 + 返回 `HistoryItem` 时间线 |
| 标题 | `sessions` 表新增 `title` 列（PRAGMA 探测 + ALTER TABLE 幂等迁移，旧库无损）；首条消息自动取首行截断 30 字符，点击侧栏铅笔可重命名 |
| 删除 | `DeleteSession` 级联清理消息/计划/offload 目录/压缩记录；运行中的会话禁止删除 |

---

## 构建与运行

```bash
# 依赖：Go 1.25.3+、Node.js 22、Xcode Command Line Tools、wails CLI
cd desktop
version="$(go list -m -f '{{.Version}}' github.com/wailsapp/wails/v2)"
go install "github.com/wailsapp/wails/v2/cmd/wails@${version}"
wails build
cd ..
(cd web && npm ci)
./scripts/package-sse-console.sh
open desktop/build/bin/harness9.app
```

开发模式（前端热更新）：`cd desktop && wails dev`。

运行时日志写入 `~/.harness9/desktop/logs/app.log`（stdlib log 全量重定向，规避 GUI 进程 stderr 不可见的问题）。

---

## 测试

- `internal/appservice` 单元测试：会话生命周期、事件泵（含审批并发场景：允许 + 白名单持久化、拒绝 + 反馈回传）、`historyToItems` 归并、git diff 采集、设置读写、权限模式互转；
- `internal/sandbox/seatbelt_test.go`：真实 `sandbox-exec` 冒烟（workspace-write 可写 workDir / 越界写入被拒 / read-only 禁写禁网 / 网络分档），非 darwin 自动跳过；
- 既有引擎与 eval 黄金数据集零回退。

---

## 实现参考

| 框架 | 借鉴点 |
|------|--------|
| OpenAI Codex | app-server 分层（core → service → 多客户端）、审批策略与沙箱策略分离、macOS Seatbelt 沙箱、diff review 闭环、Thread 标题/持久化/resume |
| Claude Code | 四选项审批交互（允许/总是允许/拒绝/拒绝并反馈）、工具卡片信息密度 |
| Wails v2 | Go 单语言桌面壳、进程内绑定、WKWebView 打包 |
