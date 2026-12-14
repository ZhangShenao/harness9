import { describe, expect, it } from "vitest";
import { SeqTracker } from "./dedup";

describe("SeqTracker", () => {
  it("accepts monotonically increasing seq ids only", () => {
    const tracker = new SeqTracker();
    expect(tracker.accept(1)).toBe(true);
    expect(tracker.accept(2)).toBe(true);
    expect(tracker.accept(2)).toBe(false);
    expect(tracker.accept(1)).toBe(false);
    expect(tracker.last).toBe(2);
  });

  it("ignores zero, negative and non-finite ids", () => {
    const tracker = new SeqTracker();
    expect(tracker.accept(0)).toBe(false);
    expect(tracker.accept(-1)).toBe(false);
    expect(tracker.accept(Number.NaN)).toBe(false);
    expect(tracker.accept(Number.POSITIVE_INFINITY)).toBe(false);
    expect(tracker.last).toBe(0);
  });

  it("can resume from a known seq id", () => {
    const tracker = new SeqTracker(41);
    expect(tracker.accept(41)).toBe(false);
    expect(tracker.accept(42)).toBe(true);
    tracker.reset();
    expect(tracker.accept(1)).toBe(true);
  });
});
