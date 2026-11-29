/**
 * API client for the desktop renderer.
 *
 * - Calls go through the main process (IPC) when running in Electron, so CORS never applies
 *   (the packaged UI is served from file://). In a plain browser it falls back to fetch.
 * - The protected API routes need a JWT. In Electron the main process owns it (apiSession.ts: registers
 *   an anonymous device, keeps the token encrypted, retries once on 401) and the renderer never sees it.
 *   In a plain browser this file does the same itself, with the token in localStorage.
 */
import { config } from "./config";

export interface ApiRequest {
  method: string;
  path: string;
  headers?: Record<string, string>;
  body?: string;
}

export interface ApiResult {
  status: number;
  body: string;
}

export type ApiTransport = (req: ApiRequest) => Promise<ApiResult>;

export interface TokenStore {
  getToken(): string | null;
  setToken(token: string): void;
  clearToken(): void;
  /** Stable per-installation id used to register the device. */
  getDeviceId(): string;
}

/** The subset of Response that the views use. */
export interface ApiResponse {
  ok: boolean;
  status: number;
  json<T = any>(): Promise<T>;
  text(): Promise<string>;
}

const PUBLIC_PATHS = new Set(["/health", "/api/health", "/api/v1/auth/device"]);
const TOKEN_KEY = "volo_auth_token";
const DEVICE_ID_KEY = "volo_device_id";

function toResponse(r: ApiResult): ApiResponse {
  return {
    ok: r.status >= 200 && r.status < 300,
    status: r.status,
    text: async () => r.body,
    json: async () => JSON.parse(r.body),
  };
}

/**
 * `managedAuth: true` means the transport owns authentication (the Electron main process registers the
 * device, holds the token and retries on 401), so the renderer just forwards requests and never touches
 * a token. Without it (plain browser fallback) this client does that itself with `store`.
 */
export function createApiClient(opts: { transport: ApiTransport; store: TokenStore; managedAuth?: boolean }) {
  const { transport, store, managedAuth = false } = opts;
  let registering: Promise<string> | null = null;

  async function register(): Promise<string> {
    // Concurrent first calls share one registration.
    if (!registering) {
      registering = (async () => {
        const res = await transport({
          method: "POST",
          path: "/api/v1/auth/device",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify({ device_id: store.getDeviceId(), device_name: "Volo Desktop", platform: "desktop" }),
        });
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

  async function send(path: string, init: { method?: string; body?: string; headers?: Record<string, string> }, token: string | null) {
    const headers: Record<string, string> = { ...(init.headers ?? {}) };
    if (token) headers["Authorization"] = `Bearer ${token}`;
    return transport({ method: init.method ?? "GET", path, headers, body: init.body });
  }

  async function apiFetch(path: string, init: { method?: string; body?: string; headers?: Record<string, string> } = {}): Promise<ApiResponse> {
    if (managedAuth) {
      const res = await transport({ method: init.method ?? "GET", path, headers: init.headers, body: init.body });
      if (res.status === 0) throw new Error(`Cannot reach the Volo API: ${res.body}`);
      return toResponse(res);
    }

    if (PUBLIC_PATHS.has(path.split("?")[0])) {
      const res = await send(path, init, null);
      if (res.status === 0) throw new Error(`Cannot reach the Volo API: ${res.body}`);
      return toResponse(res);
    }

    let token = store.getToken() ?? (await register());
    let res = await send(path, init, token);
    if (res.status === 401) {
      // Token expired or revoked: get a fresh anonymous token and retry exactly once.
      store.clearToken();
      token = await register();
      res = await send(path, init, token);
    }
    if (res.status === 0) throw new Error(`Cannot reach the Volo API: ${res.body}`);
    return toResponse(res);
  }

  return { apiFetch };
}

// ── Default instance (Electron renderer) ─────────────────────────────────────

function browserStore(): TokenStore {
  const mem = new Map<string, string>();
  const get = (k: string): string | null => {
    try {
      return window.localStorage.getItem(k) ?? mem.get(k) ?? null;
    } catch {
      return mem.get(k) ?? null;
    }
  };
  const set = (k: string, v: string) => {
    mem.set(k, v);
    try {
      window.localStorage.setItem(k, v);
    } catch {
      /* in-memory only */
    }
  };
  return {
    getToken: () => get(TOKEN_KEY),
    setToken: (t) => set(TOKEN_KEY, t),
    clearToken: () => {
      mem.delete(TOKEN_KEY);
      try {
        window.localStorage.removeItem(TOKEN_KEY);
      } catch {
        /* ignore */
      }
    },
    getDeviceId: () => {
      let id = get(DEVICE_ID_KEY);
      if (!id) {
        id = `desktop-${crypto.randomUUID()}`;
        set(DEVICE_ID_KEY, id);
      }
      return id;
    },
  };
}

/** IPC to the main process in Electron; plain fetch otherwise (e.g. the renderer opened in a browser). */
const defaultTransport: ApiTransport = async (req) => {
  if (typeof window !== "undefined" && window.volo?.apiRequest) {
    return window.volo.apiRequest(req);
  }
  try {
    const res = await fetch(`${config.apiUrl}${req.path}`, { method: req.method, headers: req.headers, body: req.body });
    return { status: res.status, body: await res.text() };
  } catch (err) {
    return { status: 0, body: err instanceof Error ? err.message : "request failed" };
  }
};

let defaultClient: ReturnType<typeof createApiClient> | null = null;

/** Authenticated request to the Volo API: `apiFetch("/api/v1/history?page=1")`. */
export function apiFetch(path: string, init?: { method?: string; body?: string; headers?: Record<string, string> }): Promise<ApiResponse> {
  const inElectron = typeof window !== "undefined" && !!window.volo?.apiRequest;
  defaultClient ??= createApiClient({ transport: defaultTransport, store: browserStore(), managedAuth: inElectron });
  return defaultClient.apiFetch(path, init);
}
