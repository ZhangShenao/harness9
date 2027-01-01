import { renderToStaticMarkup } from "react-dom/server";
import { describe, expect, it } from "vitest";
import type { AgentState } from "../hooks/useAgentRun";
import { Header } from "./Header";

function createState(overrides: Partial<AgentState> = {}): AgentState {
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

describe("Header", () => {
  it("renders Export Markdown and Copy Markdown disabled when no transcript data exists", () => {
    const html = renderToStaticMarkup(
      <Header state={createState()} onReset={() => {}} />,
    );
    expect(html).toMatch(/<button[^>]*disabled=""[^>]*>Export Markdown<\/button>/);
    expect(html).toMatch(/<button[^>]*disabled=""[^>]*>Copy Markdown<\/button>/);
  });

  it("enables Export Markdown and Copy Markdown when session messages exist", () => {
    const html = renderToStaticMarkup(
      <Header
        state={createState({
          runID: "run_1",
          runStatus: "completed",
          messages: [{ id: "u1", role: "user", content: "Hello" }],
        })}
        onReset={() => {}}
      />,
    );
    expect(html).toContain(">Export Markdown</button>");
    expect(html).toContain(">Copy Markdown</button>");
    expect(html).not.toMatch(
      /<button[^>]*disabled=""[^>]*>Export Markdown<\/button>/,
    );
    expect(html).not.toMatch(
      /<button[^>]*disabled=""[^>]*>Copy Markdown<\/button>/,
    );
    expect(html).toMatch(
      />Export Markdown<\/button><button[^>]*>Copy Markdown<\/button>/,
    );
  });

  it("keeps Copy Markdown disabled when only backend info is loaded", () => {
    const html = renderToStaticMarkup(
      <Header
        state={createState({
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
        })}
        onReset={() => {}}
      />,
    );
    expect(html).toMatch(/<button[^>]*disabled=""[^>]*>Export Markdown<\/button>/);
    expect(html).toMatch(/<button[^>]*disabled=""[^>]*>Copy Markdown<\/button>/);
  });
});
