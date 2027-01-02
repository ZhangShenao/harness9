# HTTP 与 SSE

创建任务并订阅事件，断线后凭最后收到的事件序号继续读取。

> 状态：v1 已实现  
> 传输：HTTP/1.1 + Server-Sent Events  
> 核心代码：`internal/agentevent`、`internal/modelprovider`、`internal/agentengine`、`internal/runs`、`internal/httpapi`、`web/`

---

## 1. 背景与目标

### 1.1 旧架构的问题

重构前，桌面客户端通过 Wails 绑定在**同一进程内**直接调用 `appservice.Service`，事件通过 `EventsEmit("agent:event", evt)` 推送。这套形态存在四个结构性问题：

1. **客户端与运行时强耦合**：客户端必须用 Wails/Go 绑定，无法用浏览器、移动端或其他语言接入。
2. **事件协议不统一**：桌面端消费 `internal/engine` 的 `EventType`（`action_delta`、`tool_start`、`done`……），Web 客户端没有跨进程稳定契约。
3. **Provider 差异外溢**：OpenAI / Anthropic / OrcaRouter / Nodecode / Atlara 的流式结构在引擎层仍有分支。
4. **流式不可恢复**：一次进程内 channel 断开后只能整轮重来，没有 `seq`、没有回放、没有断点续传。

### 1.2 设计目标

| 目标 | 设计决策 |
|------|---------|
| 前后端解耦 | HTTP/SSE 独立服务 `cmd/harness9-server`，Web 客户端 `web/` |
| 创建、订阅、取消分离 | `POST /runs`、`GET /runs/{id}/events`、`POST /runs/{id}/cancel` |
| 标准事件契约 | `internal/agentevent` 定义 9 种 `AgentEvent` |
| 屏蔽 Provider 差异 | `internal/modelprovider` 归一化 `text_delta` / `thinking_delta` / `finished` / `error` |
| 事件驱动 Agent Loop | `internal/agentengine` 每次状态变化都产生标准事件 |
| 可恢复流 | 每个 run 独立 `seq_id`，事件日志可回放，支持 `Last-Event-ID` |
| 实时且不抖动 | 前端 EventSource + `requestAnimationFrame` 合批渲染 |
| 唯一终态 | 每次 run 恰好一个 `run.completed` / `run.failed` / `run.cancelled` |

### 1.3 非目标

- 不做公网多租户鉴权；默认只监听 loopback，定位为本机 Agent 服务。
- 不持久化 run 事件到数据库；当前是进程内存保留最近 100 个 run。
- 桌面端继续使用进程内 `internal/engine`；Web 控制台使用 HTTP/SSE，`internal/engine` 与 `internal/agentengine` 并存。
- 不定义 `tool.delta`（工具流式输出）等扩展事件；工具输出以 `tool.completed` 一次性返回。

---

## 2. 分层架构

```text
┌─────────────────────────────────────────────────────────────┐
│ web/  React + TypeScript + Vite                             │
│ EventSource → SeqTracker → rAF Buffer → 消息 / 工具 / 时间线 │
└─────────────────────────┬───────────────────────────────────┘
                          │ HTTP + SSE
┌─────────────────────────▼───────────────────────────────────┐
│ internal/httpapi                                            │
│ 路由 · SSE 编码 · Last-Event-ID · CORS · 静态资源            │
└─────────────────────────┬───────────────────────────────────┘
┌─────────────────────────▼───────────────────────────────────┐
│ internal/runs                                               │
│ run 生命周期 · seq_id · 事件日志 · 回放 · 取消 · 淘汰        │
└─────────────────────────┬───────────────────────────────────┘
┌─────────────────────────▼───────────────────────────────────┐
│ internal/agentengine                                        │
│ 事件驱动 ReAct Loop · 工具并发 · 超时 · 唯一终态保证         │
└───────────────┬──────────────────────────────┬──────────────┘
                │                              │
┌───────────────▼──────────────┐  ┌────────────▼───────────────┐
│ internal/modelprovider       │  │ tools.Registry            │
│ 归一化 text/thinking/finish  │  │ bash / read_file / ...    │
└───────────────┬──────────────┘  └───────────────────────────┘
┌───────────────▼──────────────────────────────────────────────┐
│ internal/provider（OpenAI / Anthropic / OrcaRouter / ...）    │
└──────────────────────────────────────────────────────────────┘
```

### 2.1 依赖规则

