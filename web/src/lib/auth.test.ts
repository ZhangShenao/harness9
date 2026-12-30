import { afterEach, describe, expect, it, vi } from "vitest";
import {
  authHeaders,
  captureAPITokenFromURL,
  getAPIToken,
  resetAPITokenState,
  withTokenQuery,
} from "./auth";

function installSessionStorage(): Map<string, string> {
  const store = new Map<string, string>();
  vi.stubGlobal("sessionStorage", {
    getItem: (key: string) => store.get(key) ?? null,
    setItem: (key: string, value: string) => {
      store.set(key, value);
    },
    removeItem: (key: string) => {
      store.delete(key);
    },
  });
  return store;
}

afterEach(() => {
  resetAPITokenState();
  vi.unstubAllGlobals();
});

describe("API token helpers", () => {
  it("reads token from the startup URL and persists it", () => {
    const store = installSessionStorage();
    const token = captureAPITokenFromURL("http://127.0.0.1:8787/?token=secret-token");
    expect(token).toBe("secret-token");
    expect(store.get("harness9.apiToken")).toBe("secret-token");
    expect(getAPIToken()).toBe("secret-token");
    expect(authHeaders()).toEqual({ Authorization: "Bearer secret-token" });
    expect(withTokenQuery("/runs/run_1/events?last_event_id=0")).toBe(
      "/runs/run_1/events?last_event_id=0&token=secret-token",
    );
  });

  it("decodes URL-encoded tokens from the startup URL", () => {
    installSessionStorage();
    expect(captureAPITokenFromURL("http://127.0.0.1:8787/?token=abc%2Bdef")).toBe(
      "abc+def",
    );
    expect(getAPIToken()).toBe("abc+def");
  });

  it("keeps the captured token in memory when session storage throws", () => {
    vi.stubGlobal("sessionStorage", {
      getItem: () => {
        throw new Error("blocked");
      },
      setItem: () => {
        throw new Error("blocked");
      },
      removeItem: () => {
        throw new Error("blocked");
      },
    });
    expect(captureAPITokenFromURL("http://127.0.0.1:8787/?token=memory-token")).toBe(
      "memory-token",
    );
    expect(getAPIToken()).toBe("memory-token");
    expect(authHeaders()).toEqual({ Authorization: "Bearer memory-token" });
  });

  it("leaves requests unchanged when no token is available", () => {
    installSessionStorage();
    expect(getAPIToken()).toBe("");
    expect(authHeaders()).toEqual({});
    expect(withTokenQuery("/runs/run_1/events?last_event_id=0")).toBe(
      "/runs/run_1/events?last_event_id=0",
    );
  });
});
