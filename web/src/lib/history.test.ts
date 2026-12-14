import { describe, expect, it } from "vitest";
import type { ChatMessage } from "../types";
import {
  buildHistory,
  MAX_HISTORY_CHARS,
  MAX_HISTORY_MESSAGE_CHARS,
  MAX_HISTORY_MESSAGES,
} from "./history";

function message(index: number, content = `message-${index}`): ChatMessage {
  return {
    id: `m${index}`,
    role: index % 2 === 0 ? "user" : "assistant",
    content,
  };
}

describe("buildHistory", () => {
  it("keeps the most recent messages under the server limit", () => {
    const messages = Array.from({ length: MAX_HISTORY_MESSAGES + 25 }, (_, i) => message(i));
    const history = buildHistory(messages);

    expect(history).toHaveLength(MAX_HISTORY_MESSAGES);
    expect(history[0].content).toBe("message-25");
    expect(history[history.length - 1].content).toBe(`message-${MAX_HISTORY_MESSAGES + 24}`);
  });

  it("truncates oversized individual messages", () => {
    const content = "x".repeat(MAX_HISTORY_MESSAGE_CHARS + 100);
    const history = buildHistory([message(0, content)]);

    expect(history).toHaveLength(1);
    expect(history[0].content.length).toBe(MAX_HISTORY_MESSAGE_CHARS);
  });

  it("bounds the total history budget while preserving newest context", () => {
    const content = "y".repeat(30_000);
    const messages = Array.from({ length: 10 }, (_, i) => message(i, `${i}:${content}`));
    const history = buildHistory(messages);

    const total = history.reduce((sum, item) => sum + item.content.length, 0);
    expect(total).toBeLessThanOrEqual(MAX_HISTORY_CHARS);
    expect(history[history.length - 1].content.startsWith("9:")).toBe(true);
  });
});
