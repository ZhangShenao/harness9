import type {
  ApiInfo,
  CreateRunResponse,
  RunSnapshot,
} from "../types";
import { authHeaders } from "./auth";

const rawBase = (import.meta.env.VITE_API_BASE as string | undefined) ?? "";
export const API_BASE = rawBase.replace(/\/+$/, "");

export class ApiError extends Error {
  readonly status: number;
  readonly code: string;

  constructor(message: string, status = 0, code = "network_error") {
    super(message);
    this.name = "ApiError";
    this.status = status;
    this.code = code;
  }
}

function url(path: string): string {
  return `${API_BASE}${path}`;
}

async function parseError(resp: Response): Promise<ApiError> {
  let message = `HTTP ${resp.status}`;
  let code = "http_error";
  try {
    const body = (await resp.json()) as {
      error?: { code?: string; message?: string };
    };
    if (body?.error?.message) message = body.error.message;
    if (body?.error?.code) code = body.error.code;
  } catch {
    // 非 JSON 错误体（代理层 502 等）保留状态码信息。
  }
  return new ApiError(message, resp.status, code);
}

async function requestJSON<T>(path: string, init?: RequestInit): Promise<T> {
  let resp: Response;
  try {
    resp = await fetch(url(path), {
      ...init,
      headers: {
        "Content-Type": "application/json",
        ...authHeaders(),
        ...(init?.headers ?? {}),
      },
    });
  } catch (error) {
    throw new ApiError(
      `无法连接 harness9-server：${error instanceof Error ? error.message : String(error)}`,
      0,
      "connection_failed",
    );
  }
  if (!resp.ok) throw await parseError(resp);
  return (await resp.json()) as T;
}

export interface HistoryMessage {
  role: "user" | "assistant";
  content: string;
}

export function createRun(
  prompt: string,
  history: HistoryMessage[],
): Promise<CreateRunResponse> {
  return requestJSON<CreateRunResponse>("/runs", {
    method: "POST",
    body: JSON.stringify({ prompt, history }),
  });
}

export function cancelRun(runId: string): Promise<RunSnapshot> {
  return requestJSON<RunSnapshot>(
    `/runs/${encodeURIComponent(runId)}/cancel`,
    { method: "POST" },
  );
}

export function getRun(runId: string): Promise<RunSnapshot> {
  return requestJSON<RunSnapshot>(`/runs/${encodeURIComponent(runId)}`);
}

export function getInfo(): Promise<ApiInfo> {
  return requestJSON<ApiInfo>("/api/info");
}