| 层 | 包 | 输入 | 输出 | 允许依赖 |
|----|----|------|------|---------|
| 协议 | `internal/agentevent` | 无 | 事件类型 + 载荷 | 仅标准库 |
| Provider 归一化 | `internal/modelprovider` | `schema.Message` / `ToolDefinition` | `ModelEvent` channel | `provider`、`schema` |
| Agent 引擎 | `internal/agentengine` | `Request` + `Toolbox` | `AgentEvent` | `agentevent`、`modelprovider`、`schema` |
| Run 存储 | `internal/runs` | `Runner` | 带 `seq_id` 的事件日志 | `agentevent`、`agentengine` |
| 传输 | `internal/httpapi` | `*runs.Manager` | HTTP/SSE | `runs`、`agentevent`、`schema` |

依赖方向严格单向：

```text
provider → modelprovider → agentengine → runs → httpapi
                    ↘ agentevent ↙
```

- `httpapi` 不知道 Provider 的存在；
- `agentengine` 不知道 SSE 的存在；
- `runs` 不知道 HTTP 的存在；
- `agentevent` 是唯一跨层共享的协议包。

### 2.2 为什么事件协议独立成包

`AgentEvent` 同时被引擎、run 存储、HTTP 编码器、前端类型镜像消费。把它放在 `internal/agentevent` 可以：

- 用同一份类型生成事件、分配序号、校验 SSE 帧；
- 用测试锁定 JSON 字段（`seq_id`、`run_id`、`type` 等）；
- 避免传输层和 UI 各自发明事件名。

---

## 3. Run 资源模型与生命周期

### 3.1 Run 是什么

一次用户输入对应一个 run：

```json
{
  "run_id": "run_7f3a91c2d4e6b805",
  "prompt": "检查当前仓库结构",
  "history": [
    {"role": "user", "content": "上一轮问题"},
    {"role": "assistant", "content": "上一轮回答"}
  ],
  "model": "deepseek-flash",
  "status": "running",
  "created_at": "2026-12-14T06:35:18Z",
  "finished_at": null,
  "last_seq_id": 42,
  "event_count": 42,
  "cancel_requested": false
}
```

字段语义：

| 字段 | 说明 |
|------|------|
| `run_id` | 随机 ID（`run_` + 9 字节 hex），进程内唯一 |
| `prompt` | 本次用户输入 |
| `history` | 客户端传入的纯文本多轮上下文，服务端不保存 session |
| `model` | 展示用模型名；请求中只允许与服务端装配值一致 |
| `status` | `running` / `completed` / `failed` / `cancelled` |
| `last_seq_id` | 已分配的最大事件序号 |
| `event_count` | 事件日志条数（当前与 `last_seq_id` 相等，seq 连续） |
| `cancel_requested` | 是否已收到取消请求（终态后仍保留） |

### 3.2 状态机

```mermaid
stateDiagram-v2
    [*] --> running: POST /runs
    running --> completed: run.completed
    running --> failed: run.failed
    running --> cancelled: run.cancelled
    completed --> [*]
    failed --> [*]
    cancelled --> [*]
```

- 初始状态就是 `running`，没有单独的 `queued`；`POST /runs` 返回后引擎 goroutine 立即开始。
- 终态由**事件**决定，不由 HTTP 响应决定。
- 终态之后 `Run.Emit` 拒绝任何新事件，`Stream` 在发送终态事件后关闭。

### 3.3 订阅者生命周期

一个 run 可以有多个独立订阅者。订阅者状态与 run 状态无关：

```text
idle → connecting → open ⇄ reconnecting → closed
                         ↘ error
```

- 订阅者可以在 run 开始后任意时刻接入，先回放历史事件再接收新事件；
- 订阅者断开**不会**取消 run（创建/订阅/取消是正交的）；
- 终态之后再订阅，只回放历史并立即关闭。

---

## 4. HTTP 协议

### 4.1 创建任务：`POST /runs`

请求：

```http
POST /runs
Authorization: Bearer <token>
Content-Type: application/json

{
  "prompt": "检查当前仓库结构",
  "history": [
    {"role": "user", "content": "上一轮问题"},
    {"role": "assistant", "content": "上一轮回答"}
  ]
}
```

响应：

```http
HTTP/1.1 202 Accepted
Content-Type: application/json

{
  "run_id": "run_7f3a91c2d4e6b805",
  "status": "running",
  "events_url": "/runs/run_7f3a91c2d4e6b805/events",
  "cancel_url": "/runs/run_7f3a91c2d4e6b805/cancel",
  "created_at": "2026-12-14T06:35:18.047513Z"
}
```

语义：

- handler 立即返回，不等待 Agent 完成；
- 请求必须使用 `Content-Type: application/json`；非 JSON 返回 415（与取消接口共用同一守卫，用于阻断跨站表单 POST）；
- **请求 ctx 不会成为任务 ctx**：`Manager.Create` 使用 `context.WithoutCancel` 派生，避免 HTTP handler 返回时误杀后台任务；
- 任务只能通过 `POST /runs/{id}/cancel` 或 `Manager.Close` 取消；
- `history` 只接受 `user` / `assistant` 纯文本；工具结果不跨 run 传递，避免旧观察污染新任务；
- 请求体上限 4 MiB，`history` 最多 200 条、单条最多 200000 字符；
- 请求中的 `model` 只允许与服务端当前模型一致，否则 400，防止展示与实际调用不一致。

