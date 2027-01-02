# 工具调用

从注册到并发执行，追踪一次工具调用，了解错误如何传回模型。

内置 Bash 通过注册表返回命令状态。非零退出和超时产生 `IsError=true` 的观察结果，模型仍能继续修正。

## 概述

Tool Calling 是 harness9 Agent 框架的核心能力之一，使 LLM 能够通过结构化的函数调用与外部环境交互。本文档详细描述工具调用系统的架构设计、数据流、关键接口和实现细节。

## 架构总览

```
┌─────────────────────────────────────────────────────────────┐
│                        Agent Engine                         │
│                                                             │
│  ┌──────────┐    ToolCall[]    ┌─────────────────────────┐  │
│  │          │ ──────────────► │                          │  │
│  │  LLM     │                  │   Tool Registry          │  │
│  │ Provider │ ◄────────────── │                          │  │
│  │          │    ToolResult[]  │  ┌──────┐ ┌──────┐      │  │
│  └──────────┘                  │  │bash  │ │read  │ ...  │  │
│       │                        │  │Tool  │ │file  │      │  │
│       │ Message                │  └──────┘ └──────┘      │  │
│       │ (ToolCalls)            └─────────────────────────┘  │
│       │                                                   │
│       ▼                                                   │
│  ┌──────────────────────────────────────────┐             │
│  │          Context History                  │             │
│  │  [system] → [user] → [assistant+TC] →   │             │
│  │  [observation] → [assistant] → ...        │             │
│  └──────────────────────────────────────────┘             │
└─────────────────────────────────────────────────────────────┘
```

## 核心数据流

一次完整的 Tool Calling 周期由以下步骤组成：

```
1. LLM 生成响应，包含 ToolCalls
2. Engine 检测到 ToolCalls，并发执行每个工具
3. 每个 工具调用 返回 ToolResult
4. ToolResult 转换为 Observation 消息 (Role=user, ToolCallID=xxx)
5. Observation 注入 Context History
6. 进入下一轮 LLM 调用
```

时序图：

```
Engine                LLMProvider           Registry            BaseTool
  │                       │                     │                   │
  │  Generate(msgs,tools) │                     │                   │
  │──────────────────────►│                     │                   │
  │  Message{ToolCalls}   │                     │                   │
  │◄──────────────────────│                     │                   │
  │                       │                     │                   │
  │  Execute(call)        │                     │                   │
  │─────────────────────────────────────────────►│                   │
  │                       │                     │  Execute(ctx,args)│
  │                       │                     │──────────────────►│
  │                       │                     │  (string, error)  │
  │                       │                     │◄──────────────────│
  │  ToolResult           │                     │                   │
  │◄─────────────────────────────────────────────│                   │
  │                       │                     │                   │
  │  [Observation → ctx]  │                     │                   │
  │  Generate(msgs,tools) │                     │                   │
  │──────────────────────►│                     │                   │
```

## 核心类型定义

### 工具调用请求 — ToolCall

```go
type ToolCall struct {
    ID        string          // LLM 分配的唯一标识符，用于关联请求和结果
    Name      string          // 目标工具名称（如 "bash", "read_file"）
    Arguments json.RawMessage // 原始 JSON 参数，延迟反序列化
}
```

**设计决策**：`Arguments` 使用 `json.RawMessage` 而非 `map[string]interface{}`，将解析责任推迟到具体工具实现。这避免了引擎层的过早类型断言，也允许工具接受任意 JSON 结构作为输入。

### 工具执行结果 — ToolResult

```go
type ToolResult struct {
    ToolCallID string // 关联原始 ToolCall.ID
    Output     string // 工具执行的 stdout 或错误信息
    IsError    bool   // 标记执行是否失败
}
```

**关键设计**：`IsError` 字段使引擎能够将失败信息回传给 LLM，触发自愈（self-healing）行为 — 例如 LLM 可以修正命令语法后重试。

### 工具定义 — ToolDefinition

```go
type ToolDefinition struct {
    Name        string      // 工具唯一标识符
    Description string      // 自然语言描述，供 LLM 理解工具用途
    InputSchema interface{} // JSON Schema 描述参数格式
}
```

**设计决策**：`InputSchema` 使用 `interface{}` 而非具体类型，因为不同 LLM SDK 对参数格式的要求不同：
- OpenAI SDK 要求 `shared.FunctionParameters`（即 `map[string]interface{}`）
- Anthropic SDK 要求分离的 `Properties` + `Required` 字段

