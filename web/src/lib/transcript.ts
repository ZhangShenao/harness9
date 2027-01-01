import type { ChatMessage, ToolCard } from "../types";
import type { AgentState } from "../hooks/useAgentRun";

export interface TranscriptFormatOptions {
  exportedAt?: Date;
}

function normalizeNewlines(value: string): string {
  return value.replace(/\r\n?/g, "\n");
}

function maxConsecutiveBackticks(value: string): number {
  let max = 0;
  let current = 0;
  for (let i = 0; i < value.length; i += 1) {
    if (value[i] === "`") {
      current += 1;
      if (current > max) max = current;
    } else {
      current = 0;
    }
  }
  return max;
}

/**
 * Formats an inline code span with enough backticks to avoid collisions with
 * any backticks contained in the value.
 */
export function formatInlineCode(value: string): string {
  const singleLine = normalizeNewlines(value).replace(/\n+/g, " ");
  if (!singleLine) return "``";
  const fence = "`".repeat(maxConsecutiveBackticks(singleLine) + 1);
  const needsPadding =
    singleLine.startsWith("`") || singleLine.endsWith("`");
  return needsPadding
    ? `${fence} ${singleLine} ${fence}`
    : `${fence}${singleLine}${fence}`;
}

/**
 * Formats text inside a fenced code block using a fence longer than any
 * backtick run inside the content.
 */
