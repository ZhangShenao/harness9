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
  it("renders Export Markdown disabled when no transcript data exists", () => {
    const html = renderToStaticMarkup(
      <Header state={createState()} onReset={() => {}} />,
    );
    expect(html).toMatch(/<button[^>]*disabled=""[^>]*>Export Markdown<\/button>/);
  });

  it("enables Export Markdown when session messages exist", () => {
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
    expect(html).not.toMatch(
      /<button[^>]*disabled=""[^>]*>Export Markdown<\/button>/,
    );
  });
});
