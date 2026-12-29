// 前后端共享协议的类型镜像。字段名与 Go 侧 JSON tag 保持一致（snake_case）。

export type AgentEventType =
  | "task.started"
  | "text.delta"
  | "tool.started"
  | "tool.completed"
  | "model.finished"
  | "model.usage"
  | "run.completed"
  | "run.failed"
  | "run.cancelled";

export type RunStatus = "running" | "completed" | "failed" | "cancelled";

export interface AgentEvent<T = unknown> {
  /** 服务端单调递增的事件序号；SSE 的 id 字段与之一致。 */
  seq_id: number;
  run_id: string;
  type: AgentEventType;
  turn?: number;
  timestamp: string;
  data?: T;
}

export interface TaskStartedData {
  prompt: string;
  model?: string;
  work_dir?: string;
  tool_count: number;
}

export interface TextDeltaData {
  text: string;
  kind: "content" | "thinking";
}

export interface ToolStartedData {
  tool_call_id: string;
  name: string;
  arguments?: unknown;
}

export interface ToolCompletedData {
  tool_call_id: string;
  name: string;
  output: string;
  is_error: boolean;
  duration_ms: number;
}

export interface ModelFinishedData {
  turn: number;
  has_tool_calls: boolean;
  tool_call_count: number;
  content_chars: number;
}

export interface ModelUsageData {
  turn: number;
  input_tokens: number;
  output_tokens: number;
  total_tokens: number;
  context_window?: number;
}

export interface RunCompletedData {
  turns: number;
  duration_ms: number;
  output?: string;
}

export interface RunFailedData {
  code: string;
  message: string;
  turns: number;
  duration_ms?: number;
}

export interface RunCancelledData {
  reason: string;
  turns: number;
  duration_ms?: number;
}

export interface RunSnapshot {
  run_id: string;
  status: RunStatus;
  model?: string;
  created_at: string;
  finished_at?: string;
  last_seq_id: number;
  event_count: number;
  cancel_requested: boolean;
}

export interface CreateRunResponse {
  run_id: string;
  status: RunStatus;
  events_url: string;
  cancel_url: string;
  created_at: string;
}

export interface EndpointInfo {
  method: string;
  path: string;
  description: string;
}

export interface ApiInfo {
  name: string;
  version: string;
  model: string;
  work_dir: string;
  provider: string;
  event_types: string[];
  endpoints: EndpointInfo[];
  heartbeat_seconds: number;
}

// ---- 前端视图模型 ----

export interface ChatMessage {
  id: string;
  role: "user" | "assistant";
  content: string;
  thinking?: string;
  /** Tool calls of this run, kept when the next run starts. */
  tools?: ToolCard[];
  /**
   * assistant 消息的最终状态。streaming 由独立的 streaming 字段承载，
   * 只有终态消息才进入 messages 数组。
   */
  status?: "completed" | "cancelled" | "failed";
}

export interface ToolCard {
  toolCallId: string;
  name: string;
  argumentsText: string;
  output?: string;
  isError?: boolean;
  running: boolean;
  durationMs?: number;
  turn?: number;
}

export interface TimelineEntry {
  id: string;
  seq: number;
  type: AgentEventType;
  turn?: number;
  title: string;
  detail?: string;
  tone: "info" | "success" | "warning" | "danger" | "muted";
  at: number;
}

export type StreamStatus =
  | "idle"
  | "connecting"
  | "open"
  | "reconnecting"
  | "closed"
  | "error";

export interface UsageState {
  inputTokens: number;
  outputTokens: number;
  totalTokens: number;
  contextWindow: number;
}