### 4.2 订阅事件：`GET /runs/{run_id}/events`

请求头：

```http
GET /runs/{run_id}/events
Accept: text/event-stream
Last-Event-ID: 41
```

也支持查询参数：

```http
GET /runs/{run_id}/events?last_event_id=41
```

两者同时存在时取较大值，避免客户端游标已推进但服务端重复回放。

响应头：

```http
Content-Type: text/event-stream; charset=utf-8
Cache-Control: no-cache, no-transform
Connection: keep-alive
X-Accel-Buffering: no
```

帧格式：

```text
retry: 2000

id: 42
event: text.delta
data: {"seq_id":42,"run_id":"run_7f3...","type":"text.delta","turn":1,"timestamp":"2026-12-14T06:35:18.123Z","data":{"text":"你","kind":"content"}}

```

编码规则：

| SSE 字段 | 值 |
|----------|----|
| `id` | `seq_id`，从 1 开始单调递增 |
| `event` | `AgentEvent.type`（9 种之一） |
| `data` | 完整事件信封 JSON（单行，`json.Marshal` 已转义换行） |
| `retry` | 固定 2000ms，作为浏览器原生重连的兜底提示 |
| `: ping` | 每 15 秒发送一次注释帧保活 |

关键语义：

- **回放**：只发送 `seq_id > lastEventID` 的事件；
- **实时**：回放完成后继续等待新事件；
- **终止**：发送终态事件后 flush 并关闭连接；
- **慢客户端不阻塞 Agent**：事件先写入 run 日志再广播，订阅者只读；
- **无事件时**：连接保持打开，依靠心跳维持。

### 4.3 取消任务：`POST /runs/{run_id}/cancel`

```http
POST /runs/{run_id}/cancel
Content-Type: application/json
```

- 运行中：`202 Accepted`，响应体为 run 快照，`cancel_requested=true`；
- 已结束：`200 OK`，幂等返回当前快照；
- 不存在/已淘汰：`404`；
- 非 `application/json`：`415`。写接口（`/runs` 与 `/cancel`）统一要求 JSON Content-Type，用于阻断跨站表单 POST（简单请求无法带 JSON Content-Type，浏览器会先发预检，从而受 CORS 白名单保护）。
- `/runs` 与 `/api` 需要 API token：`Authorization: Bearer <token>`，或查询参数 `?token=`（供无法自定义请求头的 `EventSource` 使用）。

取消是**异步**的：接口只设置 context 取消并返回；最终的 `run.cancelled` 从 SSE 流到达。

### 4.4 辅助接口

| 方法 | 路径 | 说明 |
|------|------|------|
| `GET` | `/runs?limit=20` | 最近 run 快照，limit 1..100 |
| `GET` | `/runs/{run_id}` | 单 run 快照，断线恢复时确认状态 |
| `GET` | `/healthz` | 健康检查 |
| `GET` | `/api/info` | 模型、工作目录、Provider、事件类型、端点列表 |
| `GET` | `/` | 可选 SPA 静态资源（`--static`） |

`GET /api/info` 返回启动时确定的 `provider` 和 `model`，无需调用模型。例如，仅设置 `KUNAVO_API_KEY` 时，二者分别为 `kunavo` 和 `claude-haiku-4-5`。

### 4.5 错误模型

所有非 SSE 错误使用统一 JSON：

```json
{
  "error": {
    "code": "run_not_found",
    "message": "run 不存在或已被淘汰"
  }
}
```

主要错误码：

| HTTP | code | 触发条件 |
|------|------|---------|
| 400 | `invalid_json` | 请求体不是合法 JSON / 超过 4MiB |
| 400 | `empty_prompt` | prompt 为空 |
| 400 | `history_too_large` | history > 200 条 |
| 400 | `message_too_large` | 单条消息 > 200000 字符 |
| 400 | `invalid_role` | history role 不是 user/assistant |
| 400 | `model_mismatch` | 请求 model 与服务端不一致 |
| 400 | `invalid_last_event_id` | `Last-Event-ID` 非整数 |
| 401 | `unauthorized` | `/runs` 或 `/api` 缺少或使用了错误的 API token |
| 403 | `host_not_allowed` / `origin_not_allowed` | Host 或 Origin 不在允许列表中 |
| 404 | `run_not_found` | run 不存在或已被淘汰 |
| 415 | `invalid_content_type` | 写接口（`/runs` 或 `/cancel`）不是 JSON |
| 500 | `create_failed` / `cancel_failed` | 内部错误 |
| 503 | `service_closed` | Manager 已关闭 |