各 Provider 实现负责将 `interface{}` 转换为 SDK 要求的格式。

## 关键接口

### BaseTool — 工具实现契约

```go
type BaseTool interface {
    Name() string
    Definition() schema.ToolDefinition
    Execute(ctx context.Context, args json.RawMessage) (string, error)
}
```

| 方法 | 职责 |
|------|------|
| `Name()` | 返回工具在 Registry 中的唯一标识符 |
| `Definition()` | 返回工具的元信息（描述、参数 Schema），供 LLM 理解 |
| `Execute()` | 执行工具逻辑，接收原始 JSON 参数，返回文本输出 |

### Registry — 工具注册中心

```go
type Registry interface {
    Register(tool BaseTool)
    GetAvailableTools() []schema.ToolDefinition
    Execute(ctx context.Context, call schema.ToolCall) schema.ToolResult
}
```

| 方法 | 职责 |
|------|------|
| `Register()` | 注册工具到注册表，重复名称会覆盖并打印警告 |
| `GetAvailableTools()` | 返回所有已注册工具的 ToolDefinition 列表，传递给 LLM |
| `Execute()` | 根据 ToolCall.Name 查找工具并执行，返回 ToolResult |

### LLMProvider — 模型提供者接口

```go
type LLMProvider interface {
    Generate(ctx context.Context, messages []schema.Message, availableTools []schema.ToolDefinition) (*schema.Message, *schema.Usage, error)
    GenerateStream(ctx context.Context, messages []schema.Message, availableTools []schema.ToolDefinition) (<-chan schema.StreamChunk, error)
}
```

`availableTools` 为 `nil` 时表示不提供工具（Thinking 阶段），为空切片 `[]` 和 `nil` 的语义不同：
- `nil`：不传递 tools 参数给 API（模型不调用工具）
- `[]`：传递空 tools 数组（理论上不常见，但引擎使用 `nil` 表示 Thinking）

`Generate` 返回 `*schema.Usage`（含 `InputTokens` 和 `OutputTokens`），供引擎更新客户端 token 用量展示。`GenerateStream` 在 `StreamChunkDone` 中通过 `Usage` 字段返回实际用量。

## 并发执行模型

引擎通过 `executeToolsConcurrently` 并发执行同一 Turn 中的所有 ToolCall：

```go
func (e *AgentEngine) executeToolsConcurrently(ctx context.Context, turn int, toolCalls []schema.ToolCall) []schema.ToolResult {
    results := make([]schema.ToolResult, len(toolCalls))
    var wg sync.WaitGroup

    for i, toolCall := range toolCalls {
        wg.Add(1)
        go func(idx int, tc schema.ToolCall, currentTurn int) {
            defer wg.Done()

            toolCtx := ctx
            var cancel context.CancelFunc
            if e.ToolTimeout > 0 {
                toolCtx, cancel = context.WithTimeout(ctx, e.ToolTimeout)
                defer cancel()
            }

            results[idx] = e.registry.Execute(toolCtx, tc)
        }(i, toolCall, turn)
    }

    wg.Wait()
    return results
}
```

**关键设计点**：

1. **预分配 + 索引写入**：`results` 切片在 goroutine 启动前预分配，每个 goroutine 通过索引 `idx` 写入对应位置，避免竞态条件。

2. **独立超时控制**：每个工具获得独立的 `context.WithTimeout` 子上下文。一个工具超时不影响其他工具执行，仅将当前工具标记为失败。

3. **WaitGroup 同步**：所有工具执行完毕后才统一将结果注入 Observation，保证消息顺序与 ToolCalls 一致。

## 日志系统

工具调用过程通过**块状结构化日志**（Block-Style Structured Logs）输出。设计目标：

1. **可读性（Readability）**：换行原样保留，多行命令输出不再以字面 `\n` 形式出现。
2. **结构化（Structure）**：参数 JSON 关闭 HTML escape 并按需 pretty-print；输出加 `│ ` 前缀竖线形成"信息块"。
3. **可扫描（Scannability）**：首行保留 single-line 头部，`grep "工具启动"` 等关键字仍可定位。

### 工具启动 — 短参数（≤ 80 字节，单行内联）

```
2026/04/29 15:11:30 [engine] Turn 1 │ 工具启动 │ tool=bash id=call_xyz
        arguments: {"command":"go version && pwd && ls -la"}
```

### 工具启动 — 长参数（pretty-print）

```
2026/04/29 15:11:30 [engine] Turn 1 │ 工具启动 │ tool=write_file id=call_abc
        arguments:
          {
            "path": "src/main.go",
            "content": "package main\n\nimport \"fmt\"\n..."
          }
```