export function formatFencedBlock(content: string, lang = ""): string {
  const normalized = normalizeNewlines(content);
  const safeLang = normalizeNewlines(lang).replace(/[\s`]/g, "");
  const fence = "`".repeat(Math.max(3, maxConsecutiveBackticks(normalized) + 1));
  if (!normalized) {
    return `${fence}${safeLang}\n${fence}`;
  }
  const suffix = normalized.endsWith("\n") ? "" : "\n";
  return `${fence}${safeLang}\n${normalized}${suffix}${fence}`;
}

/**
 * Returns true when the current agent state contains any transcript, tool, or
 * run data worth exporting.
 */
export function hasExportableTranscript(state: AgentState): boolean {
  if (state.messages.length > 0) return true;
  if (state.streaming && (state.streaming.content || state.streaming.thinking)) {
    return true;
  }
  if (state.tools.length > 0) return true;
  if (state.runID) return true;
  if (state.error) return true;
  return false;
}

/**
 * Builds a filesystem-safe `.md` filename for the current session transcript.
 */
export function buildTranscriptFilename(
  state: AgentState,
  now = new Date(),
): string {
  if (state.runID) {
    const safeID = state.runID
      .trim()
      .replace(/[^a-zA-Z0-9._-]+/g, "-")
      .replace(/^[.-]+|[.-]+$/g, "");
    if (safeID) {
      return `harness9-transcript-${safeID}.md`;
    }
  }
  if (!Number.isNaN(now.getTime())) {
    const stamp = now.toISOString().replace(/[:.]/g, "-").replace(/Z$/, "");
    return `harness9-transcript-${stamp}.md`;
  }
  return "harness9-transcript.md";
}

function detectCodeLanguage(text: string): string {
  const trimmed = text.trim();
  if (!trimmed) return "text";
  if (trimmed.startsWith("{") || trimmed.startsWith("[")) {
    try {
      JSON.parse(trimmed);
      return "json";
    } catch {
      return "text";
    }
  }
  return "text";
}

/**
 * Closes any unclosed Markdown code fence (backticks or tildes) at the end of
 * a message body so subsequent headings in the exported transcript cannot be
 * swallowed into a code block.
 */
export function closeUnmatchedFences(content: string): string {
  const normalized = normalizeNewlines(content).trimEnd();
  if (!normalized) return "";
  let openChar: "`" | "~" | null = null;
  let openLen = 0;
  let openIndent = "";

  for (const line of normalized.split("\n")) {
    if (openChar === null) {
      const openMatch = /^( {0,3})(`{3,}|~{3,})(.*)$/.exec(line);
      if (openMatch) {
        const indent = openMatch[1];
        const marker = openMatch[2];
        const info = openMatch[3] ?? "";
        if (marker[0] === "`" && info.includes("`")) {
          continue;
        }
        openChar = marker[0] as "`" | "~";
        openLen = marker.length;
        openIndent = indent;
      }
    } else {
      const closeMatch =
        openChar === "`"
          ? /^ {0,3}(`{3,})[ \t]*$/.exec(line)
          : /^ {0,3}(~{3,})[ \t]*$/.exec(line);
      if (closeMatch && closeMatch[1].length >= openLen) {
        openChar = null;
        openLen = 0;
        openIndent = "";
      }
    }
  }

  if (openChar !== null) {
    return `${normalized}\n${openIndent}${openChar.repeat(openLen)}`;
  }
  return normalized;
}

function isMultiTurnSession(state: AgentState): boolean {
  const userTurns = state.messages.filter((m) => m.role === "user").length;
  return userTurns > 1;
}

function formatMetadataLines(
  state: AgentState,
  options?: TranscriptFormatOptions,
): string[] {
  const lines: string[] = [];
  const multiTurn = isMultiTurnSession(state);

  if (state.runID) {
    const label = multiTurn ? "Latest Run ID" : "Run ID";
    lines.push(`- ${label}: ${formatInlineCode(state.runID)}`);
  }
  if (state.runStatus) {
    const label = multiTurn ? "Latest Run Status" : "Status";
    lines.push(`- ${label}: ${state.runStatus}`);
  }
  if (state.info?.model || state.info?.provider) {
    const modelPart = state.info.model
      ? formatInlineCode(state.info.model)
      : "unknown";
    const providerPart = state.info.provider
      ? ` (${state.info.provider})`
      : "";
    lines.push(`- Model: ${modelPart}${providerPart}`);
  }
  if (state.info?.work_dir) {
    lines.push(`- Work Dir: ${formatInlineCode(state.info.work_dir)}`);
  }
  if (
    state.usage.totalTokens > 0 ||
    state.usage.inputTokens > 0 ||
    state.usage.outputTokens > 0
  ) {
    const windowPart =
      state.usage.contextWindow > 0
        ? `, ${state.usage.contextWindow} context window`
        : "";
    const label = multiTurn ? "Latest Run Tokens" : "Tokens";
    lines.push(
      `- ${label}: ${state.usage.inputTokens} input, ${state.usage.outputTokens} output, ${state.usage.totalTokens} total${windowPart}`,
    );
  }
  if (options?.exportedAt && !Number.isNaN(options.exportedAt.getTime())) {
    lines.push(`- Exported At: ${options.exportedAt.toISOString()}`);
  }

  return lines;
}

/**
 * Keeps a run's tool calls on its last message. `useAgentRun` clears `tools`
 * when the next prompt is sent, so they would be missing from the export.
 */
export function keepTools(
  messages: ChatMessage[],
  tools: ToolCard[],
): ChatMessage[] {
  if (messages.length === 0 || tools.length === 0) return messages;
  const last = messages[messages.length - 1];
  return [...messages.slice(0, -1), { ...last, tools }];
}

/**
 * Converts `useAgentRun` state into a standalone Markdown session transcript.
 */
export function formatTranscriptMarkdown(
  state: AgentState,
  options?: TranscriptFormatOptions,
): string {
  const sections: string[] = ["# harness9 Session Transcript"];
  const metaLines = formatMetadataLines(state, options);
  if (metaLines.length > 0) {
    sections.push(metaLines.join("\n"));
  }

  if (!hasExportableTranscript(state)) {
    sections.push("_No session transcript data yet._");
    return `${sections.join("\n\n")}\n`;
  }

  const multiTurn = isMultiTurnSession(state);
  const conversationBlocks: string[] = [];

  for (const message of state.messages) {
    if (message.role === "user") {
      const content = closeUnmatchedFences(message.content);
      conversationBlocks.push(
        content ? `### User\n\n${content}` : "### User\n\n_Empty prompt._",
      );
      continue;
    }

    const statusSuffix =
      message.status && message.status !== "completed"
        ? ` (${message.status})`
        : "";
    const parts: string[] = [`### Assistant${statusSuffix}`];
    if (message.thinking) {
      parts.push(`#### Thinking\n\n${formatFencedBlock(message.thinking, "text")}`);
    }
    const content = closeUnmatchedFences(message.content);
    parts.push(content || "_No text output._");
    conversationBlocks.push(parts.join("\n\n"));
  }

  if (
    state.streaming &&
    (state.streaming.content || state.streaming.thinking)
  ) {
    const parts: string[] = ["### Assistant (streaming)"];
    if (state.streaming.thinking) {
      parts.push(
        `#### Thinking\n\n${formatFencedBlock(state.streaming.thinking, "text")}`,
      );
    }
    const streamingContent = closeUnmatchedFences(state.streaming.content);
    if (streamingContent) {
      parts.push(streamingContent);
    }
    conversationBlocks.push(parts.join("\n\n"));
  }

  if (conversationBlocks.length > 0) {
    sections.push(`## Conversation\n\n${conversationBlocks.join("\n\n")}`);
  }

  // Earlier runs keep their tool calls on a message, the latest run's are in `tools`.
  let run = 0;
  const earlier: { run: number; tool: ToolCard }[] = [];
  for (const message of state.messages) {
    if (message.role === "user") run += 1;
    for (const tool of message.tools ?? []) earlier.push({ run, tool });
  }
  const calls = [...earlier, ...state.tools.map((tool) => ({ run, tool }))];

  if (calls.length > 0) {
    const toolBlocks = calls.map(({ run: toolRun, tool }, index) => {
      const status = tool.running
        ? "running"
        : tool.isError
          ? "error"
          : "completed";
      const meta = [
        earlier.length > 0 ? `Run ${toolRun}` : "",
        status,
        typeof tool.turn === "number" ? `Turn ${tool.turn}` : "",
        typeof tool.durationMs === "number" ? `${tool.durationMs}ms` : "",
      ]
        .filter(Boolean)
        .join(", ");

      const parts: string[] = [
        `### ${index + 1}. ${formatInlineCode(tool.name || "(unknown)")} (${meta})`,
      ];

      if (tool.toolCallId) {
        parts.push(`- Tool Call ID: ${formatInlineCode(tool.toolCallId)}`);
      }
      if (tool.argumentsText) {
        const lang = detectCodeLanguage(tool.argumentsText);
        parts.push(
          `#### Arguments\n\n${formatFencedBlock(tool.argumentsText, lang)}`,
        );
      }
      if (tool.output !== undefined) {
        const label = tool.isError ? "#### Error Output" : "#### Output";
        if (tool.output.length > 0) {
          parts.push(`${label}\n\n${formatFencedBlock(tool.output, "text")}`);
        } else if (!tool.running) {
          parts.push(`${label}\n\n_Empty output._`);
        }
      }
      return parts.join("\n\n");
    });

    const latestOnly = multiTurn && earlier.length === 0;
    const toolHeading = latestOnly
      ? "## Latest Run Tool Calls"
      : "## Tool Calls";
    const toolIntro = latestOnly
      ? "_Tool calls below are from the latest run only._\n\n"
      : "";
    sections.push(`${toolHeading}\n\n${toolIntro}${toolBlocks.join("\n\n")}`);
  }

  if (state.error) {
    sections.push(`## Error\n\n${formatFencedBlock(state.error, "text")}`);
  }

  return `${sections.join("\n\n")}\n`;
}

/**
 * Triggers a client-side Markdown file download and revokes the temporary
 * object URL after a short delay so browsers that read Blob URLs
 * asynchronously can finish starting the download.
 */
export function downloadMarkdownFile(filename: string, content: string): void {
  const blob = new Blob([content], { type: "text/markdown;charset=utf-8" });
  const url = URL.createObjectURL(blob);
  const link = document.createElement("a");
  link.href = url;
  link.download = filename;
  link.style.display = "none";
  const parent = document.body ?? document.documentElement;
  parent?.appendChild(link);
  let clicked = false;
  try {
    link.click();
    clicked = true;
  } finally {
    link.remove();
    if (clicked) {
      setTimeout(() => URL.revokeObjectURL(url), 1000);
    } else {
      URL.revokeObjectURL(url);
    }
  }
}

/**
 * Copies Markdown text to the system clipboard via the Clipboard API.
 * Returns `true` on success and `false` when the API is unavailable or the
 * write rejects. Never throws.
 */
export async function copyMarkdownToClipboard(
  content: string,
): Promise<boolean> {
  const clipboard = globalThis.navigator?.clipboard;
  const writeText = clipboard?.writeText;
  if (typeof writeText !== "function") {
    return false;
  }
  try {
    await writeText.call(clipboard, content);
    return true;
  } catch {
    return false;
  }
}
