import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { RafDeltaBuffer } from "./rafBuffer";

describe("RafDeltaBuffer", () => {
  beforeEach(() => {
    vi.useFakeTimers();
  });
  afterEach(() => {
    vi.useRealTimers();
  });

  it("batches content and thinking into one flush per frame", () => {
    const flushes: Array<[string, string]> = [];
    const buffer = new RafDeltaBuffer((content, thinking) => {
      flushes.push([content, thinking]);
    });

    buffer.push("content", "你");
    buffer.push("content", "好");
    buffer.push("thinking", "思考");
    expect(flushes).toHaveLength(0);

    vi.advanceTimersByTime(20);
    expect(flushes).toEqual([["你好", "思考"]]);
  });

  it("flushNow cancels the scheduled frame and is a no-op when empty", () => {
    const flushes: Array<[string, string]> = [];
    const buffer = new RafDeltaBuffer((content, thinking) => {
      flushes.push([content, thinking]);
    });

    buffer.push("content", "a");
    buffer.flushNow();
    expect(flushes).toEqual([["a", ""]]);

    vi.advanceTimersByTime(50);
    expect(flushes).toHaveLength(1);

    buffer.flushNow();
    expect(flushes).toHaveLength(1);
  });
});
