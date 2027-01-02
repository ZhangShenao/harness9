# 命令执行与沙箱

先确认各入口在哪里运行 bash，再为 macOS 桌面端选择 Docker、Seatbelt 或本地执行。

内嵌 SSE 控制台使用独立的服务端进程。工作台的沙箱和只读工具限制仅适用于工作台会话。

| 入口 | 内置 bash |
|---|---|
| 公开 Go SDK（`WithDefaultTools`） | 本地进程。SDK 没有沙箱选项。 |
| `harness9-server` | 本地进程。服务注册的是同一套未加沙箱的工具。 |
| macOS 桌面端，沙箱设置未指定 | Docker；若 `SANDBOX_ENABLED=false` 则在本地执行。 |
| macOS 桌面端，选中 Seatbelt | `sandbox-exec`。 |

桌面端 Docker 后端启用时，bash 在容器内执行，并带有 Capability 丢弃与资源配额。工具接口保持不变。

这对 SDK 或 server 嵌入方式不构成安全保证。调用方需要自己约束工具与工作目录。

---

## 为什么需要 Sandbox？

公开 SDK 与 `harness9-server` 的工具（bash、read_file 等）直接在宿主进程中执行，没有容器级隔离。桌面端可以在以下场景加上更强隔离：

- Agent 执行不受信任的代码或脚本
- 多用户共享同一台机器
- 本地工作台需要资源配额

---

## 快速启动

Sandbox 作用于 macOS 桌面端（`internal/appservice` → `internal/engine`）。启动 `harness9-server` 不会启用 Docker 或 Seatbelt。

```bash
# 1. 确认 Docker 已运行
docker info

# 2. 保持 SANDBOX_ENABLED 未设置（只有显式写成 false 才关闭）
#    SANDBOX_ENABLED=false 时，桌面端 bash 在本地执行。

# 3. 启动桌面端
cd desktop && wails build && open build/bin/harness9.app
```

桌面端沙箱生效后，会展示 SandboxBadge（运行中 / 启动中 / 失败）。

---

## 架构设计

### 整体结构

```
internal/sandbox/
├── config.go              # SandboxConfig（从环境变量读取）
├── environment.go         # Environment 接口
├── local_environment.go   # LocalEnvironment（Sandbox 关闭时默认）
├── docker_environment.go  # DockerEnvironment（docker exec 路由）
├── container.go           # Container 五状态生命周期状态机
└── manager.go             # Manager（并发 Sandbox 管理）
```

### Environment 接口

```go
type Environment interface {
    RunBash(ctx context.Context, cmd, workDir string) (string, error)
    ReadFile(ctx context.Context, path string) ([]byte, error)
    WriteFile(ctx context.Context, path string, data []byte) error
    ID() string
    Close(ctx context.Context) error
}
```

两个实现：
- **LocalEnvironment**：进程级。`SANDBOX_ENABLED=false` 时使用；公开 SDK 与 `harness9-server` 始终走这条路径。行为与未加沙箱时一致。Unix 上 `RunBash` 将命令放入独立进程组，ctx 取消或超时时终止整组；正常完成不误杀后台进程。Windows 取消时仍只终止直接 bash 进程。
- **DockerEnvironment**：容器级，`bash` 命令通过 `docker exec` 路由进容器，文件读写通过 bind mount 与容器共享

### 工具路由

```
LLM 发起 ToolCall "bash"
  → BashTool.Execute(ctx, args)
      ├── env == nil → exec.Command("bash", "-c", cmd)    [Sandbox 关闭]
      └── env != nil → env.RunBash() → docker exec …      [Sandbox 开启]
```

文件工具（read_file / write_file / edit_file）通过 bind mount 共享 workDir，在宿主机侧直接操作，与容器内视图一致。

git_status / git_diff 同样经 `env.RunBash()` 在沙箱内执行 git，参数与宿主机路径相同；沙箱内没有 git（默认镜像 `ubuntu:22.04` 未预装）时返回错误，不回退到宿主机。在 Linux 宿主机上，容器用户（root）并不拥有 bind mount 进来的仓库，因此镜像的系统级 git 配置须信任该工作区（`safe.directory`）；容器只能看到 workDir，git 目录位于 workDir 之外的仓库（工作区是仓库子目录、linked worktree 或子模块）无法被找到。

