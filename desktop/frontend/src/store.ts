// store.ts — zustand 全局状态：会话、时间线、流式缓冲、审批队列。
// 事件装配语义：流式 delta 进缓冲、工具卡片按事件插值、done/error 收尾；
// 审批不阻塞事件消费。
//（appservice 泵已解耦），多审批排队展示。
import { create } from "zustand";
import type {
  AgentEvent,
  ApprovalData,
  ChatItem,
  DiffResult,
  InitResult,
  ModelInfo,
  PermissionModeOption,
  PlanItem,
  SandboxInfo,
  SessionInfo,
  Settings,
  SubAgentPayload,
  TokenUpdatePayload,
  ToolCallPayload,
  ToolResultPayload,
} from "./types";

let itemSeq = 0;
const nextKey = (prefix: string) => `${prefix}_${++itemSeq}`;

export type Panel = "plan" | "diff" | "runtime" | "memory" | null;
export interface UiState {
  tokens: TokenUpdatePayload | null;
  switching: boolean;
  activeMode: string;
  draft: string;
  // Inactive drafts only. Session IDs are shared between project directories.
  drafts: Map<string, Map<string, string>>;
  setDraft: (value: string) => void;
  phase: "loading" | "welcome" | "ready";
  version: string;
  workDir: string;
  recentDirs: string[];

  sessions: SessionInfo[];
  activeSession: SessionInfo | null;
  items: ChatItem[];

  running: boolean;
  modelInfo: ModelInfo;
  sandboxLabel: string;
  sandboxStatus: SandboxInfo[];
  degradedReason: string;
  skills: string[];
  settings: Settings;
  permissionModes: PermissionModeOption[];

  plan: PlanItem[];
  approvals: ApprovalData[];
  diff: DiffResult | null;

  // 流式中间态
  streamingAssistant: string;
  streamingThinking: string;

  // UI 面板
  rightTab: Panel;
  settingsOpen: boolean;
  errorMsg: string;
  quitConfirmOpen: boolean;

  // actions
  initFromResult: (r: InitResult) => void;
  setWelcome: (recent: string[]) => void;
  handleEvent: (evt: AgentEvent) => void;
  send: (prompt: string) => Promise<void>;
  interrupt: () => Promise<void>;
  newSession: () => Promise<void>;
  openSession: (id: string) => Promise<void>;
  deleteSession: (id: string) => Promise<void>;
  renameSession: (id: string, title: string) => Promise<void>;
  respondApproval: (id: string, approved: boolean, feedback: string, remember: boolean) => Promise<void>;
  compact: () => Promise<void>;
  refreshPlan: () => Promise<void>;
  refreshDiff: () => Promise<void>;
  refreshSandbox: () => Promise<void>;
  saveSettings: (model: string, permissionMode: string, sandboxBackend: string) => Promise<string>;
  initialize: (workDir: string) => Promise<void>;
  setRightTab: (tab: Panel) => void;
  setSettingsOpen: (open: boolean) => void;
  setQuitConfirmOpen: (open: boolean) => void;
  confirmQuit: () => Promise<void>;
  setError: (message: string) => void;
  clearError: () => void;
}

const App = () => window.go.main.App;

function switchDraft(state: UiState, workDir: string, sessionID: string) {
  const drafts = new Map(state.drafts);
  if (state.activeSession && state.draft) {
    const id = state.activeSession.id;
    drafts.set(id, new Map(drafts.get(id)).set(state.workDir, state.draft));
  }
  const saved = drafts.get(sessionID);
  const draft = saved?.get(workDir) ?? "";
  if (saved?.has(workDir)) {
    const rest = new Map(saved);
    rest.delete(workDir);
    if (rest.size) drafts.set(sessionID, rest);
    else drafts.delete(sessionID);
  }
  return { drafts, draft };
}

