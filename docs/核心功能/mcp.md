# MCP 工具集成技术方案

harness9 的 MCP 集成让 Agent 可以无缝调用任意遵循 [Model Context Protocol](https://modelcontextprotocol.io) 规范的外部工具服务器。MCP 工具以 `mcp__{server}__{tool}` 格式注入统一工具注册表，对 Engine 完全透明——并发执行、超时控制、错误回传等所有现有机制自动生效，不需要对核心循环改动一行。

---

## 架构总览

```
.mcp.json
    ↓ LoadConfig
Config（Servers map）
    ↓ Manager.Start（并发 goroutine，30s timeout/server，fail-soft）
    ↓ newTransport（stdio / http / streamable-http）
    ↓ Client.Connect（initialize → notifications/initialized → tools/list）
ServerStatus + ToolDetails
    ↓ sendNotify → appservice 事件桥 → 桌面端MCP 设置面板
    ↓ Manager.InjectTools（MCPToolAdapter per tool）
tools.Registry
    ↓ Engine.runLoop（LLM 调用携带完整工具列表）
LLM → ToolCall（mcp__context7__resolve_library_id）
    ↓ Registry.Execute → MCPToolAdapter.Execute
    ↓ Client.CallTool（tools/call JSON-RPC）
MCP Server → 工具结果 → Observation 注入上下文
```

---

## 配置（`.mcp.json`）

harness9 在每次启动时从项目根目录的 `.mcp.json` 加载 MCP 配置，文件不存在时静默忽略，不影响启动。

### 格式

```json
{
  "mcpServers": {
    "context7": {
      "command": "npx",
      "args": ["-y", "@upstash/context7-mcp"]
    },
    "remote-api": {
      "type": "http",
      "url": "https://api.example.com/mcp",
      "headers": {
        "Authorization": "Bearer YOUR_TOKEN"
      }
    },
    "remote-stream": {
      "type": "streamable-http",
      "url": "https://mcp.example.com/mcp",
      "headers": {
        "Authorization": "Bearer YOUR_TOKEN"
      }
    }
  }
}
```

### ServerConfig 字段

| 字段 | 类型 | 说明 |
|------|------|------|
| `type` | string | 传输类型：`"stdio"`、`"http"` 或 `"streamable-http"`；省略时根据 `command` / `url` 自动推断（有 URL 时仍推断为 `"http"`，以保持旧配置兼容） |
| `command` | string | stdio 服务器的可执行程序（如 `"npx"`, `"python"`）|
| `args` | []string | 命令行参数（如 `["-y", "@upstash/context7-mcp"]`） |
| `env` | []string | 注入子进程的额外环境变量（`"KEY=VALUE"` 格式） |
| `url` | string | HTTP 服务器地址（type=http 或 streamable-http 时必填） |
| `headers` | map | HTTP 请求头（如认证 Bearer Token） |

### 加载逻辑

```go
// internal/mcp/config.go
func LoadConfig(path string) (Config, error) {
    data, err := os.ReadFile(path)
    if os.IsNotExist(err) {
        return Config{Servers: make(map[string]ServerConfig)}, nil  // 静默返回空配置
    }
    // ...
}
```

文件不存在时返回空 `Config`，不报错——无 MCP 配置时 harness9 行为与引入前完全一致。

---

## 传输层（`internal/mcp/transport.go`、`internal/mcp/streamable_http.go`）

### Transport 接口

```go
type Transport interface {
    Start(ctx context.Context) error
    Send(ctx context.Context, method string, params json.RawMessage) (json.RawMessage, error)
    Notify(method string, params json.RawMessage) error
    Close() error
}
```

所有传输实现都满足此接口，Client 层对具体传输完全透明。

### StdioTransport（主力实现）

stdio 传输通过子进程的 stdin/stdout 实现 JSON-RPC 2.0 协议。每条消息是一行完整的 JSON（NDJSON），通过数字 ID 关联请求与响应。

**核心数据结构：**

```go
type StdioTransport struct {
    command string
    args    []string
    env     []string

    cmd  *exec.Cmd
    enc  *json.Encoder  // 写入 stdin（由 writeMu 保护）
    scan *bufio.Scanner // 读取 stdout

    writeMu sync.Mutex          // 保护 enc（多 goroutine 并发写 stdin）
    nextID  atomic.Int64        // 单调递增请求 ID
    mu      sync.Mutex          // 保护 pending map
    pending map[int64]chan rpcResponse // ID → 等待 channel
    done    chan struct{}        // readLoop 退出信号
}
```

**并发安全设计：**

- `writeMu`：保护对 stdin 的写操作——多个工具调用在同一 Turn 内并发执行时，各自的 `Send` 调用需要序列化写入
- `mu`：保护 `pending` map——`Send` 注册 channel、`readLoop` 路由响应，两侧并发操作
- `done` channel：`readLoop` goroutine 退出时关闭，`Send` 的三路 select 通过它检测传输层关闭

**readLoop goroutine：**

```go
func (t *StdioTransport) readLoop() {
    defer close(t.done)
    for t.scan.Scan() {
        line := t.scan.Bytes()
        var resp rpcResponse
        if err := json.Unmarshal(line, &resp); err != nil {
            continue // 忽略非 JSON 行（如 MCP Server 的启动日志）
        }
        if resp.ID == nil {
            continue // 服务器主动推送的通知，当前版本忽略
        }
        t.mu.Lock()
        ch, ok := t.pending[*resp.ID]
        if ok {
            delete(t.pending, *resp.ID)
        }
        t.mu.Unlock()
        if ok {
            ch <- resp
        }
    }
    // 传输关闭：通知所有挂起请求失败，避免调用方永久阻塞
    t.mu.Lock()
    defer t.mu.Unlock()
    for id, ch := range t.pending {
        ch <- rpcResponse{Error: &rpcError{Message: "transport closed"}}
        delete(t.pending, id)
    }
}
```

**Send 三路 select：**

```go
select {
case resp := <-ch:        // 正常响应
    if resp.Error != nil { return nil, fmt.Errorf("rpc error %d: %s", ...) }
    return resp.Result, nil
case <-ctx.Done():        // 调用方超时/取消
    t.mu.Lock(); delete(t.pending, id); t.mu.Unlock()
    return nil, ctx.Err()
case <-t.done:            // 传输层意外关闭
    return nil, fmt.Errorf("transport closed")
}
```

三路 select 保证：工具调用超时（`WithToolTimeout` 配置，默认 60s）、context 取消（用户 Ctrl+C）、MCP Server 进程崩溃，三种场景都能干净退出，不泄漏 goroutine 或 channel。

**Scanner 缓冲区：**

`scan.Buffer(make([]byte, 1024*1024), 1024*1024)` 设置 1MB 读缓冲，适应 `tools/list` 返回大量工具定义的场景（如某些 MCP Server 提供上百个工具时，单次 JSON 响应可能超过默认 64KB 限制）。

### HTTPTransport（无状态实现）

HTTP 传输将每次 `Send` 封装为一个独立的 `POST` 请求，无持久连接状态。适用于提供 Streamable HTTP 端点的 MCP Server。

```go
// Start 是 no-op：HTTP 是无状态的，无需预建连接
func (t *HTTPTransport) Start(_ context.Context) error { return nil }

// Send：POST JSON-RPC 请求体，解析响应
func (t *HTTPTransport) Send(ctx context.Context, method string, params json.RawMessage) (json.RawMessage, error) {
    id := t.nextID.Add(1)
    req := rpcRequest{JSONRPC: "2.0", ID: &id, Method: method, Params: params}
    // ... POST to t.url with t.headers ...
}
```

### StreamableHTTPTransport

`type: "streamable-http"` 走 MCP Streamable HTTP：每次请求独立 POST，响应可以是 `application/json` 或 `text/event-stream`。传输层会记录 `Mcp-Session-Id`，在后续请求带上协商后的 `MCP-Protocol-Version`，并在 SSE 流中断且已收到 event id 时用 `Last-Event-ID` 发起 GET 恢复。当前不打开用于非请求通知的长连接 GET 流。

`stdio` 与无状态 `http` 仍在 `initialize` 中提供 `2024-11-05`。`streamable-http` 提供 `2025-11-25`，并以服务器在 `initialize` 结果中返回的版本作为后续请求的协议版本；客户端不支持该版本时握手失败。

---

## 客户端（`internal/mcp/client.go`）

Client 封装 MCP 协议握手和工具调用逻辑。

### 握手流程（Connect）

MCP 规范要求客户端在开始使用工具前完成三步握手：

```
1. Client → Server: {"jsonrpc":"2.0","id":1,"method":"initialize",
                      "params":{"protocolVersion":"2024-11-05",
                                "clientInfo":{"name":"harness9","version":"1.0.0"},
                                "capabilities":{}}}
   Server → Client: {"jsonrpc":"2.0","id":1,"result":{"protocolVersion":"2024-11-05","capabilities":{},...}}
   （streamable-http 改为提供 "2025-11-25"，并以服务器返回的 protocolVersion 作为协商结果）

2. Client → Server: {"jsonrpc":"2.0","method":"notifications/initialized"}
   （通知，无 ID，Server 不返回响应）

3. Client → Server: {"jsonrpc":"2.0","id":2,"method":"tools/list","params":{}}
   Server → Client: {"jsonrpc":"2.0","id":2,"result":{"tools":[
     {"name":"resolve-library-id","description":"...","inputSchema":{...}},
     ...
   ]}}
```

握手完成后，`client.Tools` 填充为工具列表，供 Manager 构建 ToolDetails 和注入 Registry。

### 工具调用（CallTool）

```go
func (c *Client) CallTool(ctx context.Context, toolName string, args json.RawMessage) (string, error) {
    // 构造 tools/call 请求
    raw, _ := json.Marshal(struct {
        Name      string          `json:"name"`
        Arguments json.RawMessage `json:"arguments"`
    }{Name: toolName, Arguments: args})

    result, err := c.transport.Send(ctx, "tools/call", raw)
    // ...

    // 提取 text 类型内容块
    var parts []string
    for _, block := range callResult.Content {
        if block.Type == "text" && block.Text != "" {
            parts = append(parts, block.Text)
        }
    }
    output := strings.Join(parts, "\n")

    if callResult.IsError {
        return output, fmt.Errorf("tool %s returned error: %s", toolName, output)
    }
    return output, nil
}
```

MCP `tools/call` 返回的 `content` 是一个数组，每个元素可以是 `text`、`image` 或 `resource` 类型。harness9 当前提取所有 `text` 块拼接为字符串，这覆盖了绝大多数实际 MCP Server 的返回格式。

---

## Manager（`internal/mcp/manager.go`）

Manager 是多 Server 生命周期的单一协调者，持有所有活跃 Client 实例，并向 桌面端通知状态变化。

### 并发启动（Start）

```go
func (m *Manager) Start(ctx context.Context) error {
    var wg sync.WaitGroup
    for name, cfg := range m.config.Servers {
        wg.Add(1)
        go func(name string, cfg ServerConfig) {  // 每个 server 独立 goroutine
            defer wg.Done()

            // 先发出 pending 状态通知，桌面端立即显示"连接中"
            m.mu.Lock()
            m.status[name] = ServerStatus{Name: name, Status: StatusPending}
            m.mu.Unlock()
            m.sendNotify()

            connCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
            defer cancel()

            client, err := m.connect(connCtx, name, cfg)
            if err != nil {
                // fail-soft：记录失败状态，不阻断其他 server 的连接
                m.status[name] = ServerStatus{..., Status: StatusFailed, ErrMsg: err.Error()}
                m.sendNotify()
                return
            }

            // 成功：构建 ToolDetails 并通知 桌面端
            toolDetails := buildToolDetails(name, client.Tools)
            m.status[name] = ServerStatus{..., Status: StatusConnected, ToolDetails: toolDetails}
            m.sendNotify()
        }(name, cfg)
    }
    wg.Wait()
    return nil
}
```

**设计决策：fail-soft**

单个 Server 连接失败（如 npx 未安装、网络不通）不返回 error，不阻断其他 Server 的初始化，也不阻止 harness9 启动。失败状态会持续展示在桌面端 MCP 状态面板中，用户可感知但不受阻。

**设计决策：异步调用**

在 `main.go` 中，Manager.Start 在独立 goroutine 中运行：

```go
go func() {
    if err := mcpMgr.Start(ctx); err != nil { ... }
    injected := mcpMgr.InjectTools(registry)
}()
```

这避免了 `npx` 类 Server 的冷启动（下载依赖可能需要数十秒）阻塞 UI 渲染。用户打开桌面端即可使用内置工具，MCP 工具在后台静默接入，状态面板实时更新。

### InjectTools

```go
func (m *Manager) InjectTools(registry tools.Registry) int {
    m.mu.RLock()
    defer m.mu.RUnlock()

    count := 0
    for serverName, client := range m.clients {
        for _, toolInfo := range client.Tools {
            // 关键：局部变量捕获，避免闭包捕获循环变量的经典 Go bug
            capturedServer := serverName
            capturedTool   := toolInfo
            capturedClient := client

            adapter := tools.NewMCPToolAdapter(
                capturedServer,
                capturedTool.Name,
                capturedTool.Description,
                capturedTool.InputSchema,
                func(ctx context.Context, args json.RawMessage) (string, error) {
                    return capturedClient.CallTool(ctx, capturedTool.Name, args)
                },
            )
            if err := registry.Register(adapter); err != nil {
                // 重名冲突时跳过，不中断注入（同名内置工具优先）
                continue
            }
            count++
        }
    }
    return count
}
```

### sendNotify（无锁通知）

```go
func (m *Manager) sendNotify() {
    if m.notify == nil { return }
    statuses := m.Statuses() // Statuses 内部取 RLock，在 mu 之外调用
    m.notify(statuses)       // 不持有 mu，避免回调中可能产生的死锁
}
```

`sendNotify` 设计为在释放锁之后调用。如果在持有锁时调用 `notify`，而 `notify` 回调（如向 channel 发送）恰好阻塞并触发另一个需要 `m.mu` 的操作，将形成死锁。

---

## MCPToolAdapter（`internal/tools/mcp_adapter.go`）

MCPToolAdapter 是 MCP 工具进入 harness9 工具系统的唯一入口，实现 `tools.BaseTool` 接口：

```go
type MCPCallerFn func(ctx context.Context, args json.RawMessage) (string, error)

type MCPToolAdapter struct {
    adapterName string
    def         schema.ToolDefinition
    caller      MCPCallerFn
}

func (a *MCPToolAdapter) Name() string                        { return a.adapterName }
func (a *MCPToolAdapter) Definition() schema.ToolDefinition   { return a.def }
func (a *MCPToolAdapter) Execute(ctx context.Context, args json.RawMessage) (string, error) {
    return a.caller(ctx, args)
}
```

### 命名规范：`mcp__{server}__{tool}`

工具名采用双下划线前缀格式，与 Claude Agent SDK 和 OpenHarness 保持一致：

```
mcp__context7__resolve_library_id
mcp__context7__get_library_docs
mcp__github__list_issues
```

**为什么双下划线**：单下划线（OpenCode 方案：`context7_resolve_library_id`）存在与普通工具名歧义的风险，双下划线在视觉和解析上都能清晰区分 MCP 工具与内置工具。

**sanitizeMCPName**：工具名或服务器名中的非字母数字字符（如 `-`、`.`、空格）统一替换为 `_`：

```go
func sanitizeMCPName(name string) string {
    var sb strings.Builder
    for _, r := range name {
        if unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_' {
            sb.WriteRune(r)
        } else {
            sb.WriteRune('_')
        }
    }
    return sb.String()
}
```

例：`resolve-library-id` → `resolve_library_id`，`my server` → `my_server`。

### 对 Engine 的透明性

MCPToolAdapter 满足 `tools.BaseTool` 接口后，Engine 主循环对其与 `BashTool`、`ReadFileTool` 等内置工具完全一视同仁：

- **并发执行**：同一 Turn 内多个 MCP 工具并发执行，每个调用独立占用工具 goroutine
- **超时控制**：`WithToolTimeout`（默认 60s）通过 ctx 传递到 `CallTool` → `Transport.Send` 的三路 select，超时自动取消
- **错误回传**：工具执行失败时，`Registry.Execute` 包装为 `ToolResult{IsError: true}`，错误信息原样回传给 LLM 触发自愈重试

---

## 桌面端集成

- **状态面板**：桌面端设置页展示 MCP Server 状态（connected / pending / failed）与工具列表，数据来自 `Manager.Statuses()`。
- **实时更新**：`Manager.WithNotify` 回调把状态快照交给 appservice 事件桥，前端订阅后刷新面板；通知 channel 非阻塞发送，慢消费者不会卡住 Manager。
- **配置编辑**：在设置页编辑 `.mcp.json`，保存后重启服务/桌面端生效。

---

## 与主流框架的对比

harness9 MCP 实现参考了 6 个主流 Agent Harness 框架的设计，核心决策如下：

| 维度 | harness9 选择 | 对标参考 |
|------|--------------|---------|
| 工具集成模式 | **Adapter 注入 Registry**（MCPToolAdapter） | OpenHarness（McpToolAdapter） |
| 命名规范 | `mcp__{server}__{tool}` **双下划线** | Claude Agent SDK、OpenHarness |
| Server 生命周期 | **Session 级**（main.go 启动时连接，退出时 Stop） | OpenHarness（connect_all/close） |
| 连接策略 | **并发 fail-soft**（每 Server 独立 goroutine，失败不阻断） | OpenHarness（connect_all 并发） |
| 传输层 | **stdio + HTTP + Streamable HTTP**（接口抽象，三种实现） | OpenCode（stdio + HTTP + SSE） |
| 大工具集 | 当前无特殊优化 | Claude Agent SDK（Tool Search，≤10,000 工具） |

**选择 Adapter 而非 lazy merge 的原因**：harness9 的 Registry 是 Engine 调用路径上的单一入口，Adapter 模式让 MCP 工具在注册阶段就"成为" harness9 工具，无需在 LLM 调用时做任何 MCP 特殊处理。对比 OpenCode 的 `MCP.tools()` lazy merge 方案，Adapter 模式的好处是：工具注册失败（如命名冲突）在启动时就能发现，而非在 LLM 调用时才暴露。

---

## 调试与常见问题

**Server 连接失败（桌面端状态显示 failed）**

查看启动日志中的 `[mcp]` 前缀行：
```bash
go run ./cmd/harness9-server 2>&1 | grep '\[mcp\]'
# [mcp] server "context7" connect failed: start process npx: ...
```

常见原因：
- `npx` 未安装或不在 PATH 中
- 网络问题（HTTP Server 不可达）
- MCP Server 包名错误（查看 args）

**工具注入但 LLM 不调用**

MCP 工具的描述直接来自 MCP Server 的 `tools/list` 响应，质量参差不齐。如果 LLM 不调用某工具，可以在桌面端 MCP 设置页查看工具描述，确认描述是否清晰。

**编辑配置后立即生效**

当前版本修改 `.mcp.json` 后需要重启 harness9 生效（Server 连接在启动时建立）。热重载（运行时重新连接）是未来可扩展方向，接入点在 `Manager.Reconnect` 方法（当前未暴露给 桌面端）。
