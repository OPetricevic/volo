import { describe, it, expect, vi } from "vitest";
import { createApiClient, type ApiRequest, type ApiResult, type TokenStore } from "./api";

function memoryStore(initialToken: string | null = null): TokenStore & { token: string | null } {
  const s = {
    token: initialToken,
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

const json = (status: number, data: unknown): ApiResult => ({ status, body: JSON.stringify(data) });

/** A fake API: registration hands out tokens "tok-1", "tok-2", ...; protected routes accept `valid`. */
function fakeApi() {
  const calls: ApiRequest[] = [];
  let issued = 0;
  const state = { valid: new Set<string>() };
  const transport = vi.fn(async (req: ApiRequest): Promise<ApiResult> => {
    calls.push(req);
    if (req.path === "/api/v1/auth/device") {
      const token = `tok-${++issued}`;
      state.valid.add(token);
      return json(201, { data: { token } });
    }
    if (req.path === "/health") return json(200, { data: { status: "ok" } });
    const auth = req.headers?.Authorization?.replace("Bearer ", "");
    if (!auth || !state.valid.has(auth)) return json(401, { error: "unauthorized" });
    return json(200, { data: { ok: true, path: req.path } });
  });
  return { transport, calls, state, registrations: () => calls.filter((c) => c.path === "/api/v1/auth/device").length };
}

describe("createApiClient", () => {
  it("registers a device on first use and sends the token", async () => {
    const api = fakeApi();
    const store = memoryStore();
    const { apiFetch } = createApiClient({ transport: api.transport, store });

    const res = await apiFetch("/api/v1/history?page=1");
    expect(res.ok).toBe(true);
    expect((await res.json()).data.path).toBe("/api/v1/history?page=1");

    const reg = api.calls[0];
    expect(reg.path).toBe("/api/v1/auth/device");
    expect(JSON.parse(reg.body!)).toEqual({ device_id: "desktop-test-device", device_name: "Volo Desktop", platform: "desktop" });
    expect(reg.headers?.Authorization).toBeUndefined();
    expect(api.calls[1].headers?.Authorization).toBe("Bearer tok-1");
    expect(store.token).toBe("tok-1");
  });

  it("reuses the stored token without registering again", async () => {
    const api = fakeApi();
    api.state.valid.add("saved");
    const { apiFetch } = createApiClient({ transport: api.transport, store: memoryStore("saved") });
    await apiFetch("/api/v1/macros");
    await apiFetch("/api/v1/macros");
    expect(api.registrations()).toBe(0);
  });

  it("shares one registration between concurrent first calls", async () => {
    const api = fakeApi();
    const { apiFetch } = createApiClient({ transport: api.transport, store: memoryStore() });
    const results = await Promise.all([apiFetch("/api/v1/history"), apiFetch("/api/v1/macros"), apiFetch("/api/v1/history/context")]);
    expect(results.every((r) => r.ok)).toBe(true);
    expect(api.registrations()).toBe(1);
  });

  it("re-registers once and retries when the token is rejected (401)", async () => {
    const api = fakeApi();
    const store = memoryStore("stale-token"); // not in api.state.valid
    const { apiFetch } = createApiClient({ transport: api.transport, store });

    const res = await apiFetch("/api/v1/history");
    expect(res.ok).toBe(true);
    expect(api.registrations()).toBe(1);
    expect(store.token).toBe("tok-1");
    const protectedCalls = api.calls.filter((c) => c.path === "/api/v1/history");
    expect(protectedCalls.map((c) => c.headers?.Authorization)).toEqual(["Bearer stale-token", "Bearer tok-1"]);
  });

  it("does not loop forever if the API keeps answering 401", async () => {
    const calls: ApiRequest[] = [];
    const transport = async (req: ApiRequest): Promise<ApiResult> => {
      calls.push(req);
      if (req.path === "/api/v1/auth/device") return json(201, { data: { token: "t" } });
      return json(401, { error: "nope" });
    };
    const { apiFetch } = createApiClient({ transport, store: memoryStore("old") });
    const res = await apiFetch("/api/v1/history");
    expect(res.status).toBe(401);
    expect(res.ok).toBe(false);
    expect(calls.length).toBe(3); // protected, register, protected - then stop
  });

  it("does not send credentials to public routes", async () => {
    const api = fakeApi();
    const { apiFetch } = createApiClient({ transport: api.transport, store: memoryStore("saved") });
    const res = await apiFetch("/health");
    expect(res.ok).toBe(true);
    expect(api.calls[0].headers?.Authorization).toBeUndefined();
    expect(api.registrations()).toBe(0);
  });

  it("passes method, body and headers through to the transport", async () => {
    const api = fakeApi();
    api.state.valid.add("t");
    const { apiFetch } = createApiClient({ transport: api.transport, store: memoryStore("t") });
    await apiFetch("/api/v1/macros", { method: "POST", body: '{"a":1}', headers: { "Content-Type": "application/json" } });
    expect(api.calls[0]).toMatchObject({ method: "POST", path: "/api/v1/macros", body: '{"a":1}' });
    expect(api.calls[0].headers).toMatchObject({ "Content-Type": "application/json", Authorization: "Bearer t" });
  });

  it("throws a clear error when the API is unreachable (status 0)", async () => {
    const transport = async (): Promise<ApiResult> => ({ status: 0, body: "ECONNREFUSED" });
    const { apiFetch } = createApiClient({ transport, store: memoryStore() });
    await expect(apiFetch("/api/v1/history")).rejects.toThrow(/Cannot reach the Volo API/);
    await expect(apiFetch("/health")).rejects.toThrow(/Cannot reach the Volo API/);
  });

  it("throws when device registration is refused or returns no token", async () => {
    const refused = createApiClient({ transport: async () => json(500, { error: "db down" }), store: memoryStore() });
    await expect(refused.apiFetch("/api/v1/history")).rejects.toThrow(/registration failed \(HTTP 500\)/);
    const noToken = createApiClient({ transport: async () => json(201, { data: {} }), store: memoryStore() });
    await expect(noToken.apiFetch("/api/v1/history")).rejects.toThrow(/registration failed/);
  });

  it("managedAuth: forwards requests untouched and never registers or sends a token", async () => {
    const api = fakeApi();
    const store = memoryStore("should-not-be-used");
    const { apiFetch } = createApiClient({ transport: api.transport, store, managedAuth: true });

    const res = await apiFetch("/api/v1/history?page=1", { method: "POST", body: "{}", headers: { "Content-Type": "application/json" } });
    expect(res.status).toBe(401); // the fake needs a token, and the renderer rightly adds none
    expect(api.calls).toHaveLength(1);
    expect(api.calls[0]).toMatchObject({ method: "POST", path: "/api/v1/history?page=1", body: "{}" });
    expect(api.calls[0].headers?.Authorization).toBeUndefined();
    expect(api.registrations()).toBe(0);
    expect(store.token).toBe("should-not-be-used");
  });

  it("managedAuth: still reports an unreachable API clearly", async () => {
    const transport = async (): Promise<ApiResult> => ({ status: 0, body: "ECONNREFUSED" });
    const { apiFetch } = createApiClient({ transport, store: memoryStore(), managedAuth: true });
    await expect(apiFetch("/api/v1/history")).rejects.toThrow(/Cannot reach the Volo API/);
  });

  it("can register again after a failed registration", async () => {
    let n = 0;
    const transport = async (req: ApiRequest): Promise<ApiResult> => {
      if (req.path === "/api/v1/auth/device") return ++n === 1 ? json(500, {}) : json(201, { data: { token: "ok" } });
      return json(200, { data: {} });
    };
    const { apiFetch } = createApiClient({ transport, store: memoryStore() });
    await expect(apiFetch("/api/v1/history")).rejects.toThrow();
    expect((await apiFetch("/api/v1/history")).ok).toBe(true);
  });
});
