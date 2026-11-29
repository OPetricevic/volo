/**
 * Authenticated API session, owned by the main process.
 *
 * The renderer never sees the JWT: it asks for `/api/v1/...` and this module attaches the Bearer
 * token, registers the anonymous device on first use, and on a 401 re-registers once and retries
 * (never a loop). Concurrent first calls share one registration.
 *
 * No Electron import, so it can be unit-tested; index.ts wires in net.fetch and the token store.
 */
import { performApiRequest, type ApiRequest, type ApiResult, type FetchFn } from "./apiProxy";

export interface TokenStore {
  getToken(): string | null;
  setToken(token: string): void;
  clearToken(): void;
  /** Stable per-installation id used to register the device. */
  getDeviceId(): string;
}

/** Routes that need no token (and must never be sent one). */
const PUBLIC_PATHS = new Set(["/health", "/api/health", "/api/v1/auth/device"]);

export function createApiSession(opts: { baseUrl: string; store: TokenStore; fetchFn: FetchFn; timeoutMs?: number }) {
  const { baseUrl, store, fetchFn, timeoutMs } = opts;
  let registering: Promise<string> | null = null;

  const call = (req: ApiRequest, token: string | null) =>
    performApiRequest(
      baseUrl,
      { ...req, headers: { ...(req.headers ?? {}), ...(token ? { Authorization: `Bearer ${token}` } : {}) } },
      fetchFn,
      timeoutMs,
    );

  function register(): Promise<string> {
    if (!registering) {
      registering = (async () => {
        const res = await call(
          {
            method: "POST",
            path: "/api/v1/auth/device",
            headers: { "Content-Type": "application/json" },
            body: JSON.stringify({ device_id: store.getDeviceId(), device_name: "Volo Desktop", platform: "desktop" }),
          },
          null,
        );
        if (res.status === 0) throw new Error(`Cannot reach the Volo API: ${res.body}`);
        let token: string | undefined;
        try {
          token = JSON.parse(res.body)?.data?.token;
        } catch {
          /* handled below */
        }
        if (res.status < 200 || res.status >= 300 || !token) {
          throw new Error(`Device registration failed (HTTP ${res.status})`);
        }
        store.setToken(token);
        return token;
      })().finally(() => {
        registering = null;
      });
    }
    return registering;
  }

  /** Make a validated request. Never throws: failures become `{ status: 0, body }`. */
  async function request(req: ApiRequest): Promise<ApiResult> {
    try {
      // Whatever the renderer may have sent, credentials come only from here.
      const clean: ApiRequest = { ...req, headers: { ...(req.headers ?? {}) } };
      delete clean.headers!["Authorization"];

      if (PUBLIC_PATHS.has(req.path.split("?")[0])) return await call(clean, null);

      let token = store.getToken() ?? (await register());
      let res = await call(clean, token);
      if (res.status === 401) {
        store.clearToken();
        token = await register();
        res = await call(clean, token);
      }
      return res;
    } catch (err) {
      return { status: 0, body: err instanceof Error ? err.message : "request failed" };
    }
  }

  return { request };
}