### 4.6 CORS 与本地安全

- 默认只监听 `127.0.0.1`；
- 默认只允许 Vite dev/preview 端口：`localhost:5173`、`127.0.0.1:5173`、`localhost:4173`、`127.0.0.1:4173`；
- 其他前端通过 `CORS_ORIGINS` 显式加入白名单；
- 每个请求都会校验 `Host`：默认接受 loopback 名称，额外主机通过 `HARNESS9_ALLOWED_HOSTS` 或非回环监听地址加入；
- 带 `Origin` 的请求必须是当前 Host 的同源页面，或落在 CORS 白名单中；非法 Origin 在所有方法上返回 403，不只是预检；
- 非浏览器客户端可以不带 `Origin`；
- 启动时生成或读取 API token，并打印带 `?token=` 的控制台 URL。Web UI 会把 token 存入 `sessionStorage` 后从地址栏移除。

> 本服务能执行 `bash`、写文件等工具，默认配置不是公网安全边界。不要绑定 `0.0.0.0` 暴露到不可信网络。

---

## 5. AgentEvent 协议

### 5.1 事件信封

```json
{
  "seq_id": 42,
  "run_id": "run_7f3a91c2d4e6b805",
  "type": "text.delta",
  "turn": 1,
  "timestamp": "2026-12-14T06:35:18.123Z",
  "data": {
    "text": "你",
    "kind": "content"
  }
}
```

| 字段 | 类型 | 必填 | 说明 |
|------|------|:----:|------|
| `seq_id` | uint64 | 是 | run 内单调递增，由 `runs.Manager` 分配 |
| `run_id` | string | 是 | 所属 run |
| `type` | string | 是 | 9 种标准事件之一 |
| `turn` | int | 否 | 所属 Turn；`task.started` / 终态可为 0 |
| `timestamp` | RFC3339 | 是 | 事件产生时间（UTC） |
| `data` | object | 否 | 事件载荷，类型随 `type` 变化 |

`seq_id` **不是全局事件序号**，而是单次 run 内的事件序号；每个新 run 都从 `#1` 开始。

### 5.2 事件目录

| 事件 | 时机 | 载荷 | 生产者 |
|------|------|------|--------|
| `task.started` | run 开始、首次 LLM 调用前 | `prompt`、`model`、`work_dir`、`tool_count` | AgentEngine |
| `text.delta` | 模型逐 token 输出 | `text`、`kind=content\|thinking` | AgentEngine（ModelProvider 映射） |
| `tool.started` | 工具调用开始 | `tool_call_id`、`name`、`arguments` | AgentEngine |
| `tool.completed` | 工具调用结束 | `tool_call_id`、`name`、`output`、`is_error`、`duration_ms` | AgentEngine |
| `model.finished` | 单次 LLM 调用完成 | `turn`、`has_tool_calls`、`tool_call_count`、`content_chars` | AgentEngine |
| `model.usage` | 拿到 usage | `turn`、`input_tokens`、`output_tokens`、`total_tokens`、`context_window` | AgentEngine |
| `run.completed` | 正常收敛 | `turns`、`duration_ms`、`output` | AgentEngine |
| `run.failed` | 失败 | `code`、`message`、`turns`、`duration_ms` | AgentEngine / Manager |
| `run.cancelled` | 用户取消 | `reason`、`turns`、`duration_ms` | AgentEngine / Manager |

### 5.3 text.delta 与 thinking

标准事件集不单独定义 `thinking.delta`，推理内容复用 `text.delta`：

```json
{"type":"text.delta","data":{"text":"用户问我","kind":"thinking"}}
```

- `kind=content`：正文，进入对话区 Markdown；
- `kind=thinking`：推理内容，进入折叠的思考块；
- 推理内容不写回 assistant 历史，避免下一轮重复注入。

### 5.4 顺序与因果

在单个 run 内：

1. `task.started` 必须是第一个事件；
2. `model.finished` 一定在该 Turn 的 `tool.started` 之前；
3. 每个 `tool.started` 之后有且仅有一个 `tool.completed`；
4. 并发工具执行时，`tool.completed` 的**到达顺序**可能不同于 `tool.started`，但二者都携带 `tool_call_id`，客户端按 ID 关联；
5. 终态事件必须最后出现，之后不再有任何事件；
6. `seq_id` 给出全序，客户端按 seq 去重和恢复。

### 5.5 唯一终态保证

三层保护：

