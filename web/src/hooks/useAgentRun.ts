import { useCallback, useEffect, useReducer, useRef } from "react";
import type {
  AgentEvent,
  AgentEventType,
  ApiInfo,
  ChatMessage,
  ModelFinishedData,
  ModelUsageData,
  RunCancelledData,
  RunCompletedData,
  RunFailedData,
  RunStatus,
  StreamStatus,
  TaskStartedData,
  TextDeltaData,
  TimelineEntry,
  ToolCard,
  ToolCompletedData,
  ToolStartedData,
} from "../types";
import { cancelRun, createRun, getInfo } from "../lib/api";
import { buildHistory } from "../lib/history";
import { RafDeltaBuffer } from "../lib/rafBuffer";
import { RunEventStream } from "../lib/sse";
import { keepTools } from "../lib/transcript";

export interface AgentState {
  messages: ChatMessage[];
  streaming: { content: string; thinking: string } | null;
  tools: ToolCard[];
  timeline: TimelineEntry[];
  usage: {
    inputTokens: number;
    outputTokens: number;
    totalTokens: number;
    contextWindow: number;
  };
  runID: string | null;
  runStatus: RunStatus | null;
  busy: boolean;
  streamStatus: StreamStatus;
  streamDetail: string;
  seq: number;
  /** 本次 run 收到的第一个事件 seq（每个新 run 都从 1 开始）。 */
  firstSeq: number;
  error: string;
  info: ApiInfo | null;
  infoError: string;
}

type Action =
  | { type: "send"; message: ChatMessage }
  | { type: "run_created"; runID: string }
  | { type: "flush"; content: string; thinking: string; seq: number }
  | { type: "event"; event: AgentEvent; seq: number }
  | { type: "stream_status"; status: StreamStatus; detail?: string }
  | { type: "error"; message: string; stopBusy?: boolean }
  | { type: "dismiss_error" }
  | { type: "reset" }
  | { type: "info"; info: ApiInfo }
  | { type: "info_error"; message: string };

export const initialState: AgentState = {
  messages: [],
  streaming: null,
  tools: [],
  timeline: [],
  usage: { inputTokens: 0, outputTokens: 0, totalTokens: 0, contextWindow: 0 },
  runID: null,
  runStatus: null,
  busy: false,
  streamStatus: "idle",
  streamDetail: "",
  seq: 0,
  firstSeq: 0,
  error: "",
  info: null,
  infoError: "",
};

const MAX_TIMELINE = 400;

function appendTimeline(
  list: TimelineEntry[],
  entry: TimelineEntry,
): TimelineEntry[] {
  const next = [...list, entry];
  return next.length > MAX_TIMELINE ? next.slice(next.length - MAX_TIMELINE) : next;
}

function eventID(seq: number, type: AgentEventType): string {
  return `${seq}_${type}`;
}

function durationText(ms?: number): string | undefined {
  if (!ms || ms <= 0) return undefined;
  if (ms < 1000) return `${ms}ms`;
  return `${(ms / 1000).toFixed(1)}s`;
}

function addTool(
  tools: ToolCard[],
  tool: ToolCard,
): ToolCard[] {
  const index = tools.findIndex((item) => item.toolCallId === tool.toolCallId);
  if (index < 0) return [...tools, tool];
  const next = tools.slice();
  next[index] = { ...next[index], ...tool };
  return next;
}

function finalizeStreaming(
  state: AgentState,
  status: "completed" | "cancelled" | "failed",
  fallbackOutput = "",
): Pick<AgentState, "messages" | "streaming" | "busy" | "runStatus"> {
  const content = state.streaming?.content || fallbackOutput;
  const thinking = state.streaming?.thinking ?? "";
  const messages =
    content || thinking
      ? [
          ...state.messages,
          {
            id: `assistant_${state.runID ?? "run"}_${state.messages.length}`,
            role: "assistant" as const,
            content,
            thinking: thinking || undefined,
            status,
          },
        ]
      : state.messages;
  return { messages, streaming: null, busy: false, runStatus: status };
}