list_tree 与文件工具一样在宿主机侧遍历目录，并经同一沙箱 git 路径查询哪些条目被 `.gitignore` 忽略。该 git 调用失败（沙箱内没有 git，或 workDir 不是仓库）、超过 10 秒或输出超过 4 MiB 时，它不按 `.gitignore` 过滤并在输出中注明，不回退到宿主机执行 git。

### Container 生命周期

```
         创建请求
            ↓
        [Pending]     ← docker run 已发出，等待就绪
            ↓ docker inspect Running=true
        [Running]     ← 接受工具调用
            ↓ Close() / Agent 退出
       [Stopping]     ← docker stop -t 5
            ↓
      [Terminated]    ← docker rm 完成

   任意状态 → [Failed]  ← docker 命令报错 / 超时
```

### Manager：并发 Sandbox 管理

```
Manager（单例）
  ├── Create(ctx, workDir)   → Container + DockerEnvironment
  ├── Destroy(ctx, id)       → 停止并移除指定 Container
  ├── DestroyAll(ctx)        → 并发停止所有 Container（defer 退出时调用）
  ├── ReapOrphans(ctx)       → 清理崩溃遗留的孤儿容器（启动时调用一次）
  └── ListAll()              → []SandboxInfo 只读快照（桌面端SandboxBadge 数据源）
```

---

## 安全加固

每个容器以以下参数启动，参考 HermesAgent DockerEnvironment 安全标准：

| 参数 | 值 | 作用 |
|------|-----|------|
| `--cap-drop all` | — | 丢弃所有 Linux Capabilities |
| `--cap-add DAC_OVERRIDE` | — | 文件权限绕过（包管理器写入所需） |
| `--cap-add SETUID` | — | 允许 apt-get 降权到 `_apt` 用户 |
| `--cap-add SETGID` | — | 允许 apt-get 切换组（与 SETUID 配合） |
| `--security-opt no-new-privileges:true` | — | 禁止 setuid 特权提升 |
| `--pids-limit` | 256 | 防 fork bomb |
| `--tmpfs /tmp` | 256m,nosuid,noexec,nodev | 临时目录隔离 |
| bind mount | `workDir` | 宿主机与容器共享工作目录 |

---

## 并发隔离模型

每个 Agent（包括 Sub-Agent）拥有独立的 Sandbox 容器：

```
主 Agent Sandbox（main）
  ├── workDir bind mount
  └── 独立进程空间、独立 tmpfs

Sub-Agent A Sandbox（sub-1）           ← 任务启动时 Create，结束时 Destroy
Sub-Agent B Sandbox（sub-2）           ← 独立容器，互不影响
```

**安全约束**：子代理 Sandbox 继承父 Manager 的配置（同镜像、同资源限制），不可扩权。

---

## 桌面端 SandboxBadge

有活跃 Sandbox 时，桌面端状态区展示 SandboxBadge：运行中、启动中、已停止或失败。状态来自 `Manager.ListAll()`，失败时同时给出降级提示。

---

## Seatbelt 后端（macOS 原生沙箱）

除 Docker 外，harness9 还提供 macOS 原生的 Seatbelt 后端（`internal/sandbox/seatbelt.go`，对标 OpenAI Codex 的 macOS 沙箱实现）：每次 `RunBash` 通过 `sandbox-exec -p <profile>` 以 **deny-by-default** profile 拉起子进程，无容器生命周期、零守护进程依赖、秒级启动。`sandbox-exec` 同样运行在独立进程组中，ctx 取消或超时时终止整组。

两档策略：

| 档位 | 写入 | 网络 | 适用场景 |
|------|------|------|---------|
| `read-only` | 全盘禁写 | 禁止 | 只读探索、代码审查类任务 |
| `workspace-write`（默认） | workDir / TMPDIR / ~/.harness9 可写（符号链接已解析） | 允许 | 常规编码任务 |

```go
env := sandbox.NewSeatbeltEnvironment(workDir, sandbox.SeatbeltWorkspaceWrite)
```