1. **AgentEngine**：`finish` 闭包 + `finished` 标记，确保正常、失败、取消、panic、defer 路径只产生一个终态；
2. **Manager**：runner 异常退出且未发终态时，根据 `ctx.Err()` 补发 `run.cancelled` 或 `run.failed`；
3. **Run.Emit**：终态之后拒绝任何新事件，保证日志末尾就是唯一终态。

### 5.6 seq 的语义与展示

- `seq_id` 由 Manager 在入库时分配，从 1 连续递增；
- `text.delta` 也占 seq，所以长回答的最后一个 ID 可能很大（例如 `#406`）；
- 前端时间线只列关键事件，逐 token 的 `text.delta` 不进入时间线，因此会看到 `#1 → #404` 式的跳号；
- 前端 header / 运行面板展示的是 **`#起始 → #最新` 区间**，不是“从 #406 开始”；
- 每个新 run 都从 `#1` 开始，服务端 `/runs` 的 `last_seq_id` 是每个 run 独立值。

### 5.7 扩展与版本化

- 新增事件类型必须先在 `internal/agentevent` 定义并加入白名单；
- `Run.Emit` 拒绝未登记类型，防止污染 seq 空间；
- 前端只注册已知事件类型；未知事件不会导致崩溃，只是不被处理；
- 载荷只做**增量扩展**（新增可选字段），不改变既有字段语义；
- 终止事件集合保持封闭：`run.completed` / `run.failed` / `run.cancelled`。

---

## 6. 服务端实现

### 6.1 ModelProvider：Provider 差异归一化

```text
provider.LLMProvider（厂商 SDK 流）
        │
        ▼
modelprovider.Adapter
        │
        ├── EventTextDelta
        ├── EventThinkingDelta
        ├── EventFinished（完整 Message + Usage）
        └── EventError
        │
        ▼
agentengine（只消费 ModelEvent）
```

映射规则：

| `schema.StreamChunk` | `modelprovider.Event` |
|----------------------|-----------------------|
| `StreamChunkTextDelta` | `EventTextDelta` |
| `StreamChunkThinkingDelta` | `EventThinkingDelta` |
| `StreamChunkDone` | `EventFinished`（Message、Usage） |
| `StreamChunkError` | `EventError` |
| 流关闭但从未 Done/Error | `EventError("模型流在完成事件之前关闭")` |

设计要点：

- `Done` 之后仍继续排空底层 channel，确保 Provider 发送 goroutine 退出；
- ctx 取消时直接关闭输出，不制造额外 error；
- `ErrNilProvider` 在装配期/首次调用时明确报错；
- 新增 Provider 只需要实现 `provider.LLMProvider` 或直接实现 `modelprovider.Provider`，AgentEngine 与 HTTP 层零改动。

### 6.2 AgentEngine：事件驱动 ReAct Loop

```mermaid
sequenceDiagram
    participant C as Client
    participant H as httpapi
    participant R as runs.Run
    participant E as AgentEngine
    participant M as ModelProvider

    C->>H: POST /runs
    H->>R: Create(run)
    R-->>H: run_id
    H-->>C: 202 {run_id}
    C->>H: GET /runs/{id}/events
    H->>R: Stream(afterSeq)
    R-->>E: run.Emit(task.started)
    E->>M: Stream(messages, tools)
    loop 每个 token
        M-->>E: text_delta
        E-->>R: text.delta
    end
    M-->>E: finished(message, usage)
    E-->>R: model.finished + model.usage
    alt 有 tool_calls
        E-->>R: tool.started
        E->>E: 并发执行工具
        E-->>R: tool.completed
        E->>E: Observation 注入，下一 Turn
    else 无 tool_calls
        E-->>R: run.completed
    end
```

循环核心：

```text
task.started
for turn = 1..MaxTurns:
    consume ModelEvent:
        text_delta     → text.delta
        thinking_delta → text.delta(kind=thinking)
        finished       → model.finished + model.usage?
    if no tool_calls: run.completed
    if tool_calls:
        emit tool.started × N
        execute concurrently (MaxConcurrentTools, ToolTimeout)
        emit tool.completed × N
        append observations
```

关键行为：

- `MaxTurns` 默认 50；超过发 `run.failed(code=max_turns_exceeded)`；
- 工具并发默认 4，单工具超时默认 120s；
- 工具失败不终止 run，作为 `is_error=true` 的 Observation 回传模型，支持自愈；
- 工具执行前发送 `tool.started`，完成后发送 `tool.completed`；
- 每次 run 只产生一个终态；panic 也会被 recover 成 `run.failed`；
- `model.usage` 仅在 Provider 提供 usage 时发送。

### 6.3 runs：序号、日志、回放与淘汰

`Run` 内部结构（简化）：