function baseReducer(state: AgentState, action: Action): AgentState {
  switch (action.type) {
    case "send":
      return {
        ...state,
        messages: [...keepTools(state.messages, state.tools), action.message],
        streaming: null,
        tools: [],
        timeline: [],
        usage: {
          inputTokens: 0,
          outputTokens: 0,
          totalTokens: 0,
          contextWindow: state.info ? state.usage.contextWindow : 0,
        },
        runID: null,
        runStatus: "running",
        busy: true,
        streamStatus: "connecting",
        streamDetail: "",
        seq: 0,
        firstSeq: 0,
        error: "",
      };

    case "run_created":
      return {
        ...state,
        runID: action.runID,
        runStatus: "running",
        busy: true,
      };

    case "flush": {
      if (!state.streaming) return state;
      return {
        ...state,
        seq: Math.max(state.seq, action.seq),
        streaming: {
          content: state.streaming.content + action.content,
          thinking: state.streaming.thinking + action.thinking,
        },
      };
    }

    case "stream_status":
      return {
        ...state,
        streamStatus: action.status,
        streamDetail: action.detail ?? "",
      };

    case "error":
      return {
        ...state,
        error: action.message,
        busy: action.stopBusy ? false : state.busy,
      };

    case "dismiss_error":
      return { ...state, error: "" };

    case "reset":
      return {
        ...initialState,
        info: state.info,
        infoError: state.infoError,
      };

    case "info":
      return {
        ...state,
        info: action.info,
        infoError: "",
        usage: {
          ...state.usage,
          contextWindow: state.usage.contextWindow || 0,
        },
      };

    case "info_error":
      return { ...state, infoError: action.message };

    case "event": {
      const event = action.event;
      const seq = Math.max(state.seq, action.seq);
      switch (event.type) {
        case "task.started": {
          const data = (event.data ?? {}) as TaskStartedData;
          return {
            ...state,
            seq,
            runID: event.run_id,
            runStatus: "running",
            busy: true,
            streaming: state.streaming ?? { content: "", thinking: "" },
            timeline: appendTimeline(state.timeline, {
              id: eventID(seq, event.type),
              seq,
              type: event.type,
              title: "任务开始",
              detail: [
                data.model ? `模型 ${data.model}` : "",
                typeof data.tool_count === "number" ? `${data.tool_count} 个工具` : "",
              ]
                .filter(Boolean)
                .join(" · "),
              tone: "info",
              at: Date.now(),
            }),
          };
        }

        // 正常情况下 text.delta 已由 rAF 缓冲合批，不会走到这里；
        // 该分支用于没有缓冲（例如异常重建）时的兜底渲染。
        case "text.delta": {
          const data = (event.data ?? {}) as TextDeltaData;
          const streaming = state.streaming ?? { content: "", thinking: "" };
          return {
            ...state,
            seq,
            streaming:
              data.kind === "thinking"
                ? { ...streaming, thinking: streaming.thinking + data.text }
                : { ...streaming, content: streaming.content + data.text },
          };
        }

        case "tool.started": {
          const data = (event.data ?? {}) as ToolStartedData;
          const argumentsText =
            typeof data.arguments === "string"
              ? data.arguments
              : data.arguments
                ? JSON.stringify(data.arguments, null, 2)
                : "";
          return {
            ...state,
            seq,
            tools: addTool(state.tools, {
              toolCallId: data.tool_call_id,
              name: data.name,
              argumentsText,
              running: true,
              turn: event.turn,
            }),
            timeline: appendTimeline(state.timeline, {
              id: eventID(seq, event.type),
              seq,
              type: event.type,
              turn: event.turn,
              title: `调用工具 · ${data.name}`,
              detail: summarizeArguments(argumentsText),
              tone: "info",
              at: Date.now(),
            }),
          };
        }

        case "tool.completed": {
          const data = (event.data ?? {}) as ToolCompletedData;
          const existing = state.tools.find(
            (tool) => tool.toolCallId === data.tool_call_id,
          );
          return {
            ...state,
            seq,
            tools: addTool(state.tools, {
              toolCallId: data.tool_call_id,
              name: data.name || existing?.name || "(unknown)",
              argumentsText: existing?.argumentsText ?? "",
              output: data.output,
              isError: data.is_error,
              running: false,
              durationMs: data.duration_ms,
              turn: event.turn,
            }),
            timeline: appendTimeline(state.timeline, {
              id: eventID(seq, event.type),
              seq,
              type: event.type,
              turn: event.turn,
              title: `${data.is_error ? "工具失败" : "工具完成"} · ${data.name}`,
              detail: [durationText(data.duration_ms), outputPreview(data.output)]
                .filter(Boolean)
                .join(" · "),
              tone: data.is_error ? "danger" : "success",
              at: Date.now(),
            }),
          };
        }

        case "model.finished": {
          const data = (event.data ?? {}) as ModelFinishedData;
          return {
            ...state,
            seq,
            timeline: appendTimeline(state.timeline, {
              id: eventID(seq, event.type),
              seq,
              type: event.type,
              turn: event.turn,
              title: `Turn ${data.turn} · 模型完成`,
              detail:
                data.tool_call_count > 0
                  ? `请求 ${data.tool_call_count} 个工具`
                  : "生成最终回答",
              tone: "muted",
              at: Date.now(),
            }),
          };
        }

        case "model.usage": {
          const data = (event.data ?? {}) as ModelUsageData;
          return {
            ...state,
            seq,
            usage: {
              inputTokens: state.usage.inputTokens + (data.input_tokens || 0),
              outputTokens: state.usage.outputTokens + (data.output_tokens || 0),
              totalTokens: state.usage.totalTokens + (data.total_tokens || 0),
              contextWindow: data.context_window || state.usage.contextWindow,
            },
            timeline: appendTimeline(state.timeline, {
              id: eventID(seq, event.type),
              seq,
              type: event.type,
              turn: event.turn,
              title: `Turn ${data.turn} · Token 用量`,
              detail: `输入 ${data.input_tokens} · 输出 ${data.output_tokens}`,
              tone: "muted",
              at: Date.now(),
            }),
          };
        }

        case "run.completed": {
          const data = (event.data ?? {}) as RunCompletedData;
          return {
            ...state,
            ...finalizeStreaming(state, "completed", data.output),
            seq,
            timeline: appendTimeline(state.timeline, {
              id: eventID(seq, event.type),
              seq,
              type: event.type,
              title: "任务完成",
              detail: [`${data.turns} 轮`, durationText(data.duration_ms)]
                .filter(Boolean)
                .join(" · "),
              tone: "success",
              at: Date.now(),
            }),
          };
        }

        case "run.failed": {
          const data = (event.data ?? {}) as RunFailedData;
          return {
            ...state,
            ...finalizeStreaming(state, "failed"),
            seq,
            error: data.message || "任务执行失败",
            timeline: appendTimeline(state.timeline, {
              id: eventID(seq, event.type),
              seq,
              type: event.type,
              title: "任务失败",
              detail: [data.code, data.message].filter(Boolean).join(" · "),
              tone: "danger",
              at: Date.now(),
            }),
          };
        }

        case "run.cancelled": {
          const data = (event.data ?? {}) as RunCancelledData;
          return {
            ...state,
            ...finalizeStreaming(state, "cancelled"),
            seq,
            timeline: appendTimeline(state.timeline, {
              id: eventID(seq, event.type),
              seq,
              type: event.type,
              title: "任务已取消",
              detail: data.reason || undefined,
              tone: "warning",
              at: Date.now(),
            }),
          };
        }

        default:
          return { ...state, seq };
      }
    }

    default:
      return state;
  }
}

