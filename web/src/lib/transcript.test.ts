import { afterEach, describe, expect, it, vi } from "vitest";
import type { AgentState } from "../hooks/useAgentRun";
import {
  buildTranscriptFilename,
  copyMarkdownToClipboard,
  downloadMarkdownFile,
  formatFencedBlock,
  formatInlineCode,
  formatTranscriptMarkdown,
  hasExportableTranscript,
  keepTools,
} from "./transcript";

function createBaseState(overrides: Partial<AgentState> = {}): AgentState {
  return {
    messages: [],
    streaming: null,
    tools: [],
    timeline: [],
    usage: {
      inputTokens: 0,
      outputTokens: 0,
      totalTokens: 0,
      contextWindow: 0,
    },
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
    ...overrides,
  };
}

describe("formatInlineCode", () => {
  it("wraps normal text and handles empty input", () => {
    expect(formatInlineCode("run_123")).toBe("`run_123`");
    expect(formatInlineCode("")).toBe("``");
  });

  it("uses longer fences and padding when text contains backticks", () => {
    expect(formatInlineCode("a`b")).toBe("``a`b``");
    expect(formatInlineCode("```code```")).toBe("```` ```code``` ````");
    expect(formatInlineCode("line1\nline2")).toBe("`line1 line2`");
  });
});

describe("formatFencedBlock", () => {
  it("formats standard blocks and normalizes line endings", () => {
    expect(formatFencedBlock("hello\r\nworld", "text")).toBe(
      "```text\nhello\nworld\n```",
    );
    expect(formatFencedBlock("already ends\n", "go")).toBe(
      "```go\nalready ends\n```",
    );
    expect(formatFencedBlock("", "json")).toBe("```json\n```");
  });

  it("escapes embedded fenced code blocks by extending the outer fence", () => {
    const nested = "Here is code:\n```ts\nconst x = 1;\n```\nDone";
    const formatted = formatFencedBlock(nested, "text");
    expect(formatted.startsWith("````text\n")).toBe(true);
    expect(formatted.endsWith("\n````")).toBe(true);

    const fourTicks = "````md\nhello\n````";
    const formattedFive = formatFencedBlock(fourTicks, "text");
    expect(formattedFive.startsWith("`````text\n")).toBe(true);
    expect(formattedFive.endsWith("\n`````")).toBe(true);
  });
});

describe("hasExportableTranscript", () => {
  it("returns false for idle state even when backend info is loaded", () => {
    const state = createBaseState({
      info: {
        name: "harness9",
        version: "0.1.0",
        model: "claude-sonnet",
        work_dir: "/workspace",
        provider: "anthropic",
        event_types: [],
        endpoints: [],
        heartbeat_seconds: 15,
      },
    });
    expect(hasExportableTranscript(state)).toBe(false);
    expect(
      hasExportableTranscript(
        createBaseState({ streaming: { content: "", thinking: "" } }),
      ),
    ).toBe(false);
  });

  it("returns true when any run or transcript field is populated", () => {
    expect(
      hasExportableTranscript(
        createBaseState({
          messages: [{ id: "u1", role: "user", content: "hi" }],
        }),
      ),
    ).toBe(true);
    expect(
      hasExportableTranscript(
        createBaseState({ streaming: { content: "partial", thinking: "" } }),
      ),
    ).toBe(true);
    expect(
      hasExportableTranscript(
        createBaseState({ streaming: { content: "", thinking: "plan" } }),
      ),
    ).toBe(true);
    expect(
      hasExportableTranscript(
        createBaseState({
          tools: [
            {
              toolCallId: "tc1",
              name: "read_file",
              argumentsText: "{}",
              running: true,
            },
          ],
        }),
      ),
    ).toBe(true);
    expect(
      hasExportableTranscript(createBaseState({ runID: "run_1" })),
    ).toBe(true);
    expect(
      hasExportableTranscript(createBaseState({ error: "connection failed" })),
    ).toBe(true);
  });
});