```go
type Run struct {
    id        string
    prompt    string
    model     string
    createdAt time.Time
    maxEvents int
    cancel    context.CancelFunc

    mu       sync.Mutex
    events   []agentevent.Event
    seq      uint64
    status   Status
    closed   bool
    notify   chan struct{}
    cancelRequested bool
}
```

`Emit` 流程：

1. 加锁；
2. 已是终态/closed → 丢弃；
3. 非标准类型 → 丢弃；
4. `seq++`，写入 `SeqID` / `RunID` / `Timestamp`；
5. 追加日志；
6. 若是终态，更新 status、finishedAt、closed；
7. 有订阅者等待时关闭 `notify` 通道并唤醒所有读者。下次订阅时按需创建共享通道。

`Stream(ctx, afterSeq)`：

1. 用 `sort.Search` 定位第一个 `SeqID > afterSeq` 的事件；
2. 在锁内确定只追加日志的切片边界，解锁后直接读取并发送；
3. 若已 closed → 关闭 channel；
4. 否则等待 `notify` 或 ctx 取消，再循环。

淘汰策略：

- `MaxRetainedRuns` 默认 100，优先淘汰最老的终态 run；
- `MaxEventsPerRun` 默认 100000，溢出时用 `run.failed(code=event_buffer_overflow)` 收尾，**同时取消底层 runner context**，停止后续模型请求与工具执行；
- 淘汰只从 Manager map 删除，已打开的订阅不受影响；之后按旧 run_id 重连会 404。

### 6.4 httpapi：SSE 编码

核心流程：

1. 校验 run 存在；
2. 解析 `Last-Event-ID` / `last_event_id`；
3. 检查 `http.Flusher`；
4. 写 SSE 响应头 + `retry: 2000`；
5. `run.Stream(ctx, after)`；
6. 每收到一个事件：`json.Marshal` → `id/event/data` 帧 → flush；
7. 每 15s 写 `: ping`；
8. 终态事件后连接关闭。

编码函数：

```go
fmt.Fprintf(w, "id: %d\nevent: %s\ndata: %s\n\n", ev.SeqID, ev.Type, data)
```

因为 `json.Marshal` 会把字符串中的换行转义为 `\n`，`data` 始终是单行，不会破坏 SSE 帧边界。

---

## 7. 客户端渲染协议

### 7.1 EventSource 生命周期

前端为 9 种事件分别 `addEventListener`（服务端设置了 `event:` 字段）。终止事件到达后主动 `close()`，避免浏览器把“服务端正常关闭”误判为断线并无限重连。

```ts
for (const type of EVENT_TYPES) {
  source.addEventListener(type, (raw) => handleFrame(type, raw));
}
```

### 7.2 seq_id 去重

`SeqTracker` 只接受严格大于 `lastSeq` 的序号：

```ts
accept(seq: number): boolean {
  if (!Number.isFinite(seq) || seq <= this.lastSeq || seq <= 0) return false;
  this.lastSeq = seq;
  return true;
}
```

即使网关丢弃 `Last-Event-ID` 导致服务端从 0 回放，重复 token 也不会被二次追加。

### 7.3 自动重连

```mermaid
stateDiagram-v2
    [*] --> connecting: start(runId)
    connecting --> open: onopen
    open --> reconnecting: onerror
    reconnecting --> open: 重连成功
    reconnecting --> reconnecting: 指数退避
    open --> closed: 终态事件
    reconnecting --> error: 连续失败 > 8 次
    error --> connecting: 手动重试
```

重连策略：

1. `onerror` 关闭当前 EventSource；
2. 指数退避：1s → 2s → 4s → 8s → 15s，带 0–250ms 抖动；
3. 下一轮 URL 带 `?last_event_id=<lastSeq>`；
4. 连续失败超过 8 次进入 `error`，UI 显示“重新连接”；
5. 终态之后停止重连。

### 7.4 requestAnimationFrame 合批

逐 token `setState` 会导致 React 每 token 重渲染。`RafDeltaBuffer`：

- 正文与 thinking 分别累积；
- 每帧最多 flush 一次；
- 工具/模型/终态事件是明确边界，先 `flushNow()` 再推进时间线，保证顺序；
- 测试环境退化为 16ms 定时器。

### 7.5 状态装配

`useAgentRun` 把事件映射为：

- `messages`：已完成的 user / assistant 消息；
- `streaming`：当前流式正文 / thinking；
- `tools`：工具卡片（running / output / error / duration）；
- `timeline`：关键事件时间线；
- `usage`：输入 / 输出 / 累计 token；
- `firstSeq` + `seq`：本次 run 的序号区间；
- `streamStatus`：SSE 连接状态；
- `error`：协议或请求错误。

关键规则：