export const useStore = create<UiState>((set, get) => ({
  phase: "loading",
  switching: false,
  activeMode: "default",
  draft: "",
  drafts: new Map(),
  setDraft: (draft) => set({ draft }),
  version: "",
  workDir: "",
  recentDirs: [],

  sessions: [],
  activeSession: null,
  items: [],

  running: false,
  modelInfo: { model: "", context_window: 0 },
  sandboxLabel: "",
  sandboxStatus: [],
  degradedReason: "",
  skills: [],
  settings: {},
  permissionModes: [],

  plan: [],
  approvals: [],
  diff: null,

  streamingAssistant: "",
  streamingThinking: "",
  tokens: null,

  rightTab: null,
  settingsOpen: false,
  errorMsg: "",
  quitConfirmOpen: false,

  // ---- 初始化 ----

  setWelcome: (recent) => set({ phase: "welcome", recentDirs: recent }),

  initFromResult: (r) => {
    set({
      phase: "ready",
      version: r.version,
      workDir: r.work_dir,
      sessions: r.sessions ?? [],
      ...switchDraft(get(), r.work_dir, r.active_session.id),
      diff: null, errorMsg: "",
      activeMode: r.settings.permission_mode || "default",
      activeSession: r.active_session,
      items: (r.items ?? []).map(historyToChatItem),
      plan: r.plan ?? [],
      modelInfo: r.model_info,
      sandboxLabel: r.sandbox_label,
      sandboxStatus: r.sandbox_status ?? [],
      degradedReason: r.degraded_reason ?? "",
      skills: r.skills ?? [],
      settings: r.settings,
      permissionModes: r.permission_modes,
      running: false,
      streamingAssistant: "",
      streamingThinking: "",
      tokens: null,
      approvals: [],
      rightTab: null,
    });
  },

  initialize: async (workDir) => {
    const r = await App().Initialize(workDir);
    get().initFromResult(r);
    get().refreshDiff().catch(() => {});
  },

  // ---- 事件装配 ----

  handleEvent: (evt) => {
    const s = get();
    switch (evt.type) {
      case "action_delta":
        set({ streamingAssistant: s.streamingAssistant + String(evt.data ?? "") });
        break;
      case "thinking_delta":
        set({ streamingThinking: s.streamingThinking + String(evt.data ?? "") });
        break;
      case "tool_start": {
        const tc = evt.data as ToolCallPayload;
        flushStreaming(set);
        const card: ChatItem = {
          key: nextKey("tool"), kind: "tool", toolCallId: tc.id, toolName: tc.name,
          toolArgs: normalizeToolArgs(tc.arguments), running: true,
        };
        set((st) => ({ items: [...st.items, card] }));
        break;
      }
      case "tool_result": {
        const { Result: result, Duration } = evt.data as ToolResultPayload;
        const items = [...s.items];
        const index = items.findIndex((item) => item.running && item.toolCallId === result.tool_call_id);
        const card: ChatItem = index < 0
          ? { key: nextKey("tool"), kind: "tool", toolCallId: result.tool_call_id, toolName: "工具" }
          : items[index];
        items[index < 0 ? items.length : index] = {
          ...card, toolOutput: result.output, isError: result.is_error,
          running: false, durationMs: nsToMs(Duration),
        };
        set({ items });
        if (card.toolName === "plan_write") void get().refreshPlan();
        break;
      }
      case "token_update":
        set({ tokens: evt.data as TokenUpdatePayload });
        break;
      case "compaction": {
        const rec = evt.data as Record<string, number | string>;
        flushStreaming(set);
        set((st) => ({
          items: [
            ...st.items,
            {
              key: nextKey("notice"),
              kind: "notice",
              title: "上下文已压缩",
              text: `tokens ${rec?.tokens_before ?? "?"} → ${rec?.tokens_after ?? "?"}`,
            },
          ],
        }));
        break;
      }
      case "sub_agent": {
        const sp = evt.data as SubAgentPayload;
        set((st) => {
          const items = [...st.items];
          const last = items[items.length - 1];
          const line = subAgentLine(sp);
          if (last && last.kind === "subagent" && last.agentName === sp.agent_name) {
            items[items.length - 1] = { ...last, lines: [...(last.lines ?? []), line] };
          } else {
            items.push({ key: nextKey("subagent"), kind: "subagent", agentName: sp.agent_name, lines: [line] });
          }
          return { items };
        });
        break;
      }
      case "approval_required": {
        const ad = evt.data as ApprovalData;
        set({ approvals: [...s.approvals, ad] });
        break;
      }
      case "error":
      case "done": {
        flushStreaming(set);
        const items = get().items.map((item) => item.running
          ? { ...item, running: false, isError: true, toolOutput: "未收到结果" }
          : item);
        if (evt.type === "error") items.push({ key: nextKey("error"), kind: "error", text: String(evt.data ?? "未知错误") });
        set({ running: false, approvals: [], items });
        void get().refreshPlan();
        void get().refreshDiff();
        const active = get().activeSession;
        App().ListSessions().then((sessions) => {
          if (get().activeSession === active && !get().switching) {
            set({ sessions, activeSession: sessions.find((x) => x.id === active?.id) ?? active });
          }
        }).catch(reportError);
        break;
      }
    }
  },

  // ---- 动作 ----

  send: async (prompt) => {
    const s = get();
    if (s.running || s.switching || !prompt.trim()) return;
    set((st) => ({
      running: true,
      streamingAssistant: "",
      streamingThinking: "",
      items: [...st.items, { key: nextKey("user"), kind: "user", text: prompt }],
    }));
    try {
      await App().SendMessage(prompt);
    } catch (e) {
      set((st) => ({
        running: false,
        items: [...st.items, { key: nextKey("error"), kind: "error", text: String(e) }],
      }));
    }
  },

  interrupt: async () => {
    await App().Interrupt().catch(reportError);
  },

  newSession: () => get().openSession(""),

  openSession: async (id) => {
    if (get().running || get().switching) return;
    set({ switching: true });
    try {
      const view = await (id ? App().OpenSession(id) : App().NewSession());
      set({
        sessions: view.sessions, activeSession: view.active,
        items: (view.items ?? []).map(historyToChatItem),
        plan: view.plan ?? [], tokens: null, approvals: [],
        ...switchDraft(get(), get().workDir, view.active.id),
        streamingAssistant: "", streamingThinking: "", rightTab: null,
        activeMode: get().settings.permission_mode || "default",
      });
      void get().refreshDiff();
    } catch (e) {
      reportError(e);
    } finally {
      set({ switching: false });
    }
  },

  deleteSession: async (id) => {
    if (get().running || get().switching) return;
    set({ switching: true });
    try {
      const sessions = (await App().DeleteSession(id)) ?? [];
      const drafts = new Map(get().drafts);
      drafts.delete(id);
      set({ sessions, drafts });
      if (get().activeSession?.id === id) {
        set({ switching: false, activeSession: null, items: [], plan: [], draft: "" });
        await get().openSession(sessions[0]?.id ?? "");
      }
    } finally {
      set({ switching: false });
    }
  },

  renameSession: async (id, title) => {
    await App().RenameSession(id, title);
    set((st) => ({
      sessions: st.sessions.map((x) => (x.id === id ? { ...x, title } : x)),
      activeSession:
        st.activeSession?.id === id ? { ...st.activeSession, title } : st.activeSession,
    }));
  },

  respondApproval: async (id, approved, feedback, remember) => {
    set((st) => ({ approvals: st.approvals.filter((a) => a.id !== id) }));
    try {
      await App().RespondApproval(id, approved, feedback, remember);
    } catch (e) {
      set({ errorMsg: String(e) });
    }
  },

  compact: async () => {
    try {
      if (get().running || get().switching) return;
      set({ switching: true });
      await App().Compact().finally(() => set({ switching: false }));
    } catch (e) {
      set({ errorMsg: String(e) });
    }
  },

  refreshPlan: async () => {
    const id = get().activeSession?.id;
    const plan = await App().GetCurrentPlan().catch(reportError);
    if (get().activeSession?.id === id) set({ plan: plan || [] });
  },

  refreshDiff: async () => {
    const dir = get().workDir;
    const diff = await App().GetSessionDiff().catch(reportError);
    if (get().workDir === dir) set({ diff: diff || null });
  },

  refreshSandbox: async () => {
    try {
      set({ sandboxStatus: (await App().GetSandboxStatus()) ?? [] });
    } catch {
      /* 忽略 */
    }
  },

  saveSettings: async (model, permissionMode, sandboxBackend) => {
    const hint = await App().SaveSettings(model, permissionMode, sandboxBackend);
    set((st) => ({ settings: { ...st.settings, model, permission_mode: permissionMode, sandbox_backend: sandboxBackend } }));
    return hint ?? "";
  },

  setRightTab: (tab) => set({ rightTab: tab }),
  setSettingsOpen: (open) => set({ settingsOpen: open }),
  setQuitConfirmOpen: (open) => set({ quitConfirmOpen: open }),
  confirmQuit: async () => {
    await window.go.main.App.ConfirmQuit();
  },
  setError: (message) => set({ errorMsg: message }),
  clearError: () => set({ errorMsg: "" }),
}));