### 工具完成 — 多行输出（带 `│ ` 前缀）

```
2026/04/29 15:11:30 [engine] Turn 1 │ 工具完成 │ tool=bash id=call_xyz status=ok bytes=1363 (truncated to 512)
        output:
        │ go version go1.25.3 darwin/arm64
        │ /Users/zsa/Desktop/harness/harness9
        │ total 9456
        │ drwxr-xr-x@ 22 zsa  staff      704  4月 29 15:09 .
```

### 工具失败

```
2026/04/29 15:11:30 [engine] Turn 1 │ 工具失败 │ tool=bash id=call_xyz status=error bytes=42
        output:
        │ command not found: foo
```

### 关键实现细节

- **JSON HTML-Escape 关闭**：使用 `json.NewEncoder.SetEscapeHTML(false)`，避免 `&&` 被转义成 `\u0026\u0026`。
- **截断阈值 `MaxOutputLen = 512`**：日志中单条输出超出会被截断（UTF-8 安全，不会切断多字节字符），header 携带 `(truncated to N)` 提示。
- **续行缩进 `Indent = 8 空格`**：所有续行使用同一缩进，视觉对齐。
- **Inline 阈值 `argInlineThreshold = 80`**：JSON 压缩后小于此长度直接单行展示。

### 日志覆盖节点

| 阶段 | 日志内容 |
|------|---------|
| 引擎启动 | workdir、thinking 模式、maxTurns、toolTimeout |
| Turn 开始 | 当前 Turn 数、上下文消息数量 |
| Phase 1 (Thinking) | 禁用工具的 LLM 调用 |
| Phase 2 (Action) | 恢复工具的 LLM 调用 |
| 工具启动 | 工具名称、ID、**结构化 JSON 参数**（短=内联 / 长=多行） |
| 工具完成/失败 | 工具名称、ID、status、字节数、**多行块状输出** |
| Observation 注入 | 消息数量变化 |
| 循环结束 | 总 Turn 数、最终消息数 |

## Provider 适配层

### OpenAI 兼容适配器

**文件**：`internal/provider/openai.go`

**类型转换规则**：

| schema 类型 | OpenAI SDK 类型 |
|-------------|----------------|
| `RoleSystem` | `openai.SystemMessage` |
| `RoleUser` (无 ToolCallID) | `openai.UserMessage` |
| `RoleUser` (有 ToolCallID) | `openai.ToolMessage` |
| `RoleAssistant` | `ChatCompletionAssistantMessageParam` |
| `ToolDefinition` | `ChatCompletionFunctionTool` |

**环境变量**：
- `OPENAI_API_KEY`：API 认证密钥（必需）
- `OPENAI_BASE_URL`：API 端点基址（必需，支持 OpenRouter 等兼容服务）

### Anthropic 兼容适配器

**文件**：`internal/provider/anthropic.go`

**与 OpenAI 适配器的关键差异**：

| 差异点 | OpenAI | Anthropic |
|--------|--------|-----------|
| System Prompt | 在 messages 数组中 | 作为独立参数 `params.System` |
| 工具结果 | `ToolMessage(content, toolCallID)` | `ToolResultBlock(toolCallID, content, isError)` |
| 工具调用参数 | 原始 JSON 字符串 | 反序列化为 `map[string]interface{}` |
| MaxTokens | 可选 | **必需**参数 |
| 工具定义 Schema | 完整 JSON Schema | 分离的 `Properties` + `Required` |

**环境变量**：
- `ANTHROPIC_API_KEY`：API 认证密钥（必需）
- `ANTHROPIC_BASE_URL`：API 端点基址（必需）

## 已实现的工具

harness9 内置的基础工具覆盖文件 I/O、Shell 命令执行、只读 git 查询与目录列表的最小可用集（Minimum Viable Toolset）：

