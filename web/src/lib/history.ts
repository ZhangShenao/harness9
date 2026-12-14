import type { ChatMessage } from "../types";
import type { HistoryMessage } from "./api";

// 与服务端 internal/httpapi 的限制对齐：
// - history 最多 200 条
// - 单条消息最多 200000 字节；这里按 45000 字符截断，按 UTF-8 最多 4 字节估算仍安全
// - 总字符数设置保守上限，避免请求体接近 4MiB
export const MAX_HISTORY_MESSAGES = 200;
export const MAX_HISTORY_CHARS = 300_000;
export const MAX_HISTORY_MESSAGE_CHARS = 45_000;

/**
 * 构建发往 POST /runs 的 history。
 *
 * 只保留最近的上下文，并按从新到旧累积到字符预算；最终恢复为时间顺序。
 * 展示用的 messages 不受影响，避免长会话在服务端触发 history_too_large 后无法恢复。
 */
export function buildHistory(messages: ChatMessage[]): HistoryMessage[] {
  const result: HistoryMessage[] = [];
  let chars = 0;

  for (
    let index = messages.length - 1;
    index >= 0 && result.length < MAX_HISTORY_MESSAGES;
    index -= 1
  ) {
    const message = messages[index];
    if (!message.content) continue;

    const content =
      message.content.length > MAX_HISTORY_MESSAGE_CHARS
        ? message.content.slice(-MAX_HISTORY_MESSAGE_CHARS)
        : message.content;

    // 至少保留一条最新消息；之后的旧消息一旦超出总预算就停止。
    if (result.length > 0 && chars + content.length > MAX_HISTORY_CHARS) {
      break;
    }
    result.unshift({ role: message.role, content });
    chars += content.length;
  }

  return result;
}
