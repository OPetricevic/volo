/**
 * Volo API Client
 *
 * Handles all communication with the Go backend.
 * Falls back to local-only mode if the API is unreachable.
 */

// Injected at build time (VITE_API_URL). Local dev builds fall back to localhost;
// `build:staging` / `package` refuse to build without it (see vite.config.ts).
const API_ORIGIN = (import.meta.env.VITE_API_URL || "http://localhost:8080").replace(/\/+$/, "");
const API_BASE = `${API_ORIGIN}/api/v1`;

// Storage keys
const TOKEN_KEY = "volo_auth_token";
const DEVICE_ID_KEY = "volo_device_id";

interface ApiResponse<T> {
  data?: T;
  error?: {
    code: string;
    message: string;
    internal_error?: string;
  };
}

interface AuthResponse {
  token: string;
  user: { id: string; role: string };
  device: { id: string; device_id: string };
}

interface CommandResponse {
  action: string;
  target?: string;
  query?: string;
  confidence: number;
  suggestions?: string[];
  execute?: { url: string; auto_play?: boolean };
}

interface HistoryResponse {
  commands: Array<{
    id: string;
    transcript: string;
    parsed_action: string;
    parsed_target?: string;
    parsed_query?: string;
    confidence: number;
    executed_at: string;
  }>;
  total: number;
  page: number;
  page_size: number;
}

// ─── Device ID ───────────────────────────────────────────

function generateDeviceId(): string {
  return "ext-" + crypto.randomUUID();
}

async function getDeviceId(): Promise<string> {
  const result = await chrome.storage.local.get(DEVICE_ID_KEY);
  if (result[DEVICE_ID_KEY]) return result[DEVICE_ID_KEY];

  const id = generateDeviceId();
  await chrome.storage.local.set({ [DEVICE_ID_KEY]: id });
  return id;
}

// ─── Token Management ────────────────────────────────────

async function getToken(): Promise<string | null> {
  const result = await chrome.storage.local.get(TOKEN_KEY);
  return result[TOKEN_KEY] || null;
}

async function setToken(token: string): Promise<void> {
  await chrome.storage.local.set({ [TOKEN_KEY]: token });
}

async function clearToken(): Promise<void> {
  await chrome.storage.local.remove(TOKEN_KEY);
}

// ─── HTTP Helpers ────────────────────────────────────────

async function request<T>(
  method: string,
  path: string,
  body?: unknown,
  auth = true
): Promise<ApiResponse<T>> {
  const headers: Record<string, string> = {
    "Content-Type": "application/json",
  };

  if (auth) {
    const token = await getToken();
    if (token) {
      headers["Authorization"] = `Bearer ${token}`;
    }
  }

  try {
    const response = await fetch(`${API_BASE}${path}`, {
      method,
      headers,
      body: body ? JSON.stringify(body) : undefined,
    });

    const data: ApiResponse<T> = await response.json();
    return data;
  } catch {
    // Network error — API unreachable
    return {
      error: {
        code: "NETWORK_ERROR",
        message: "Cannot reach Volo API. Running in offline mode.",
      },
    };
  }
}

// ─── Public API ──────────────────────────────────────────

/**
 * Register this device with the backend.
 * Called once on first install. Returns a JWT token.
 */
export async function registerDevice(): Promise<boolean> {
  const deviceId = await getDeviceId();

  const platform = "extension";
  const deviceName = `Chrome on ${navigator.platform}`;

  const result = await request<AuthResponse>("POST", "/auth/device", {
    device_id: deviceId,
    device_name: deviceName,
    platform,
  }, false);

  if (result.data?.token) {
    await setToken(result.data.token);
    return true;
  }

  console.warn("[Volo API] Registration failed:", result.error);
  return false;
}

/**
 * Check if we have a valid token stored.
 */
export async function isAuthenticated(): Promise<boolean> {
  const token = await getToken();
  return token !== null;
}

/**
 * Send a voice command to the backend for processing + history storage.
 * Returns the parsed command, or null if API is unreachable.
 */
export async function sendCommand(
  transcript: string,
  _currentUrl?: string // accepted for the retry queue's shape; deliberately NOT sent (data minimisation)
): Promise<CommandResponse | null> {
  const result = await request<CommandResponse>("POST", "/command", {
    transcript,
    context: {
      timestamp: new Date().toISOString(),
    },
  });

  if (result.data) return result.data;

  // API error or offline — return null (caller falls back to local parsing)
  if (result.error?.code !== "NETWORK_ERROR") {
    console.warn("[Volo API] Command failed:", result.error);
  }
  return null;
}

/**
 * Get command history.
 */
export async function getHistory(
  page = 1,
  pageSize = 20
): Promise<HistoryResponse | null> {
  const result = await request<HistoryResponse>(
    "GET",
    `/history?page=${page}&page_size=${pageSize}`
  );
  return result.data || null;
}

/**
 * Clear all command history.
 */
export async function clearHistory(): Promise<boolean> {
  const result = await request<{ status: string }>("DELETE", "/history");
  return result.data?.status === "cleared";
}

/**
 * Logout (revoke current session).
 */
export async function logout(): Promise<void> {
  await request("POST", "/auth/logout");
  await clearToken();
}

/**
 * Check if the API is reachable.
 */
export async function healthCheck(): Promise<boolean> {
  try {
    const response = await fetch(`${API_BASE.replace("/api/v1", "")}/health`, {
      method: "GET",
      signal: AbortSignal.timeout(3000),
    });
    return response.ok;
  } catch {
    return false;
  }
}

// ─── Macros ──────────────────────────────────────────────

export interface MacroAction {
  type: string;
  url: string;
}

export interface Macro {
  id: string;
  trigger_phrase: string;
  name: string;
  actions: MacroAction[];
  enabled: boolean;
}

const MACROS_CACHE_KEY = "volo_macros_cache";
const MACROS_LAST_FETCH_KEY = "volo_macros_last_fetch";
const MACROS_CACHE_TTL = 5 * 60 * 1000; // 5 minutes

/**
 * Fetch enabled macros from API and cache locally.
 * Returns cached version if API is unreachable.
 */
export async function fetchMacros(): Promise<Macro[]> {
  const result = await request<{ macros: Macro[] }>("GET", "/macros/enabled");

  if (result.data?.macros) {
    // Cache the fresh data
    await chrome.storage.local.set({
      [MACROS_CACHE_KEY]: result.data.macros,
      [MACROS_LAST_FETCH_KEY]: Date.now(),
    });
    return result.data.macros;
  }

  // API unreachable — return cached
  return getCachedMacros();
}

/**
 * Get macros from local cache (no network call).
 */
export async function getCachedMacros(): Promise<Macro[]> {
  const result = await chrome.storage.local.get(MACROS_CACHE_KEY);
  return result[MACROS_CACHE_KEY] || [];
}

/**
 * Check if cache is stale and needs refresh.
 */
export async function isMacroCacheStale(): Promise<boolean> {
  const result = await chrome.storage.local.get(MACROS_LAST_FETCH_KEY);
  const lastFetch = result[MACROS_LAST_FETCH_KEY] || 0;
  return Date.now() - lastFetch > MACROS_CACHE_TTL;
}

/**
 * Match a transcript against cached macros.
 * Returns the matching macro or null.
 */
export async function matchMacro(transcript: string): Promise<Macro | null> {
  const macros = await getCachedMacros();
  const normalized = transcript.toLowerCase().trim();

  for (const macro of macros) {
    if (normalized === macro.trigger_phrase || normalized.includes(macro.trigger_phrase)) {
      return macro;
    }
  }

  return null;
}