定位是行为护栏而非对抗性安全边界（与 `SANDBOX_BLOCKED_HOSTS` 同一口径）；需要硬隔离的场景仍应使用 Docker 后端。桌面客户端只在设置里选中 Seatbelt 时使用该后端。沙箱设置未指定时走 Docker 路径。详见 [Desktop App](desktop-app.md)。

---

## bubblewrap 后端（Linux 原生沙箱）

`internal/sandbox/bwrap_linux.go` 用 [bubblewrap](https://github.com/containers/bubblewrap) 执行每次 `RunBash`：整个文件系统只读挂载，命令运行在独立的 mount、PID、IPC、UTS namespace 中，无容器、无守护进程。策略档位与 Seatbelt 一致：

| 档位 | 写入 | 网络 |
|------|------|------|
| `read-only` | 全部禁止；同时遮住 `/run`，使其中的 `docker.sock` 等控制 socket 不可达 | 禁止 |
| `workspace-write`（默认） | workDir / TMPDIR / `~/.harness9`（仅当已存在） | 允许 |

通过 `SANDBOX_BACKEND=bwrap`（设置文件未指定后端时生效）或设置项 `sandbox_backend: "bwrap"` 启用。它与其他后端作用于同一入口（`internal/appservice`）；`harness9-server` 与公开 SDK 仍在无沙箱的本地进程中执行 bash。

```go
env, err := sandbox.NewBwrapEnvironment(ctx, workDir, sandbox.BwrapWorkspaceWrite)
```

构造函数会试运行一次：未安装 `bwrap` 或系统限制了非特权 user namespace（例如 Ubuntu 24.04 的 AppArmor）时返回 `ErrBwrapUnavailable`，应用降级为本地执行，并显示带原因的降级标记。

工作区路径在创建环境时解析一次并固定。若配置的路径指向了别处或目录被调包，`RunBash` 返回 `ErrBwrapWorkDirChanged`。有意移动工作区后请重启 harness9。检查发生在每条命令执行之前，无法防住后台进程在检查与挂载之间调换父目录。

与 Seatbelt 相同，它是行为护栏而非安全边界：全盘可读，`/run` 之外的 Unix socket 仍可连接。

---

## 配置参数

| 环境变量 | 默认值 | 说明 |
|---------|--------|------|
| `SANDBOX_ENABLED` | 未设置即为启用，只有写成 `false` 才关闭 | 桌面端 Docker 后端是否可以启动。不会给公开 SDK 或 `harness9-server` 加沙箱。 |
| `SANDBOX_IMAGE` | `ubuntu:22.04` | 容器镜像 |
| `SANDBOX_CPUS` | `1.0` | CPU 限制（docker --cpus） |
| `SANDBOX_MEMORY` | `512m` | 内存限制（docker --memory） |

在 `.env` 文件中设置：

```bash
SANDBOX_ENABLED=true
SANDBOX_IMAGE=ubuntu:22.04
SANDBOX_MEMORY=1g
```

---

## 孤儿容器回收

harness9 用 `label=harness9=1` 标记所有管理的容器。进程意外崩溃后，残留容器在下次启动时由 `Manager.ReapOrphans()` 自动清理：

```bash
# 等价操作（harness9 内部执行）
docker ps -a --filter label=harness9=1 --filter status=exited --format {{.ID}} | xargs docker rm
```

---

## 实现参考

Sandbox 系统参考了主流框架的最佳实践：

| 框架 | 借鉴点 |
|------|--------|
| HermesAgent | Docker 安全加固参数（cap-drop/no-new-privileges/pids-limit/tmpfs）、孤儿容器回收 |
| OpenHarness | path_validator 路径校验 |
| OpenSandbox | 七状态生命周期模型（简化为五状态）、execd 通信模式（简化为 docker exec） |

详见 [Sandbox 系统设计规格](https://github.com/ZhangShenao/harness9/blob/master/docs/%E8%AE%BE%E8%AE%A1%E8%A7%84%E6%A0%BC/2026-06-05-sandbox-design.md) 和 [调研报告](https://github.com/ZhangShenao/harness9/blob/master/docs/%E6%8A%80%E6%9C%AF%E8%B0%83%E7%A0%94/sandbox-design-research.md)。
