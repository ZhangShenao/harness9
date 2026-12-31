import { describe, expect, it } from "vitest";
import type { AgentEventType } from "../types";
import { initialState, reducer, type AgentState } from "./useAgentRun";

function send(state: AgentState, content: string): AgentState {
  return reducer(state, {
    type: "send",
    message: { id: `user_${content}`, role: "user", content },
  });
}

function receive(
  state: AgentState,
  type: AgentEventType,
  data: unknown,
): AgentState {
  const seq = state.seq + 1;
  return reducer(state, {
    type: "event",
    seq,
    event: { seq_id: seq, run_id: "run", type, timestamp: "", data },
  });
}

/** A whole run that calls one tool and ends with an answer. */
function run(state: AgentState, prompt: string, callId: string): AgentState {
  let next = send(state, prompt);
  next = receive(next, "tool.started", { tool_call_id: callId, name: "bash" });
  next = receive(next, "tool.completed", {
    tool_call_id: callId,
    name: "bash",
    output: `${callId} output`,
    is_error: false,
    duration_ms: 5,
  });
  return receive(next, "run.completed", {
    turns: 1,
    duration_ms: 10,
    output: `${prompt} answer`,
  });
}

const callIds = (state: AgentState) =>
  state.messages.map((message) => message.tools?.map((t) => t.toolCallId));

describe("useAgentRun send", () => {
  it("keeps the finished run's tool calls before clearing them", () => {
    const state = send(run(initialState, "first", "call_1"), "second");

    expect(state.tools).toEqual([]);
    expect(callIds(state)).toEqual([undefined, ["call_1"], undefined]);
    expect(state.messages[1].tools?.[0]).toMatchObject({
      name: "bash",
      output: "call_1 output",
      running: false,
    });
  });

  it("keeps every earlier run's tool calls over several prompts", () => {
    let state = run(initialState, "first", "call_1");
    state = run(state, "second", "call_2");
    state = send(state, "third");

    expect(callIds(state)).toEqual([
      undefined,
      ["call_1"],
      undefined,
      ["call_2"],
      undefined,
    ]);
  });
});