| 工具 | 文件 | 主要能力 | 沙箱保护 |
|------|------|---------|---------|
| `read_file`  | `internal/tools/read_file.go`  | 读取工作区文件内容 | ✅ safePath 校验 |
| `write_file` | `internal/tools/write_file.go` | 创建/覆盖工作区文件 | ✅ safePath 校验 |
| `edit_file`  | `internal/tools/edit_file.go`  | 精确文本替换（多级模糊匹配） | ✅ safePath 校验 |
| `bash`       | `internal/tools/bash.go`       | 执行任意 bash 命令  | ❌ YOLO 哲学，不做命令白名单 |
| `git_status` | `internal/tools/git_status.go` | 只读查看 git 状态（`--porcelain=v1 --branch`，路径相对仓库根目录） | ⚠️ 只读加固，拒绝指向 workDir 之外的 .git 文件或 core.worktree（并非完整边界）；未启用沙箱时在宿主机运行，启用沙箱时以相同参数在沙箱内运行（沙箱内需有 git，否则报错，不回退到宿主机） |
| `git_diff`   | `internal/tools/git_diff.go`   | 只读查看未暂存/已暂存差异，可选 `path`（路径相对 workDir） | ⚠️ safePath 校验 + 同上 |
| `list_tree`  | `internal/tools/list_tree.go`  | 只读列出目录树，可选 `path`、`max_depth`（默认 3）、`max_entries`（默认 200）；按名称排序，跳过 `.git` 与常见构建/依赖目录，有 git 时隐藏被 `.gitignore` 忽略的条目 | ✅ safePath 校验，解析符号链接后仍须在 workDir 内，符号链接只列出不进入；`.gitignore` 查询与 `git_status` 共用只读 git 执行加固（启用沙箱时在沙箱内执行），git 查询失败（没有 git 或不在仓库内）、超过 10 秒或输出超过 4 MiB 时不按 `.gitignore` 过滤并在输出中注明 |

### 共享安全模块：safePath（路径沙箱）

**文件**：`internal/tools/safe_path.go`

`read_file` 与 `write_file` 共用一份路径校验逻辑：

```go
func safePath(workDir, inputPath string) (string, error)
```

实现要点：
- `filepath.Join(workDir, inputPath)` 拼接后通过 `filepath.Abs` 规范化
- 校验绝对路径必须以 `workDir + PathSeparator` 为前缀（防止 `/project-evil` 被误判为 `/project` 子路径）
- 任何含 `../` 逃逸的路径返回错误，由 Registry 包装为 `IsError=true` 的 `ToolResult` 回传给 LLM

**为什么独立成文件**：避免 `read_file` 与 `write_file` 中复制相同安全代码，使任何后续策略调整（如黑名单、ACL、审计日志）只需修改一处。

### read_file — 文件读取工具

**文件**：`internal/tools/read_file.go`

| 属性 | 值 |
|------|-----|
| 名称 | `read_file` |
| 参数 | `path` (string, 必需) — 相对工作区的文件路径 |
| 输出 | 文件内容文本 |
| 截断策略 | 超过 `maxReadLen = 8192` 字节时截断并附加提示信息 |

**安全措施**：
- 路径通过共享 `safePath` 校验（沙箱边界 / Sandbox Boundary）
- 使用 `io.LimitReader(file, maxReadLen+1)` 限制单次读取量，防止超大文件占用上下文窗口（Context Window）
- `+1` 字节用于检测是否真的发生了截断

### write_file — 文件写入工具

**文件**：`internal/tools/write_file.go`

| 属性 | 值 |
|------|-----|
| 名称 | `write_file` |
| 参数 | `path` (string, 必需) — 相对工作区的文件路径<br>`content` (string, 必需) — 要写入的完整文件内容 |
| 输出 | `成功将 N 字节写入到文件: <path>` |
| 写入语义 | 覆盖写入（Overwrite），目标已存在时直接替换 |
| 文件权限 | 0644 |

**安全 / 鲁棒性**：
- 路径通过共享 `safePath` 校验，与 `read_file` 安全策略一致
- 父级目录不存在时通过 `os.MkdirAll(filepath.Dir(fullPath), 0755)` 自动创建（Auto-Mkdir），避免 LLM 因 ENOENT 反复试错
- LLM 需自行决定是否先 `read_file` 检查再 `write_file` 覆盖，框架不做版本控制 / 备份

### edit_file — 文件编辑工具（多级模糊匹配）

**文件**：`internal/tools/edit_file.go`

| 属性 | 值 |
|------|-----|
| 名称 | `edit_file` |
| 参数 | `path` (string, 必需) — 相对工作区的文件路径<br>`source_text` (string, 必需) — 待匹配的原始文本片段<br>`target_text` (string, 必需) — 替换后的新文本 |
| 输出 | `成功修改文件: <path>` |
| 写入语义 | 覆盖写入（Overwrite），仅替换匹配到的文本区域 |

**多级模糊匹配算法（Multi-Level Fuzzy Matching）**：

edit_file 的核心竞争力在于四级容错机制（Four-Level Fallback Pipeline），逐级降级容忍 LLM 输出中的格式偏差：

