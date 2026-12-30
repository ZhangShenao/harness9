const STORAGE_KEY = "harness9.apiToken";

let memoryToken = "";

function readStoredToken(): string {
  try {
    const stored = sessionStorage.getItem(STORAGE_KEY);
    if (stored) return stored;
  } catch {
    // 存储不可用时退回到内存中的 token。
  }
  return memoryToken;
}

function writeStoredToken(token: string): void {
  memoryToken = token;
  try {
    sessionStorage.setItem(STORAGE_KEY, token);
  } catch {
    // 非浏览器测试环境或浏览器禁用存储时，仍保留内存副本。
  }
}

/** 仅供测试重置模块内状态。 */
export function resetAPITokenState(): void {
  memoryToken = "";
  try {
    sessionStorage.removeItem(STORAGE_KEY);
  } catch {
    // 忽略不可用的存储。
  }
}

/** 从启动 URL 读取 token，写入 sessionStorage，并从地址栏移除。 */
export function captureAPITokenFromURL(
  href = typeof window === "undefined" ? "" : window.location.href,
): string {
  if (!href) return readStoredToken();
  let parsed: URL;
  try {
    parsed = new URL(href);
  } catch {
    return readStoredToken();
  }
  const token = parsed.searchParams.get("token")?.trim() ?? "";
  if (token) {
    writeStoredToken(token);
    parsed.searchParams.delete("token");
    if (typeof window !== "undefined" && window.history?.replaceState) {
      const next = `${parsed.pathname}${parsed.search}${parsed.hash}`;
      window.history.replaceState({}, "", next);
    }
    return token;
  }
  return getAPIToken();
}

export function getAPIToken(): string {
  const stored = readStoredToken();
  if (stored) return stored;
  const fromVite = import.meta.env.VITE_API_TOKEN;
  return typeof fromVite === "string" ? fromVite.trim() : "";
}

export function authHeaders(): Record<string, string> {
  const token = getAPIToken();
  return token ? { Authorization: `Bearer ${token}` } : {};
}

export function withTokenQuery(path: string): string {
  const token = getAPIToken();
  if (!token) return path;
  const join = path.includes("?") ? "&" : "?";
  return `${path}${join}token=${encodeURIComponent(token)}`;
}
