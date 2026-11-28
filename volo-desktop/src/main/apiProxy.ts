/**
 * API proxy for the renderer.
 *
 * The packaged app loads its UI from file://, so browser fetches would carry `Origin: null` and be
 * blocked by the API's CORS policy. Instead the renderer asks the main process to make the request
 * (IPC "api:request"), which also means the renderer can only ever talk to the one configured API
 * origin, with a small allow-list of methods, paths and headers.
 *
 * This file deliberately has no Electron import so it can be unit-tested.
 */

export interface ApiRequest {
  method: string;
  path: string;
  headers?: Record<string, string>;
  body?: string;
}

export interface ApiResult {
  /** HTTP status, or 0 when the request could not be made (network error, timeout, rejected). */
  status: number;
  body: string;
}

const ALLOWED_METHODS = new Set(["GET", "POST", "PUT", "DELETE"]);
// Only the API's own routes. No scheme/host, no "//", no ".." (checked separately below).
const PATH_PATTERN = /^\/(health|api\/health|api\/v1\/[A-Za-z0-9_\-./?=&%,+:]*)$/;
const MAX_BODY_BYTES = 1_000_000;

/** Validates untrusted input from the renderer. Throws a short Error describing the problem. */
export function validateApiRequest(raw: unknown): ApiRequest {
  if (typeof raw !== "object" || raw === null) throw new Error("invalid request");
  const r = raw as Record<string, unknown>;

  const method = typeof r.method === "string" ? r.method.toUpperCase() : "";
  if (!ALLOWED_METHODS.has(method)) throw new Error(`method not allowed: ${String(r.method)}`);

  const path = r.path;
  if (typeof path !== "string" || !PATH_PATTERN.test(path)) throw new Error("path not allowed");
  let decoded: string;
  try {
    decoded = decodeURIComponent(path);
  } catch {
    throw new Error("path not allowed");
  }
  if (path.includes("..") || decoded.includes("..") || path.includes("//") || decoded.includes("//") || decoded.includes("\\")) {
    throw new Error("path not allowed");
  }

  let body: string | undefined;
  if (r.body !== undefined) {
    if (typeof r.body !== "string") throw new Error("body must be a string");
    if (new TextEncoder().encode(r.body).length > MAX_BODY_BYTES) throw new Error("body too large");
    body = r.body;
  }

  // Forward only what the API needs; everything else the renderer sends is dropped.
  const headers: Record<string, string> = {};
  if (r.headers && typeof r.headers === "object") {
    for (const [k, v] of Object.entries(r.headers as Record<string, unknown>)) {
      if (typeof v !== "string") continue;
      const key = k.toLowerCase();
      if (key === "content-type" && /^application\/json\b/i.test(v)) headers["Content-Type"] = "application/json";
      if (key === "authorization" && /^Bearer [A-Za-z0-9._~+/=-]+$/.test(v)) headers["Authorization"] = v;
    }
  }

  return { method, path, headers, body };
}

export type FetchFn = (url: string, init: { method: string; headers: Record<string, string>; body?: string; signal?: AbortSignal }) => Promise<{
  status: number;
  text(): Promise<string>;
}>;

/** Makes the (already validated) request against baseUrl. Never throws: failures become status 0. */
export async function performApiRequest(baseUrl: string, req: ApiRequest, fetchFn: FetchFn, timeoutMs = 15_000): Promise<ApiResult> {
  const target = `${baseUrl.replace(/\/+$/, "")}${req.path}`;
  try {
    const res = await fetchFn(target, {
      method: req.method,
      headers: req.headers ?? {},
      body: req.method === "GET" || req.method === "DELETE" ? undefined : req.body,
      signal: AbortSignal.timeout(timeoutMs),
    });
    return { status: res.status, body: await res.text() };
  } catch (err) {
    return { status: 0, body: err instanceof Error ? err.message : "request failed" };
  }
}