```
L1 — 精确匹配（Exact Match）
    sourceText 在原始内容中精确出现一次，直接替换。
    这是最高效、最安全的匹配方式。

L2 — 换行符归一化匹配（Line Ending Normalization）
    将 \r\n 统一为 \n 后再匹配，兼容跨平台文件格式。
    替换后自动保留原始文件的换行风格（\r\n / \n）。

L3 — 整体首尾去空匹配（Trimmed Match）
    去除 sourceText 两端的空白字符后匹配，容忍 LLM 产生多余空白。

L4 — 逐行去缩进匹配（Line-by-Line Indent-Agnostic Matching）
    逐行去除首尾空白后滑动窗口匹配，容忍缩进差异（空格 vs Tab）。
    这是最后的容错防线，匹配成功后用 targetText 替换整个匹配块。
```

**唯一性校验（Uniqueness Guard）**：所有四个级别的匹配结果必须是唯一的（count == 1）。多匹配时返回明确错误，要求 LLM 提供更多上下文代码以精确定位，避免错改误删。

**换行风格保留**：L2-L4 的替换操作在 `normalizedContent`（\r\n → \n）上执行，写入前根据原始内容是否包含 `\r\n` 自动恢复换行风格，确保跨平台兼容。

**安全 / 鲁棒性**：
- 路径通过共享 `safePath` 校验，与 `read_file` / `write_file` 安全策略一致
- 文件不存在或 JSON 参数解析失败时返回明确错误，引导 LLM 自愈重试
- 不自动创建父目录（与 write_file 不同），要求目标文件已存在

### bash — Shell 命令执行工具

**文件**：`internal/tools/bash.go`

| 属性 | 值 |
|------|-----|
| 名称 | `bash` |
| 参数 | `command` (string, 必需) — 要执行的 bash 命令；`timeout_secs` (int, 可选) — 单次调用的超时秒数 |
| 输出 | `stdout` 与 `stderr` 的合并内容 |
| 默认超时 | `defaultBashTimeout = 120s`；单次可通过 `timeout_secs` 放宽（上限 `maxBashTimeout = 600s`），与父 context 取先到者 |
| 截断阈值 | 超过 `maxOutputLen = 16000` 字节时截断（保留首尾：头部约 1/3 + 尾部约 2/3，UTF-8 安全） |

**关键设计哲学**：
- **YOLO 哲学（Trust-the-LLM）**：不限制可执行命令的种类，把所有判断与决策权完全交给大模型，不做白/黑名单。
- **执行方式**：通过 `bash -c <command>` 包裹，支持管道 `|`、逻辑与/或 `&& ||`、环境变量、重定向等复杂 Shell 语法。
- **错误原样回传（Self-Correction Loopback）**：命令以非零退出码结束时，**仍返回 `(string, nil)`**，把错误内容（含 `exit status N`）作为可读文本回传给 LLM，触发自愈（Self-Healing）重试，而非中断 agent loop。
- **时间预算（Time Budgeting）**：引擎层 `ToolTimeout` + 工具内 `defaultBashTimeout`（120s，可经 `timeout_secs` 放宽至 600s）双重保险，防止 `top` / `tail -f` / Web 服务器等阻塞型命令卡死引擎。
- **取消与超时清理**：本地路径在 Unix 上将 `bash -c` 放入独立进程组；ctx 取消或命令超时会 `SIGKILL` 整个进程组，避免后台子进程变成孤儿。命令正常结束时不杀后台进程。Windows 无 POSIX 进程组，取消时仍只终止直接 bash 进程。
- **空命令保护**：`command == ""` 时直接返回 `Error: 命令为空字符串`，不调用 `exec`。

**为什么不做沙箱**：bash 工具本质上提供完整 shell 访问，加 `cd /` 即可逃逸 `workDir`，做"半沙箱"反而给安全制造假象。如需路径安全请使用 `read_file` / `write_file`。

### 注册示例

```go
registry := tools.NewRegistry()
registry.Register(tools.NewReadFileTool(workDir))
registry.Register(tools.NewWriteFileTool(workDir))
registry.Register(tools.NewEditFileTool(workDir))
registry.Register(tools.NewBashTool(workDir))
```

## 扩展指南

### 添加新工具

1. 在 `internal/tools/` 下创建新文件（如 `write_file.go`）
2. 实现 `BaseTool` 接口的三个方法
3. 在 `cmd/harness9-server/main.go` 或 `internal/appservice/assembly.go` 中注册：