describe("buildTranscriptFilename", () => {
  it("uses sanitized runID when present", () => {
    const state = createBaseState({ runID: "run/abc:123*test" });
    expect(buildTranscriptFilename(state)).toBe(
      "harness9-transcript-run-abc-123-test.md",
    );
  });

  it("falls back to timestamp when runID is missing or invalid", () => {
    const fixedDate = new Date("2026-04-01T10:20:30.123Z");
    expect(buildTranscriptFilename(createBaseState(), fixedDate)).toBe(
      "harness9-transcript-2026-04-01T10-20-30-123.md",
    );
    expect(
      buildTranscriptFilename(createBaseState({ runID: "///" }), fixedDate),
    ).toBe("harness9-transcript-2026-04-01T10-20-30-123.md");
    expect(
      buildTranscriptFilename(createBaseState(), new Date("invalid")),
    ).toBe("harness9-transcript.md");
  });
});

describe("formatTranscriptMarkdown", () => {
  it("formats an empty state cleanly", () => {
    const md = formatTranscriptMarkdown(createBaseState());
    expect(md).toBe(
      "# harness9 Session Transcript\n\n_No session transcript data yet._\n",
    );
  });

  it("formats a complete session with metadata, thinking, messages, and tools", () => {
    const state = createBaseState({
      runID: "run_42",
      runStatus: "completed",
      info: {
        name: "harness9",
        version: "2.0.0",
        model: "gpt-5",
        work_dir: "/repo",
        provider: "openai",
        event_types: [],
        endpoints: [],
        heartbeat_seconds: 15,
      },
      usage: {
        inputTokens: 120,
        outputTokens: 45,
        totalTokens: 165,
        contextWindow: 128000,
      },
      messages: [
        { id: "m1", role: "user", content: "Inspect `README.md`." },
        {
          id: "m2",
          role: "assistant",
          content: "Here is the summary:\n\n- Item 1",
          thinking: "Need to read README.md\n```bash\ncat README.md\n```",
          status: "completed",
        },
      ],
      tools: [
        {
          toolCallId: "call_1",
          name: "read_file",
          argumentsText: '{"path":"README.md"}',
          output: "# Title\n```go\nfunc main() {}\n```",
          isError: false,
          running: false,
          durationMs: 14,
          turn: 1,
        },
      ],
    });

    const exportedAt = new Date("2026-04-01T12:00:00.000Z");
    const md = formatTranscriptMarkdown(state, { exportedAt });

    expect(md).toContain("# harness9 Session Transcript");
    expect(md).toContain("- Run ID: `run_42`");
    expect(md).toContain("- Status: completed");
    expect(md).toContain("- Model: `gpt-5` (openai)");
    expect(md).toContain("- Work Dir: `/repo`");
    expect(md).toContain(
      "- Tokens: 120 input, 45 output, 165 total, 128000 context window",
    );
    expect(md).toContain("- Exported At: 2026-04-01T12:00:00.000Z");
    expect(md).toContain("### User\n\nInspect `README.md`.");
    expect(md).toContain("### Assistant\n\n#### Thinking\n\n````text");
    expect(md).toContain("Here is the summary:\n\n- Item 1");
    expect(md).toContain("### 1. `read_file` (completed, Turn 1, 14ms)");
    expect(md).toContain("- Tool Call ID: `call_1`");
    expect(md).toContain('#### Arguments\n\n```json\n{"path":"README.md"}\n```');
    expect(md).toContain(
      "#### Output\n\n````text\n# Title\n```go\nfunc main() {}\n```\n````",
    );
  });

  it("handles missing optional fields, empty outputs, running/error tools, and streaming", () => {
    const state = createBaseState({
      runID: "run_partial",
      runStatus: "failed",
      error: "Tool execution `bash` failed with ```exit 1```",
      info: {
        name: "harness9",
        version: "2.0.0",
        model: "",
        work_dir: "",
        provider: "custom",
        event_types: [],
        endpoints: [],
        heartbeat_seconds: 15,
      },
      messages: [
        { id: "u1", role: "user", content: "" },
        {
          id: "a1",
          role: "assistant",
          content: "",
          thinking: "Investigating...",
          status: "cancelled",
        },
      ],
      streaming: {
        content: "Partial stream",
        thinking: "Still thinking",
      },
      tools: [
        {
          toolCallId: "",
          name: "tool`with`ticks",
          argumentsText: "plain text args",
          output: "",
          isError: false,
          running: false,
        },
        {
          toolCallId: "call_err",
          name: "bash",
          argumentsText: "{bad json",
          output: "permission denied",
          isError: true,
          running: false,
          turn: 2,
        },
        {
          toolCallId: "call_live",
          name: "search",
          argumentsText: "",
          running: true,
        },
      ],
    });

    const md = formatTranscriptMarkdown(state);

    expect(md).toContain("- Model: unknown (custom)");
    expect(md).not.toContain("- Work Dir:");
    expect(md).not.toContain("- Tokens:");
    expect(md).toContain("### User\n\n_Empty prompt._");
    expect(md).toContain("### Assistant (cancelled)");
    expect(md).toContain("_No text output._");
    expect(md).toContain("### Assistant (streaming)");
    expect(md).toContain("Partial stream");
    expect(md).toContain("### 1. ``tool`with`ticks`` (completed)");
    expect(md).toContain("#### Arguments\n\n```text\nplain text args\n```");
    expect(md).toContain("#### Output\n\n_Empty output._");
    expect(md).toContain("### 2. `bash` (error, Turn 2)");
    expect(md).toContain("#### Arguments\n\n```text\n{bad json\n```");
    expect(md).toContain("#### Error Output\n\n```text\npermission denied\n```");
    expect(md).toContain("### 3. `search` (running)");
    expect(md).toContain(
      "## Error\n\n````text\nTool execution `bash` failed with ```exit 1```\n````",
    );
  });
});