export function reportError(error: unknown) {
  useStore.getState().setError(String(error));
}

// flushStreaming 把流式缓冲固化为时间线条目。
function flushStreaming(set: (fn: (st: UiState) => Partial<UiState>) => void) {
  set((st) => {
    const additions: ChatItem[] = [];
    if (st.streamingThinking) {
      additions.push({ key: nextKey("thinking"), kind: "thinking", text: st.streamingThinking });
    }
    if (st.streamingAssistant) {
      additions.push({ key: nextKey("assistant"), kind: "assistant", text: st.streamingAssistant });
    }
    if (additions.length === 0) return {};
    return {
      items: [...st.items, ...additions],
      streamingThinking: "",
      streamingAssistant: "",
    };
  });
}

// historyToChatItem 把后端历史条目映射为 UI 时间线（工具卡片含结果回填）。
function historyToChatItem(h: import("./types").HistoryItem): ChatItem {
  if (h.kind === "tool") {
    return {
      key: nextKey("tool"),
      kind: "tool",
      toolCallId: h.tool_call_id,
      toolName: h.tool_name,
      toolArgs: h.tool_args,
      toolOutput: h.pending ? "上次运行未返回结果" : h.tool_output,
      isError: h.is_error || h.pending,
      running: false,
    };
  }
  return { key: nextKey(h.kind), kind: h.kind as ChatItem["kind"], text: h.text };
}

