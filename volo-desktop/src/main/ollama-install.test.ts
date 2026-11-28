import { describe, it, expect, vi, beforeEach, afterEach } from "vitest";

vi.mock("electron", () => ({ app: { getPath: () => "C:\Users\test" } }));

import { OllamaManager } from "./ollama";

describe("OllamaManager.install", () => {
  const realPlatform = process.platform;

  beforeEach(() => {
    process.env.LOCALAPPDATA = "Z:\does-not-exist";
  });

  afterEach(() => {
    Object.defineProperty(process, "platform", { value: realPlatform });
    vi.unstubAllGlobals();
  });

  it("refuses on non-Windows platforms", async () => {
    Object.defineProperty(process, "platform", { value: "linux" });
    const result = await new OllamaManager().install();
    expect(result.success).toBe(false);
    expect(result.error).toMatch(/Windows/);
  });

  it("reports a failed download", async () => {
    Object.defineProperty(process, "platform", { value: "win32" });
    vi.stubGlobal("fetch", vi.fn().mockResolvedValue({ ok: false, status: 503, body: null }));
    const result = await new OllamaManager().install();
    expect(result).toEqual({ success: false, error: "Download failed (HTTP 503)" });
  });

  it("reports a network error instead of throwing", async () => {
    Object.defineProperty(process, "platform", { value: "win32" });
    vi.stubGlobal("fetch", vi.fn().mockRejectedValue(new Error("offline")));
    const result = await new OllamaManager().install();
    expect(result).toEqual({ success: false, error: "offline" });
  });
});