describe("downloadMarkdownFile", () => {
  const originalDocument = globalThis.document;
  const originalCreateObjectURL = URL.createObjectURL;
  const originalRevokeObjectURL = URL.revokeObjectURL;

  afterEach(() => {
    vi.restoreAllMocks();
    Object.defineProperty(globalThis, "document", {
      value: originalDocument,
      configurable: true,
      writable: true,
    });
    URL.createObjectURL = originalCreateObjectURL;
    URL.revokeObjectURL = originalRevokeObjectURL;
  });

  it("creates a Markdown Blob, triggers anchor download, and revokes the URL after a short delay", () => {
    vi.useFakeTimers();
    const appendChild = vi.fn();
    const click = vi.fn();
    const remove = vi.fn();
    const fakeLink = {
      href: "",
      download: "",
      style: { display: "" },
      click,
      remove,
    };

    Object.defineProperty(globalThis, "document", {
      value: {
        body: { appendChild },
        createElement: vi.fn(() => fakeLink),
      },
      configurable: true,
      writable: true,
    });

    const createObjectURL = vi.fn((_obj: Blob | MediaSource) => "blob:mock-url");
    const revokeObjectURL = vi.fn();
    URL.createObjectURL = createObjectURL;
    URL.revokeObjectURL = revokeObjectURL;

    downloadMarkdownFile("session.md", "# Title\n");

    expect(createObjectURL).toHaveBeenCalledTimes(1);
    const blobArg = createObjectURL.mock.calls[0]?.[0] as Blob;
    expect(blobArg).toBeInstanceOf(Blob);
    expect(blobArg.type).toContain("text/markdown");
    expect(fakeLink.href).toBe("blob:mock-url");
    expect(fakeLink.download).toBe("session.md");
    expect(appendChild).toHaveBeenCalledWith(fakeLink);
    expect(click).toHaveBeenCalledTimes(1);
    expect(remove).toHaveBeenCalledTimes(1);
    expect(revokeObjectURL).not.toHaveBeenCalled();

    vi.advanceTimersByTime(1000);
    expect(revokeObjectURL).toHaveBeenCalledWith("blob:mock-url");
    vi.useRealTimers();
  });

  it("still cleans up link and revokes Blob URL if click throws", () => {
    const click = vi.fn(() => {
      throw new Error("click failed");
    });
    const remove = vi.fn();
    const fakeLink = {
      href: "",
      download: "",
      style: { display: "" },
      click,
      remove,
    };

    Object.defineProperty(globalThis, "document", {
      value: {
        body: { appendChild: vi.fn() },
        createElement: vi.fn(() => fakeLink),
      },
      configurable: true,
      writable: true,
    });

    URL.createObjectURL = vi.fn(() => "blob:fail-url");
    const revokeObjectURL = vi.fn();
    URL.revokeObjectURL = revokeObjectURL;

    expect(() => downloadMarkdownFile("fail.md", "data")).toThrow(
      "click failed",
    );
    expect(remove).toHaveBeenCalledTimes(1);
    expect(revokeObjectURL).toHaveBeenCalledWith("blob:fail-url");
  });
});