```go
writeTool := tools.NewWriteFileTool(workDir)
registry.Register(writeTool)
```

### 添加新 Provider

1. 在 `internal/provider/` 下创建新文件（如 `google.go`）
2. 实现 `LLMProvider` 接口的 `Generate` 方法
3. 负责 schema 类型到 SDK 类型的转换
4. 在 `main.go` 中替换 Provider 初始化

### 添加工具中间件

当前 Registry 的 `Execute` 方法直接调用工具。如需添加中间件能力（日志、权限校验、速率限制），可在 `registryImpl.Execute` 中包装调用链：

```go
func (r *registryImpl) Execute(ctx context.Context, call schema.ToolCall) schema.ToolResult {
    // 前置中间件：权限校验、日志、限流
    if !r.isAllowed(call.Name) {
        return schema.ToolResult{...}
    }

    output, err := tool.Execute(ctx, call.Arguments)

    // 后置中间件：结果转换、审计日志
    return schema.ToolResult{...}
}
```

## 设计决策记录

### 1. 为什么 ToolCall.Arguments 使用 json.RawMessage？

延迟反序列化将类型安全责任交给具体工具实现。引擎不需要知道每个工具的参数结构，降低了耦合度。同时避免了 `map[string]interface{}` 在嵌套结构中的类型断言复杂性。

### 2. 为什么 ToolResult 使用 string 而非 interface{}？

LLM 的工具结果通过文本通道传递。无论工具输出是命令行输出、文件内容还是错误信息，最终都以文本形式注入上下文。使用 `string` 简化了 Provider 适配层的实现。

### 3. 为什么 Observation 使用 RoleUser？

遵循 OpenAI 和 Anthropic 的 API 规范：工具执行结果以 user 角色消息回传，通过 `ToolCallID` 字段与原始请求关联。

### 4. 为什么支持并行 ToolCall？

主流 LLM（GPT-4、Claude）支持在单次响应中发出多个工具调用请求。并行执行显著减少总延迟，特别是当多个工具之间无依赖关系时（如同时读取多个文件）。

### 5. 为什么 IsError 字段很重要？

错误信息对 LLM 是有价值的上下文。当工具执行失败时，LLM 能够看到错误原因并尝试自愈 — 修正命令、调整参数或选择替代方案。这比静默失败或直接终止循环更具鲁棒性。

## 文件索引

| 文件 | 职责 |
|------|------|
| `internal/schema/message.go` | ToolCall、ToolResult、ToolDefinition 等核心类型定义 |
| `internal/tools/base.go` | BaseTool 接口定义 |
| `internal/tools/registry.go` | 工具注册表接口和实现 |
| `internal/tools/safe_path.go` | 共享路径沙箱校验（防 Path Traversal） |
| `internal/tools/safe_path_test.go` | 路径沙箱单元测试 |
| `internal/tools/read_file.go` | `read_file` 工具实现 |
| `internal/tools/write_file.go` | `write_file` 工具实现 |
| `internal/tools/edit_file.go` | `edit_file` 工具实现（多级模糊匹配替换） |
| `internal/tools/bash.go` | `bash` 工具实现 |
| `internal/tools/git_status.go` | `git_status` 工具实现与共享的只读 git 执行加固（runGit） |
| `internal/tools/git_diff.go` | `git_diff` 工具实现 |
| `internal/tools/git_sandbox.go` | 启用沙箱时经 `sandbox.Environment.RunBash` 执行 git（参数单引号转义） |
| `internal/tools/list_tree.go` | `list_tree` 工具实现 |
| `internal/provider/interface.go` | LLMProvider 接口定义 |
| `internal/provider/openai.go` | OpenAI 兼容 API 适配器 |
| `internal/provider/anthropic.go` | Anthropic 兼容 API 适配器 |
| `internal/provider/tool_call_accumulator.go` | OpenAI/Anthropic 共享的流式工具调用参数累积器 |
| `internal/provider/providertest/mock.go` | 测试用 Mock Provider（`_test` 编译单元，不进入生产二进制） |
| `internal/engine/agent_loop.go` | Agent 主循环编排器（Run + runLoop + emitter 定义）+ 块状日志格式化 |
| `internal/engine/tools_exec.go` | executeTools：同 Turn 多工具并发调度（信号量 + 每工具独立超时） |
| `internal/engine/stream.go` | 流式（Streaming）模式的 Tool Calling 编排 |
| `internal/engine/agent_loop_test.go` | 主循环单元测试 |
