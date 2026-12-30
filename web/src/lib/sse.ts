import type { AgentEvent, AgentEventType, StreamStatus } from "../types";
import { API_BASE } from "./api";
import { withTokenQuery } from "./auth";
import { SeqTracker } from "./dedup";

const EVENT_TYPES: AgentEventType[] = [
  "task.started",
  "text.delta",
  "tool.started",
  "tool.completed",
  "model.finished",
  "model.usage",
  "run.completed",
  "run.failed",
  "run.cancelled",
];

const TERMINAL_TYPES = new Set<AgentEventType>([
  "run.completed",
  "run.failed",
  "run.cancelled",
]);

export interface RunEventStreamOptions {
  onEvent: (event: AgentEvent, seq: number) => void;
  onStatus: (status: StreamStatus, detail?: string) => void;
  onProtocolError?: (message: string) => void;
  /** 最大连续重连次数；超过后进入 error 状态。 */
  maxAttempts?: number;
}

/**
 * RunEventStream 封装 EventSource 的订阅、去重与断线重连。
 *
 * 连接 URL：GET /runs/{run_id}/events?last_event_id=N
 * - 服务端优先读取标准 Last-Event-ID 头，其次读取 query；
 * - 由于 EventSource 无法自定义请求头，客户端重连时把游标放进 query，
 *   保证即使网关丢弃 Last-Event-ID 也能从正确位置续传；
 * - 每个事件先经过 SeqTracker 去重，再交给上层渲染。
 *
 * 终止事件到达后主动关闭 EventSource，避免浏览器把“服务端正常关闭”
 * 误判为断线并无限重连。
 */
export class RunEventStream {
  private source: EventSource | null = null;
  private tracker = new SeqTracker();
  private runId = "";
  private stopped = true;
  private terminal = false;
  private attempt = 0;
  private reconnectTimer: ReturnType<typeof setTimeout> | null = null;
  private readonly maxAttempts: number;

  constructor(private readonly options: RunEventStreamOptions) {
    this.maxAttempts = options.maxAttempts ?? 8;
  }

  get lastSeqId(): number {
    return this.tracker.last;
  }

  start(runId: string, afterSeq = 0): void {
    this.stop();
    this.runId = runId;
    this.tracker.reset(afterSeq);
    this.terminal = false;
    this.stopped = false;
    this.attempt = 0;
    this.connect();
  }

  stop(): void {
    this.stopped = true;
    this.closeSource();
    if (this.reconnectTimer !== null) {
      clearTimeout(this.reconnectTimer);
      this.reconnectTimer = null;
    }
  }

  /** 手动重试当前 run（连接失败后 UI 的“重试”按钮）。 */
  retry(): void {
    if (!this.runId || this.terminal) return;
    this.start(this.runId, this.tracker.last);
  }

  private connect(): void {
    if (this.stopped || this.terminal) return;
    this.options.onStatus(this.attempt === 0 ? "connecting" : "reconnecting");

    const path = withTokenQuery(
      `/runs/${encodeURIComponent(this.runId)}/events?last_event_id=${this.tracker.last}`,
    );
    const source = new EventSource(`${API_BASE}${path}`);
    this.source = source;

    source.onopen = () => {
      if (this.source !== source) return;
      this.attempt = 0;
      this.options.onStatus("open");
    };

    source.onerror = () => {
      if (this.stopped || this.terminal || this.source !== source) return;
      this.closeSource();
      this.scheduleReconnect();
    };

    for (const type of EVENT_TYPES) {
      source.addEventListener(type, (raw) => {
        if (this.source !== source) return;
        this.handleFrame(type, raw as MessageEvent<string>);
      });
    }
  }

  private handleFrame(expected: AgentEventType, message: MessageEvent<string>): void {
    let event: AgentEvent;
    try {
      event = JSON.parse(message.data) as AgentEvent;
    } catch {
      this.options.onProtocolError?.(`无法解析 ${expected} 事件 JSON`);
      return;
    }
    if (!event || typeof event !== "object" || event.type !== expected) {
      this.options.onProtocolError?.(`事件类型不匹配：SSE=${expected} data=${event?.type}`);
      return;
    }
    if (event.run_id && event.run_id !== this.runId) {
      this.options.onProtocolError?.(
        `收到其他 run 的事件：expected=${this.runId} actual=${event.run_id}`,
      );
      return;
    }

    const seqFromID = Number(message.lastEventId);
    const seq = Number.isFinite(seqFromID) && seqFromID > 0 ? seqFromID : event.seq_id;
    if (!this.tracker.accept(seq)) {
      // 重复事件：静默丢弃（这是去重的核心行为）。
      return;
    }

    const source = this.source;
    this.options.onEvent(event, seq);
    // onEvent may synchronously start a different subscription.
    if (source !== this.source) return;
    if (TERMINAL_TYPES.has(event.type)) {
      this.terminal = true;
      this.stopped = true;
      this.closeSource();
      this.options.onStatus("closed");
    }
  }

  private scheduleReconnect(): void {
    if (this.stopped || this.terminal) return;
    if (this.attempt >= this.maxAttempts) {
      this.options.onStatus("error", "连续重连失败，请检查后端是否在运行");
      return;
    }
    this.attempt += 1;
    const base = Math.min(1000 * 2 ** (this.attempt - 1), 15000);
    const jitter = Math.floor(Math.random() * 250);
    const delay = base + jitter;
    this.options.onStatus("reconnecting", `${Math.round(delay / 100) / 10}s 后重试`);
    this.reconnectTimer = setTimeout(() => {
      this.reconnectTimer = null;
      this.connect();
    }, delay);
  }

  private closeSource(): void {
    if (this.source) {
      this.source.close();
      this.source = null;
    }
  }
}
