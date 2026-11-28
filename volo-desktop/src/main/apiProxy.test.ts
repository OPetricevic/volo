import { describe, it, expect, vi } from "vitest";
import { performApiRequest, validateApiRequest, type FetchFn } from "./apiProxy";

describe("validateApiRequest", () => {
  it("accepts normal API calls and normalises the method", () => {
    expect(validateApiRequest({ method: "get", path: "/api/v1/history?page=1&page_size=50" })).toMatchObject({
      method: "GET",
      path: "/api/v1/history?page=1&page_size=50",
    });
    expect(validateApiRequest({ method: "POST", path: "/api/v1/macros", body: "{}" }).body).toBe("{}");
    expect(validateApiRequest({ method: "GET", path: "/health" }).path).toBe("/health");
    expect(validateApiRequest({ method: "DELETE", path: "/api/v1/macros/2f1c-aa" }).method).toBe("DELETE");
  });

  it.each([
    ["absolute URL", "https://evil.example/api/v1/x"],
    ["protocol-relative URL", "//evil.example/api/v1/x"],
    ["path traversal", "/api/v1/../../etc/passwd"],
    ["encoded traversal", "/api/v1/%2e%2e/admin"],
    ["double slash", "/api/v1//macros"],
    ["backslash", "/api/v1/x\\y"],
    ["outside the API", "/metrics"],
    ["empty", ""],
    ["no leading slash", "api/v1/history"],
    ["query-only host trick", "/api/v1/x@evil.example"],
  ])("rejects %s", (_name, path) => {
    expect(() => validateApiRequest({ method: "GET", path })).toThrow();
  });

  it("rejects disallowed methods and malformed input", () => {
    for (const method of ["PATCH", "OPTIONS", "CONNECT", "", undefined, 5]) {
      expect(() => validateApiRequest({ method, path: "/health" })).toThrow();
    }
    for (const bad of [null, undefined, "string", 42, []]) {
      expect(() => validateApiRequest(bad)).toThrow();
    }
    expect(() => validateApiRequest({ method: "POST", path: "/api/v1/x", body: { not: "string" } })).toThrow();
  });

  it("rejects oversized bodies", () => {
    expect(() => validateApiRequest({ method: "POST", path: "/api/v1/macros", body: "x".repeat(1_000_001) })).toThrow(/too large/);
    expect(() => validateApiRequest({ method: "POST", path: "/api/v1/macros", body: "x".repeat(1000) })).not.toThrow();
  });

  it("forwards only Content-Type (json) and a well-formed Bearer token", () => {
    const req = validateApiRequest({
      method: "POST",
      path: "/api/v1/macros",
      headers: {
        "content-type": "application/json",
        Authorization: "Bearer abc.def-123_~+/=",
        Cookie: "session=1",
        "X-Forwarded-For": "1.2.3.4",
        Host: "evil.example",
      },
    });
    expect(req.headers).toEqual({ "Content-Type": "application/json", Authorization: "Bearer abc.def-123_~+/=" });
  });

  it("drops a malformed Authorization header and non-JSON content types", () => {
    const req = validateApiRequest({
      method: "POST",
      path: "/api/v1/macros",
      headers: { Authorization: "Basic dXNlcjpwYXNz", "Content-Type": "text/html" },
    });
    expect(req.headers).toEqual({});
    expect(validateApiRequest({ method: "GET", path: "/health", headers: { Authorization: "Bearer a b" } }).headers).toEqual({});
  });
});

describe("performApiRequest", () => {
  const ok = (status = 200, body = "{}") => ({ status, text: async () => body });

  it("calls base + path (trailing slash on base is ignored) and returns status and body", async () => {
    const fetchFn = vi.fn<FetchFn>().mockResolvedValue(ok(201, '{"data":1}'));
    const out = await performApiRequest("https://api.example.com/", { method: "POST", path: "/api/v1/macros", headers: { Authorization: "Bearer t" }, body: "{}" }, fetchFn);
    expect(out).toEqual({ status: 201, body: '{"data":1}' });
    const [url, init] = fetchFn.mock.calls[0];
    expect(url).toBe("https://api.example.com/api/v1/macros");
    expect(init).toMatchObject({ method: "POST", body: "{}", headers: { Authorization: "Bearer t" } });
    expect(init.signal).toBeInstanceOf(AbortSignal);
  });

  it("never sends a body with GET or DELETE", async () => {
    const fetchFn = vi.fn<FetchFn>().mockResolvedValue(ok());
    await performApiRequest("https://a.example", { method: "GET", path: "/health", body: "x" }, fetchFn);
    await performApiRequest("https://a.example", { method: "DELETE", path: "/api/v1/macros/1", body: "x" }, fetchFn);
    expect(fetchFn.mock.calls[0][1].body).toBeUndefined();
    expect(fetchFn.mock.calls[1][1].body).toBeUndefined();
  });

  it("turns network errors into status 0 instead of throwing", async () => {
    const fetchFn = vi.fn<FetchFn>().mockRejectedValue(new Error("getaddrinfo ENOTFOUND"));
    expect(await performApiRequest("https://a.example", { method: "GET", path: "/health" }, fetchFn)).toEqual({
      status: 0,
      body: "getaddrinfo ENOTFOUND",
    });
  });

  it("passes non-2xx statuses through unchanged", async () => {
    const fetchFn = vi.fn<FetchFn>().mockResolvedValue(ok(401, '{"error":"x"}'));
    expect((await performApiRequest("https://a.example", { method: "GET", path: "/api/v1/history" }, fetchFn)).status).toBe(401);
  });
});
