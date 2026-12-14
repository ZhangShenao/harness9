type FlushFn = (content: string, thinking: string) => void;

// requestAnimationFrame 在浏览器中每帧最多执行一次；测试环境（Node）下
// 退化为 16ms 定时器，保证同一套缓冲逻辑可被单元测试覆盖。
const raf: (cb: FrameRequestCallback) => number =
  typeof globalThis.requestAnimationFrame === "function"
    ? globalThis.requestAnimationFrame.bind(globalThis)
    : (cb) => setTimeout(() => cb(performance.now()), 16) as unknown as number;

const cancelFrame: (handle: number) => void =
  typeof globalThis.cancelAnimationFrame === "function"
    ? globalThis.cancelAnimationFrame.bind(globalThis)
    : (handle) => clearTimeout(handle);

/**
 * RafDeltaBuffer 把高频 text.delta 合并到每帧一次状态更新。
 *
 * 一次流式回复可能产生数千个 token 事件；如果每个事件都 setState，
 * React 会为每个 token 重渲染整棵组件树。这里按帧合批，并区分正文与
 * 推理内容两个通道，保证 UI 仍然按顺序展示。
 */
export class RafDeltaBuffer {
  private content = "";
  private thinking = "";
  private frame: number | null = null;
  private disposed = false;

  constructor(private readonly onFlush: FlushFn) {}

  push(kind: "content" | "thinking", text: string): void {
    if (this.disposed || !text) return;
    if (kind === "thinking") {
      this.thinking += text;
    } else {
      this.content += text;
    }
    this.schedule();
  }

  /** 立即刷新（工具边界、终止事件前调用，保证时间线顺序）。 */
  flushNow(): void {
    if (this.frame !== null) {
      cancelFrame(this.frame);
      this.frame = null;
    }
    if (!this.content && !this.thinking) return;
    const content = this.content;
    const thinking = this.thinking;
    this.content = "";
    this.thinking = "";
    this.onFlush(content, thinking);
  }

  dispose(): void {
    this.disposed = true;
    if (this.frame !== null) {
      cancelFrame(this.frame);
      this.frame = null;
    }
    this.content = "";
    this.thinking = "";
  }

  private schedule(): void {
    if (this.frame !== null || this.disposed) return;
    this.frame = raf(() => {
      this.frame = null;
      this.flushNow();
    });
  }
}
