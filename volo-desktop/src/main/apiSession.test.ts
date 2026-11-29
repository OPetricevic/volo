import { describe, it, expect, vi } from "vitest";
import { createApiSession, type TokenStore } from "./apiSession";
import type { FetchFn } from "./apiProxy";

function memoryStore(initial: string | null = null): TokenStore & { token: string | null } {
  const s = {
    token: initial,
    getToken: () => s.token,
    setToken: (t: string) => {
      s.token = t;
    },
    clearToken: () => {
      s.token = null;
    },
    getDeviceId: () => "desktop-test-device",
  };
  return s;
}

type Call = { url: string; method: string; headers: Record<string, string>; body?: string };

/** Fake API: registration issues tok-1, tok-2, ...; protected routes accept tokens in `valid`. */
function fakeApi() {
  const calls: Call[] = [];
  const valid = new Set<string>();
  let issued = 0;
  const fetchFn: FetchFn = vi.fn(async (url, init) => {
    calls.push({ url, method: init.method, headers: init.headers, body: init.body });
    const path = url.replace("https://api.example.com", "");
    const reply = (status: number, data: unknown) => ({ status, text: async () => JSON.stringify(data) });
    if (path === "/api/v1/auth/device") {
      const t = `tok-${++issued}`;
      valid.add(t);
      return reply(201, { data: { token: t } });
    }
    if (path === "/health") return reply(200, { data: { status: "ok" } });
    const auth = init.headers["Authorization"]?.replace("Bearer ", "");
    return !auth || !valid.has(auth) ? reply(401, { error: "unauthorized" }) : reply(200, { data: { path } });
  });
  return { fetchFn, calls, valid, registrations: () => calls.filter((c) => c.url.endsWith("/auth/device")).length };
}

const mk = (api: ReturnType<typeof fakeApi>, store: TokenStore) =>
  createApiSession({ baseUrl: "https://api.example.com", store, fetchFn: api.fetchFn });

describe("createApiSession", () => {
  it("registers on first use, stores the token and sends it", async () => {
    const api = fakeApi();
    const store = memoryStore();
    const res = await mk(api, store).request({ method: "GET", path: "/api/v1/history" });
    expect(res.status).toBe(200);
    expect(JSON.parse(api.calls[0].body!)).toEqual({ device_id: "desktop-test-device", device_name: "Volo Desktop", platform: "desktop" });
    expect(api.calls[0].headers.Authorization).toBeUndefined();
    expect(api.calls[1].headers.Authorization).toBe("Bearer tok-1");
    expect(store.token).toBe("tok-1");
  });

  it("reuses a stored token without registering", async () => {
    const api = fakeApi();
    api.valid.add("saved");
    const session = mk(api, memoryStore("saved"));
    await session.request({ method: "GET", path: "/api/v1/macros" });
    await session.request({ method: "GET", path: "/api/v1/macros" });
    expect(api.registrations()).toBe(0);
  });

  it("shares one registration between concurrent first calls", async () => {
    const api = fakeApi();
    const session = mk(api, memoryStore());
    const rs = await Promise.all([
      session.request({ method: "GET", path: "/api/v1/history" }),
      session.request({ method: "GET", path: "/api/v1/macros" }),
    ]);
    expect(rs.every((r) => r.status === 200)).toBe(true);
    expect(api.registrations()).toBe(1);
  });

  it("re-registers once and retries when the token is rejected", async () => {
    const api = fakeApi();
    const store = memoryStore("stale");
    const res = await mk(api, store).request({ method: "GET", path: "/api/v1/history" });
    expect(res.status).toBe(200);
    expect(api.registrations()).toBe(1);
    expect(store.token).toBe("tok-1");
    const hist = api.calls.filter((c) => c.url.endsWith("/api/v1/history"));
    expect(hist.map((c) => c.headers.Authorization)).toEqual(["Bearer stale", "Bearer tok-1"]);
  });

  it("does not loop if the API keeps answering 401", async () => {
    const calls: string[] = [];
    const fetchFn: FetchFn = async (url) => {
      calls.push(url);
      return url.endsWith("/auth/device")
        ? { status: 201, text: async () => JSON.stringify({ data: { token: "t" } }) }
        : { status: 401, text: async () => "{}" };
    };
    const res = await createApiSession({ baseUrl: "https://api.example.com", store: memoryStore("old"), fetchFn }).request({
      method: "GET",
      path: "/api/v1/history",
    });
    expect(res.status).toBe(401);
    expect(calls.length).toBe(3); // protected, register, protected - then stop
  });

  it("never sends the token to public routes", async () => {
    const api = fakeApi();
    api.valid.add("saved");
    await mk(api, memoryStore("saved")).request({ method: "GET", path: "/health" });
    expect(api.calls[0].headers.Authorization).toBeUndefined();
    expect(api.registrations()).toBe(0);
  });

  it("ignores an Authorization header supplied by the caller", async () => {
    const api = fakeApi();
    api.valid.add("real");
    await mk(api, memoryStore("real")).request({
      method: "GET",
      path: "/api/v1/history",
      headers: { Authorization: "Bearer attacker-chosen" },
    });
    expect(api.calls[0].headers.Authorization).toBe("Bearer real");
  });

  it("returns status 0 (never throws) when the API is unreachable or registration fails", async () => {
    const down = createApiSession({
      baseUrl: "https://api.example.com",
      store: memoryStore(),
      fetchFn: async () => {
        throw new Error("ECONNREFUSED");
      },
    });
    expect((await down.request({ method: "GET", path: "/api/v1/history" })).status).toBe(0);
    expect((await down.request({ method: "GET", path: "/health" })).status).toBe(0);

    const refused = createApiSession({
      baseUrl: "https://api.example.com",
      store: memoryStore(),
      fetchFn: async () => ({ status: 500, text: async () => "{}" }),
    });
    const res = await refused.request({ method: "GET", path: "/api/v1/history" });
    expect(res.status).toBe(0);
    expect(res.body).toMatch(/registration failed \(HTTP 500\)/);
  });
});
