import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { useStore } from "./store";

const active = { id: "a", title: "first", created_at: 1, updated_at: 1, msg_count: 0 };
const mock = {
  GetCurrentPlan: async () => null,
  GetSessionDiff: async () => ({ is_git_repo: false, dirty: false }),
  ListSessions: async () => [active],
  NewSession: async () => ({ sessions: [active], active, items: null, plan: null }),
  DeleteSession: async () => [],
};

beforeEach(() => {
  vi.stubGlobal("window", { go: { main: { App: mock } } });
  useStore.setState(useStore.getInitialState(), true);
});
afterEach(() => vi.unstubAllGlobals());

describe("desktop timeline", () => {
  it("merges concurrent tools in start order when results arrive in reverse", () => {
    const emit = useStore.getState().handleEvent;
    for (const id of ["a", "b"]) {
      emit({ type: "tool_start", turn: 1, data: { id, name: id, arguments: { path: id } } });
    }
    for (const id of ["b", "a"]) {
      emit({ type: "tool_result", turn: 1, data: {
        Result: { tool_call_id: id, output: id, is_error: id === "b" }, Duration: 2000000,
      } });
    }
    emit({ type: "done", turn: 1, data: null });
    expect(useStore.getState().items).toMatchObject([
      { toolName: "a", toolOutput: "a", durationMs: 2, running: false },
      { toolName: "b", toolOutput: "b", isError: true, running: false },
    ]);
  });

  it("clears the prior token estimate and creates a session after deleting the last one", async () => {
    useStore.setState({ sessions: [active], activeSession: active, tokens: { estimated_tokens: 30, context_window: 100 } });
    await useStore.getState().deleteSession("a");
    expect(useStore.getState()).toMatchObject({ activeSession: active, items: [], tokens: null, switching: false });
  });

  it("keeps a running session in place", async () => {
    useStore.setState({ running: true, draft: "next" });
    await useStore.getState().newSession();
    expect(useStore.getState().draft).toBe("next");
  });
});

describe("workspace drafts", () => {
  beforeEach(() => {
    vi.stubGlobal("window", { go: { main: { App: {
      ...mock,
      NewSession: async () => ({ active: { ...active, id: "new" }, sessions: [], items: [], plan: [] }),
      OpenSession: async (id: string) => {
        if (id === "missing") throw new Error("session unavailable");
        return { active: { ...active, id }, sessions: [], items: [], plan: [] };
      },
    } } } });
    useStore.setState({ workDir: "/one", activeSession: active, draft: "保留这行\n和空格 " });
  });

  it("restores drafts on switching, reopening and creating sessions", async () => {
    const { openSession, newSession, setDraft } = useStore.getState();
    await openSession("a");
    expect(useStore.getState().draft).toBe("保留这行\n和空格 ");
    await openSession("b");
    expect(useStore.getState().draft).toBe("");
    setDraft("next");
    await newSession();
    expect(useStore.getState().draft).toBe("");
    await openSession("a");
    expect(useStore.getState().draft).toBe("保留这行\n和空格 ");
    setDraft("");
    await openSession("b");
    expect(useStore.getState().draft).toBe("next");
    await openSession("a");
    expect(useStore.getState().draft).toBe("");
  });

  it("isolates shared session IDs by workspace and forgets deleted sessions", async () => {
    const { openSession, initFromResult, deleteSession, setDraft } = useStore.getState();
    const init = (work_dir: string) => initFromResult({
      work_dir, active_session: active, sessions: [active], items: [], plan: [], version: "",
      model_info: { model: "", context_window: 0 }, sandbox_label: "", sandbox_status: [],
      skills: [], settings: {}, permission_modes: [],
    });
    init("/two");
    expect(useStore.getState().draft).toBe("");
    setDraft("second workspace");
    init("/one");
    expect(useStore.getState().draft).toBe("保留这行\n和空格 ");
    await openSession("b");
    setDraft("keep this");
    await deleteSession("a");
    expect(useStore.getState().draft).toBe("keep this");
    init("/two");
    expect(useStore.getState().draft).toBe("");
    init("/one");
    expect(useStore.getState().draft).toBe("");
  });

  it("leaves the draft in place when opening another session fails", async () => {
    await useStore.getState().openSession("missing");
    expect(useStore.getState()).toMatchObject({ activeSession: active, draft: "保留这行\n和空格 ", switching: false });
  });
});