// subAgentLine 把子代理进度事件渲染为一行摘要。
function subAgentLine(sp: SubAgentPayload): string {
  switch (sp.kind) {
    case "start":
      return `▶ ${sp.agent_name} 启动`;
    case "delta":
      return sp.text;
    case "tool_start":
      return `🔧 ${sp.tool_name}`;
    case "tool_result":
      return sp.is_error ? `✗ ${sp.tool_name} 失败` : `✓ ${sp.tool_name}`;
    case "done":
      return `■ ${sp.agent_name} 完成`;
    case "error":
      return `✗ ${sp.text}`;
    default:
      return sp.text || sp.kind;
  }
}

// normalizeToolArgs 把 json.RawMessage 经事件桥到达的参数统一为 JSON 文本。
// 事件路径是对象、历史路径是字符串；不归一化会让 argPreview 的 JSON.parse
// 与 args.slice 对对象抛 TypeError，直接白屏。
function normalizeToolArgs(args: unknown): string {
  if (args == null) return "";
  if (typeof args === "string") return args;
  try {
    return JSON.stringify(args);
  } catch {
    return String(args);
  }
}

// nsToMs 把 Go time.Duration（纳秒）转为毫秒展示值。
function nsToMs(ns: number): number {
  if (!ns || ns <= 0) return 0;
  return Math.round(ns / 1e6);
}

// formatTokens 千分位缩写（12.3k / 1.2M）。
export function formatTokens(n: number): string {
  if (n >= 1_000_000) return (n / 1_000_000).toFixed(1) + "M";
  if (n >= 1_000) return (n / 1_000).toFixed(1) + "k";
  return String(n);
}