describe("copyMarkdownToClipboard", () => {
  const originalNavigatorDescriptor = Object.getOwnPropertyDescriptor(
    globalThis,
    "navigator",
  );

  afterEach(() => {
    vi.restoreAllMocks();
    if (originalNavigatorDescriptor) {
      Object.defineProperty(globalThis, "navigator", originalNavigatorDescriptor);
    } else {
      Reflect.deleteProperty(globalThis, "navigator");
    }
  });

  it("calls navigator.clipboard.writeText with the formatted transcript and preserves receiver binding", async () => {
    let receivedThis: unknown;
    const writeText = vi.fn(function (this: unknown, _text: string) {
      receivedThis = this;
      return Promise.resolve();
    });
    const fakeClipboard = { writeText };
    Object.defineProperty(globalThis, "navigator", {
      value: { clipboard: fakeClipboard },
      configurable: true,
    });

    const markdown = formatTranscriptMarkdown(
      createBaseState({
        runID: "run_copy",
        messages: [{ id: "u1", role: "user", content: "Copy me" }],
      }),
      { exportedAt: new Date("2026-04-01T12:00:00.000Z") },
    );

    const ok = await copyMarkdownToClipboard(markdown);

    expect(ok).toBe(true);
    expect(writeText).toHaveBeenCalledTimes(1);
    expect(writeText).toHaveBeenCalledWith(markdown);
    expect(receivedThis).toBe(fakeClipboard);
  });

  it("returns false without throwing when writeText rejects", async () => {
    const writeText = vi.fn(() => Promise.reject(new Error("permission denied")));
    Object.defineProperty(globalThis, "navigator", {
      value: { clipboard: { writeText } },
      configurable: true,
    });

    await expect(copyMarkdownToClipboard("# Title\n")).resolves.toBe(false);
    expect(writeText).toHaveBeenCalledTimes(1);
  });

  it("returns false without throwing when writeText throws synchronously", async () => {
    const writeText = vi.fn(() => {
      throw new Error("sync failure");
    });
    Object.defineProperty(globalThis, "navigator", {
      value: { clipboard: { writeText } },
      configurable: true,
    });

    await expect(copyMarkdownToClipboard("# Title\n")).resolves.toBe(false);
    expect(writeText).toHaveBeenCalledTimes(1);
  });

  it("returns false without throwing when navigator.clipboard is unavailable", async () => {
    Object.defineProperty(globalThis, "navigator", {
      value: {},
      configurable: true,
    });

    await expect(copyMarkdownToClipboard("# Title\n")).resolves.toBe(false);

    Object.defineProperty(globalThis, "navigator", {
      value: { clipboard: {} },
      configurable: true,
    });

    await expect(copyMarkdownToClipboard("# Title\n")).resolves.toBe(false);
  });

  it("returns false without throwing when navigator is undefined", async () => {
    Object.defineProperty(globalThis, "navigator", {
      value: undefined,
      configurable: true,
    });

    await expect(copyMarkdownToClipboard("# Title\n")).resolves.toBe(false);
  });
});