- `task.started`：创建流式占位；
- `text.delta`：只进 rAF 缓冲；
- `tool.*` / `model.*` / `run.*`：先 flush 再更新时间线；
- 终态：把 `streaming` 固化为 assistant 消息，`busy=false`；
- `reset`：停止订阅、清空状态、`firstSeq=0`、`seq=0`，并让在途的 `createRun` 响应失效（同时取消已创建的孤儿 run）；
- 发送历史：按服务端限制压缩为最近 200 条、单条最多 45000 字符、总字符预算 300000，避免 `history_too_large` 后无法恢复。

### 7.6 seq 展示

- 无 run：`seq #0`；
- 只有一个事件：`seq #1`；
- 多个事件：`seq #1→#N`；
- 右侧运行面板显示 `#起始 → #最新`；
- 时间线旁注明 `text.delta` 不逐条进入时间线，因此会跳号。

---

## 8. 失败、取消与边缘场景

| 场景 | 服务端行为 | 最终事件 | 客户端表现 |
|------|-----------|---------|-----------|
| 正常完成 | 无 tool_calls 收敛 | `run.completed` | 固化消息、停止 busy |
| 用户在任意阶段取消 | cancel ctx | `run.cancelled` | 显示“已取消”，停止 busy |
| 取消时工具正在执行 | 工具 ctx 取消，结果作为 error Observation | `run.cancelled` | 工具卡片可能显示取消错误，随后终态 |
| 模型返回错误 | 拒绝继续 | `run.failed(code=model_error)` | 错误条 + 失败终态 |
| 超过 MaxTurns | 停止 | `run.failed(code=max_turns_exceeded)` | 错误条 |
| 引擎 panic | recover | `run.failed(code=panic)` | 错误条 |
| 事件日志溢出 | 合成失败事件并取消 runner | `run.failed(code=event_buffer_overflow)` | 错误条 |
| 客户端断线 | run 继续执行 | 无（run 不受影响） | 重连后按 seq 回放 |
| 服务端重启 | 内存 run 丢失 | 连接关闭 | 404/重连失败，旧 run 不可恢复 |
| 重复回放 | 发送 `seq > after` | 正常 | 客户端去重丢弃 |
| 并发工具完成乱序 | 按完成顺序发 `tool.completed` | 正常 | 按 `tool_call_id` 关联卡片 |
| 非法 Last-Event-ID | 400 | 无 | 客户端显示协议错误 |
| run 已被淘汰 | 404 | 无 | 客户端重试后进入 error |
| 慢客户端 | 事件先入库，订阅者阻塞不影响 Agent | 正常 | 可能延迟，不丢事件 |

---

## 9. 安全设计

1. **默认 loopback**：`--addr 127.0.0.1:8787`；
2. **Host 校验**：默认只接受 loopback Host，额外名称用 `HARNESS9_ALLOWED_HOSTS`；
3. **CORS / Origin 白名单**：默认 Vite 5173/4173，显式 `CORS_ORIGINS` 扩展；非法 Origin 在所有方法上拒绝；
4. **API token**：`--token` / `HARNESS9_API_TOKEN` / 启动时随机生成；`/runs` 与 `/api` 需要 Bearer token 或 `?token=`；
5. **写接口强制 JSON Content-Type**（`/runs` 与 `/cancel`）：阻断跨站表单 POST；
6. **请求体限制**：4 MiB、history 200 条、消息 200k 字符；
7. **静态资源路径穿越防护**：`filepath.Rel` + 前缀校验；
8. **工具执行边界**：文件工具有 workDir 沙箱；`bash` 遵循 harness9 的 YOLO 设计，不要把服务暴露给不可信网络；
9. **密钥不落日志**：Provider 配置只从 `.env` / 环境变量读取，事件与日志不包含模型 API Key。启动日志会打印本次 API token，便于打开本地控制台。

---

## 10. 可观测性与测试

### 10.1 日志

- `~/.harness9/desktop/logs/app.log`：桌面 App 主日志；
- `~/.harness9/desktop/logs/sse-server.log`：内置 SSE 服务日志；
- `~/.harness9/desktop/logs/sse-console.url`：当前控制台 URL；
- 服务端记录 run 创建/取消，格式通过 `internal/logfmt`。

### 10.2 快照与调试

- `GET /runs/{id}`：`status` / `last_seq_id` / `event_count` / `cancel_requested`；
- `GET /api/info`：事件类型、端点、模型、Provider；
- 用 `curl -N` 观察原始 SSE 帧；
- 用 `Last-Event-ID` 手动验证回放。

### 10.3 测试分层

