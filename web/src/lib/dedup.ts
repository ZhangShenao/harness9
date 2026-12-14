/**
 * SeqTracker 是按 seq_id 去重的最小状态机。
 *
 * 服务端可能因为断线重连回放少量重叠事件（例如 Last-Event-ID 未被网关透传，
 * 客户端退化为从 0 回放），前端必须自己保证幂等：只接受严格大于已见序号的
 * 事件。所有 SSE 事件统一经过这里，避免重复累积 token。
 */
export class SeqTracker {
  private lastSeq = 0;

  constructor(initial = 0) {
    this.lastSeq = Math.max(0, initial);
  }

  get last(): number {
    return this.lastSeq;
  }

  /** 接受一个事件序号；重复或非法序号返回 false。 */
  accept(seq: number): boolean {
    if (!Number.isFinite(seq) || seq <= this.lastSeq || seq <= 0) {
      return false;
    }
    this.lastSeq = seq;
    return true;
  }

  /** 重置到指定序号（开始新 run 或显式恢复时调用）。 */
  reset(seq = 0): void {
    this.lastSeq = Math.max(0, seq);
  }
}
