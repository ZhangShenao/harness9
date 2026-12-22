import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { AgentEvent, AgentEventType } from "../types";
import { RunEventStream } from "./sse";

type Listener = (event: MessageEvent<string>) => void;

class FakeEventSource {
  static instances: FakeEventSource[] = [];

  readonly url: string;
  onopen: (() => void) | null = null;
  onerror: (() => void) | null = null;
  closed = false;
  private listeners = new Map<string, Listener[]>();

  constructor(url: string) {
    this.url = url;
    FakeEventSource.instances.push(this);
  }

  addEventListener(type: string, listener: Listener): void {
    const list = this.listeners.get(type) ?? [];
    list.push(listener);
    this.listeners.set(type, list);
  }

  close(): void {
    this.closed = true;
  }

  open(): void {
    this.onopen?.();
  }

  fail(): void {
    this.onerror?.();
  }

  emit(type: AgentEventType, event: AgentEvent, seq: number): void {
    const message = {
      data: JSON.stringify(event),
      lastEventId: String(seq),
    } as MessageEvent<string>;
    for (const listener of this.listeners.get(type) ?? []) {
      listener(message);
    }
  }
}

function event(
  seq: number,
  type: AgentEventType,
  data?: unknown,
  runID = "run_test",
): AgentEvent {
  return {
    seq_id: seq,
    run_id: runID,
    type,
    timestamp: new Date().toISOString(),
    data,
  };
}

describe("RunEventStream", () => {
  beforeEach(() => {
    FakeEventSource.instances = [];
    vi.stubGlobal("EventSource", FakeEventSource);
    vi.useFakeTimers();
    vi.spyOn(Math, "random").mockReturnValue(0);
  });
  afterEach(() => {
    vi.unstubAllGlobals();
    vi.useRealTimers();
    vi.restoreAllMocks();
  });

  it("deduplicates replayed events and closes on terminal event", () => {
    const seqs: number[] = [];
    const statuses: string[] = [];
    const stream = new RunEventStream({
      onEvent: (_event, seq) => seqs.push(seq),
      onStatus: (status) => statuses.push(status),
    });

    stream.start("run_1");
    expect(FakeEventSource.instances).toHaveLength(1);
    expect(FakeEventSource.instances[0].url).toContain(
      "/runs/run_1/events?last_event_id=0",
    );

    const source = FakeEventSource.instances[0];
    source.open();
    source.emit("task.started", event(1, "task.started", undefined, "run_1"), 1);
    source.emit("task.started", event(1, "task.started", undefined, "run_1"), 1); // 回放重复
    source.emit("text.delta", event(2, "text.delta", { text: "你好", kind: "content" }, "run_1"), 2);
    source.emit("run.completed", event(3, "run.completed", undefined, "run_1"), 3);

    expect(seqs).toEqual([1, 2, 3]);
    expect(statuses).toContain("closed");
    expect(source.closed).toBe(true);
    expect(stream.lastSeqId).toBe(3);
  });

  it("reconnects from the last seq id with exponential backoff", () => {
    const statuses: Array<[string, string | undefined]> = [];
    const stream = new RunEventStream({
      onEvent: () => {},
      onStatus: (status, detail) => statuses.push([status, detail]),
    });

    stream.start("run_2");
    const first = FakeEventSource.instances[0];
    first.open();
    first.emit("text.delta", event(1, "text.delta", { text: "a", kind: "content" }, "run_2"), 1);
    first.fail();

    expect(FakeEventSource.instances).toHaveLength(1);
    expect(statuses.at(-1)?.[0]).toBe("reconnecting");

    vi.advanceTimersByTime(1200);
    expect(FakeEventSource.instances).toHaveLength(2);
    expect(FakeEventSource.instances[1].url).toContain("last_event_id=1");
  });

  it("does not reconnect after a terminal event", () => {
    const stream = new RunEventStream({
      onEvent: () => {},
      onStatus: () => {},
    });
    stream.start("run_3");
    const source = FakeEventSource.instances[0];
    source.open();
    source.emit("run.cancelled", event(1, "run.cancelled", undefined, "run_3"), 1);
    source.fail();
    vi.advanceTimersByTime(20000);
    expect(FakeEventSource.instances).toHaveLength(1);
  });

  it("retries once and ignores late frames from replaced or stopped sources", () => {
    const seqs: number[] = [];
    const stream = new RunEventStream({
      onEvent: (_, seq) => seqs.push(seq),
      onStatus: () => {},
    });
    stream.start("run_test", 8);
    const first = FakeEventSource.instances[0];
    first.fail();
    stream.retry();
    vi.advanceTimersByTime(2000);
    expect(FakeEventSource.instances).toHaveLength(2);
    const current = FakeEventSource.instances[1];
    expect(current.url).toContain("last_event_id=8");
    first.emit("run.completed", event(10, "run.completed"), 10);
    expect(current.closed).toBe(false);
    current.emit("text.delta", event(9, "text.delta"), 9);
    stream.stop();
    current.emit("run.completed", event(10, "run.completed"), 10);
    expect(seqs).toEqual([9]);
  });

  it("keeps a new subscription started by a terminal callback", () => {
    const stream = new RunEventStream({
      onEvent: () => stream.start("next"),
      onStatus: () => {},
    });
    stream.start("run_test");
    FakeEventSource.instances[0].emit("run.completed", event(1, "run.completed"), 1);
    expect(FakeEventSource.instances[1].closed).toBe(false);
  });

  it("reports protocol errors for malformed payloads", () => {
    const errors: string[] = [];
    const stream = new RunEventStream({
      onEvent: () => {},
      onStatus: () => {},
      onProtocolError: (message) => errors.push(message),
    });
    stream.start("run_4");
    const source = FakeEventSource.instances[0];
    const listener = (source as unknown as {
      listeners: Map<string, Listener[]>;
    }).listeners.get("text.delta")?.[0];
    listener?.({ data: "not-json", lastEventId: "1" } as MessageEvent<string>);
    expect(errors).toHaveLength(1);
  });
});