// reducer 包装：记录本次 run 的首个事件 seq。
// text.delta 先经过 rAF 缓冲，因此 flush 与 event 两条路径都可能成为首事件。
export function reducer(state: AgentState, action: Action): AgentState {
  const next = baseReducer(state, action);
  if (
    (action.type === "flush" || action.type === "event") &&
    next.firstSeq === 0 &&
    action.seq > 0
  ) {
    return { ...next, firstSeq: action.seq };
  }
  return next;
}

function summarizeArguments(text: string): string | undefined {
  if (!text) return undefined;
  const compact = text.replace(/\s+/g, " ").trim();
  return compact.length > 120 ? `${compact.slice(0, 117)}…` : compact;
}

function outputPreview(output: string): string | undefined {
  if (!output) return undefined;
  const singleLine = output.split("\n")[0].trim();
  return singleLine.length > 100 ? `${singleLine.slice(0, 97)}…` : singleLine;
}

function errorText(error: unknown): string {
  if (error instanceof Error) return error.message;
  return String(error);
}

export function useAgentRun() {
  const [state, dispatch] = useReducer(reducer, initialState);
  const stateRef = useRef(state);
  stateRef.current = state;

  const lastSeqRef = useRef(0);
  const bufferRef = useRef<RafDeltaBuffer | null>(null);
  // StrictMode 会模拟一次“卸载 → 重新挂载”：卸载阶段的 dispose 会清空 ref，
  // 但不会重新 render。因此 buffer 的创建必须同时发生在 render 与 effect 中，
  // 否则开发模式下 token 缓冲会丢失。
  const makeBuffer = () =>
    new RafDeltaBuffer((content, thinking) => {
      dispatch({
        type: "flush",
        content,
        thinking,
        seq: lastSeqRef.current,
      });
    });
  if (!bufferRef.current) {
    bufferRef.current = makeBuffer();
  }

  const streamRef = useRef<RunEventStream | null>(null);
  const sendingRef = useRef(false);
  // 会话代际：reset/卸载会让在途的 createRun 响应失效，避免旧 run 污染新会话。
  const generationRef = useRef(0);

  useEffect(() => {
    if (!bufferRef.current) {
      bufferRef.current = makeBuffer();
    }
    const stream = new RunEventStream({
      onEvent: (event, seq) => {
        lastSeqRef.current = seq;
        if (event.type === "text.delta") {
          const data = (event.data ?? {}) as TextDeltaData;
          if (data.text) {
            bufferRef.current?.push(
              data.kind === "thinking" ? "thinking" : "content",
              data.text,
            );
          }
          return;
        }
        // 非文本事件是明确的时间线边界：先固化缓冲，再推进状态，
        // 避免工具卡片出现在上一段文本之前。
        bufferRef.current?.flushNow();
        dispatch({ type: "event", event, seq });
      },
      onStatus: (status, detail) => {
        dispatch({ type: "stream_status", status, detail });
        if (status === "error") {
          dispatch({
            type: "error",
            message: detail ?? "SSE 连接失败，请检查后端是否在运行",
          });
        }
      },
      onProtocolError: (message) => {
        dispatch({ type: "error", message });
      },
    });
    streamRef.current = stream;
    return () => {
      generationRef.current += 1;
      stream.stop();
      streamRef.current = null;
    };
  }, []);

  useEffect(() => {
    return () => {
      bufferRef.current?.dispose();
      bufferRef.current = null;
    };
  }, []);

  useEffect(() => {
    let alive = true;
    getInfo()
      .then((info) => {
        if (alive) dispatch({ type: "info", info });
      })
      .catch((error: unknown) => {
        if (alive) {
          dispatch({
            type: "info_error",
            message: `后端未连接：${errorText(error)}`,
          });
        }
      });
    return () => {
      alive = false;
    };
  }, []);

  const send = useCallback(async (input: string) => {
    const current = stateRef.current;
    const prompt = input.trim();
    if (!prompt || current.busy || sendingRef.current) return;
    const generation = ++generationRef.current;
    sendingRef.current = true;

    const history = buildHistory(current.messages);

    dispatch({
      type: "send",
      message: {
        id: `user_${Date.now()}`,
        role: "user",
        content: prompt,
      },
    });
    lastSeqRef.current = 0;

    try {
      const created = await createRun(prompt, history);
      if (generation !== generationRef.current) {
        // 新对话已经重置会话：取消这个刚创建但已无归属的 run。
        void cancelRun(created.run_id).catch(() => {});
        return;
      }
      dispatch({ type: "run_created", runID: created.run_id });
      streamRef.current?.start(created.run_id, 0);
    } catch (error) {
      if (generation !== generationRef.current) return;
      dispatch({
        type: "error",
        message: errorText(error),
        stopBusy: true,
      });
    } finally {
      if (generation === generationRef.current) {
        sendingRef.current = false;
      }
    }
  }, []);

  const cancel = useCallback(async () => {
    const runID = stateRef.current.runID;
    if (!runID) return;
    try {
      await cancelRun(runID);
    } catch (error) {
      dispatch({ type: "error", message: errorText(error) });
    }
  }, []);

  const reset = useCallback(() => {
    generationRef.current += 1;
    sendingRef.current = false;
    streamRef.current?.stop();
    bufferRef.current?.flushNow();
    lastSeqRef.current = 0;
    dispatch({ type: "reset" });
  }, []);

  const retryConnection = useCallback(() => {
    dispatch({ type: "dismiss_error" });
    streamRef.current?.retry();
  }, []);

  const dismissError = useCallback(() => {
    dispatch({ type: "dismiss_error" });
  }, []);

  return {
    state,
    send,
    cancel,
    reset,
    retryConnection,
    dismissError,
  };
}