describe("multi-turn and unclosed fence handling", () => {
  it("exports the tool calls of earlier runs after the next prompt is sent", () => {
    const call = (name: string) => ({
      toolCallId: `call_${name}`,
      name,
      argumentsText: "{}",
      output: `${name} output`,
      isError: false,
      running: false,
    });
    const first = keepTools(
      [
        { id: "u1", role: "user", content: "First prompt" },
        { id: "a1", role: "assistant", content: "First reply", status: "completed" },
      ],
      [call("read_file")],
    );
    const state = createBaseState({
      messages: [...first, { id: "u2", role: "user", content: "Second prompt" }],
      tools: [call("bash")],
    });

    const md = formatTranscriptMarkdown(state);
    expect(md).toContain("## Tool Calls");
    expect(md).not.toContain("from the latest run only");
    expect(md).toContain("### 1. `read_file` (Run 1, completed)");
    expect(md).toContain("### 2. `bash` (Run 2, completed)");
    expect(md).toContain("read_file output");
  });

  it("labels latest-run metadata and tool calls explicitly for multi-turn sessions", () => {
    const state = createBaseState({
      runID: "run_2",
      runStatus: "completed",
      usage: {
        inputTokens: 50,
        outputTokens: 20,
        totalTokens: 70,
        contextWindow: 128000,
      },
      messages: [
        { id: "u1", role: "user", content: "First prompt" },
        { id: "a1", role: "assistant", content: "First reply", status: "completed" },
        { id: "u2", role: "user", content: "Second prompt" },
        { id: "a2", role: "assistant", content: "Second reply", status: "completed" },
      ],
      tools: [
        {
          toolCallId: "call_2",
          name: "grep",
          argumentsText: '{"q":"test"}',
          output: "match",
          isError: false,
          running: false,
          turn: 1,
        },
      ],
    });

    const md = formatTranscriptMarkdown(state);
    expect(md).toContain("- Latest Run ID: `run_2`");
    expect(md).toContain("- Latest Run Status: completed");
    expect(md).toContain(
      "- Latest Run Tokens: 50 input, 20 output, 70 total, 128000 context window",
    );
    expect(md).toContain("## Latest Run Tool Calls");
    expect(md).toContain("_Tool calls below are from the latest run only._");
    expect(md).toContain("### User\n\nFirst prompt");
    expect(md).toContain("### User\n\nSecond prompt");
  });

  it("closes unmatched code fences in streaming or interrupted messages", () => {
    const state = createBaseState({
      runID: "run_stream",
      messages: [
        { id: "u1", role: "user", content: "Show code" },
        {
          id: "a1",
          role: "assistant",
          content: "Stopped early:\n```ts\nconst x = 1;",
          status: "cancelled",
        },
      ],
      streaming: {
        content: "Still writing:\n~~~~python\ndef f():",
        thinking: "",
      },
      tools: [
        {
          toolCallId: "call_1",
          name: "read_file",
          argumentsText: "{}",
          output: "ok",
          isError: false,
          running: false,
        },
      ],
    });

    const md = formatTranscriptMarkdown(state);
    expect(md).toContain("Stopped early:\n```ts\nconst x = 1;\n```");
    expect(md).toContain("Still writing:\n~~~~python\ndef f():\n~~~~");
    expect(md).toContain("\n\n## Tool Calls\n\n");
  });

  it("closes an unclosed fence inside a list item using the opening fence indentation", () => {
    const state = createBaseState({
      runID: "run_list_fence",
      messages: [
        { id: "u1", role: "user", content: "Show steps" },
        {
          id: "a1",
          role: "assistant",
          content: "- item\n  ```ts\n  const x = 1;",
          status: "cancelled",
        },
      ],
      tools: [
        {
          toolCallId: "call_1",
          name: "read_file",
          argumentsText: "{}",
          output: "ok",
          isError: false,
          running: false,
        },
      ],
    });

    const md = formatTranscriptMarkdown(state);
    expect(md).toContain("- item\n  ```ts\n  const x = 1;\n  ```");
    expect(md).not.toContain("- item\n  ```ts\n  const x = 1;\n```");
    expect(md).toContain("\n\n## Tool Calls\n\n");
  });
});