| 层 | 覆盖 |
|----|------|
| `internal/agentevent` | JSON 契约、类型白名单、终态判定 |
| `internal/modelprovider` | 文本/思考/Done/Error 映射、流提前关闭、ctx 取消 |
| `internal/agentengine` | 事件序列、工具调用、取消、失败、MaxTurns、消息过滤 |
| `internal/runs` | seq 连续、回放、晚订阅、取消、终态去重、上下文解耦 |
| `internal/httpapi` | 202、SSE 帧、Last-Event-ID、取消、404/400/415、CORS、SPA |
| `web` | SeqTracker、rAF 合批、SSE 去重/重连/协议错误 |
| 端到端 | 真实 Provider、工具调用、取消、离线/在线重连 |

运行：

```bash
go test ./...
(cd desktop && go test ./...)
(cd web && npm ci && npm test && npm run build)
```

Mock Provider（无需 API Key）：

```bash
go run ./cmd/harness9-server --mock
```

---

以下基准每次处理 1,000 个事件。`BenchmarkEmitUnobserved` 测量无订阅者时的写入，`BenchmarkReplay` 测量已关闭日志的回放。浏览器忽略旧连接迟到的事件，手动重试前会取消待执行的重连。

```bash
go test ./internal/runs -bench 'Benchmark(EmitUnobserved|Replay)$' -benchmem
```

## 11. 部署与客户端集成

### 11.1 独立服务

```bash
(cd web && npm ci && npm run build)
go run ./cmd/harness9-server --mock --addr 127.0.0.1:8787 --static web/dist
```

### 11.2 macOS 桌面客户端

App 包内携带：

```text
harness9.app/Contents/Resources/
├── harness9-server      # SSE 服务
└── web/                 # React 构建产物
```

入口：

- 侧栏按钮「SSE 控制台」；
- 菜单「SSE → 打开 SSE 控制台」。

行为：

- 启动（或复用）内置 `harness9-server` 子进程；
- 随机选择 `127.0.0.1` 端口；
- 健康检查成功后在 Mac 客户端内打开控制台，可另选「浏览器打开」；
- URL 写入 `sse-console.url`，日志写入 `sse-server.log`；
- App 退出时终止子进程。

调试参数：

```bash
open -a harness9.app --args \
  --sse-console \
  --sse-mock \
  --sse-workdir /path/to/repo
```

| 参数 | 说明 |
|------|------|
| `--sse-console` | 启动后自动打开控制台 |
| `--sse-mock` | 使用确定性 Mock Provider |
| `--sse-workdir` | 指定工作目录（读取该目录 `.env`） |

不传 `--sse-mock` 时，内置服务加载 `<workdir>/.env` 的 Provider 配置（如 `OPENAI_BASE_URL`、`OPENAI_API_KEY`、`LLM_MODEL`）。

---

## 12. 附录

### 12.1 完整事件序列示例

```text
#1  task.started
#2  text.delta (thinking)   ...
#27 text.delta (content)    ...
#28 model.finished          has_tool_calls=true
#29 model.usage             1379 / 54
#30 tool.started            bash {"command":"pwd"}
#31 tool.completed          /Users/a/Desktop/harness/harness9
#32 text.delta (content)    ...
#35 model.finished          has_tool_calls=false
#36 model.usage             1412 / 20
#37 run.completed           2 turns
```

### 12.2 完整 SSE 请求示例

```bash
# 将 TOKEN 换成服务启动日志中的 API token
# 创建
curl -sS -X POST http://127.0.0.1:8787/runs \
  -H "Authorization: Bearer $TOKEN" \
  -H 'Content-Type: application/json' \
  -d '{"prompt":"运行 pwd 并只回复路径"}'

# 订阅（从 #10 续传）
curl -N http://127.0.0.1:8787/runs/<run_id>/events \
  -H "Authorization: Bearer $TOKEN" \
  -H 'Last-Event-ID: 10'

# 取消
curl -X POST http://127.0.0.1:8787/runs/<run_id>/cancel \
  -H "Authorization: Bearer $TOKEN" \
  -H 'Content-Type: application/json'
```

### 12.3 代码地图

| 关注点 | 文件 |
|--------|------|
| 事件类型/载荷 | `internal/agentevent/event.go` |
| Provider 归一化 | `internal/modelprovider/provider.go`、`adapter.go` |
| Agent Loop | `internal/agentengine/engine.go`、`prompt.go` |
| Run 日志/回放 | `internal/runs/run.go`、`manager.go` |
| HTTP 路由/SSE | `internal/httpapi/server.go`、`sse.go` |
| 服务入口 | `cmd/harness9-server/main.go` |
| 前端 SSE/去重/rAF | `web/src/lib/sse.ts`、`dedup.ts`、`rafBuffer.ts` |
| 前端状态机 | `web/src/hooks/useAgentRun.ts` |
| 桌面入口 | `desktop/sse_console.go`、`desktop/main.go` |
