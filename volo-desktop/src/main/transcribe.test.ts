import { describe, expect, it, vi } from "vitest";
import {
  cleanTranscript,
  createTranscriber,
  MAX_SECONDS,
  SAMPLE_RATE,
  validateSamples,
  type AsrPipeline,
  type DictationProgress,
} from "./transcribe";

const seconds = (n: number) => new Float32Array(Math.round(n * SAMPLE_RATE)).fill(0.1);

describe("cleanTranscript", () => {
  it("drops non-speech markers Whisper emits", () => {
    expect(cleanTranscript(" [BLANK_AUDIO]")).toBe("");
    expect(cleanTranscript(" (music) What did I watch? [noise]")).toBe("What did I watch?");
    expect(cleanTranscript("*sighs* open youtube")).toBe("open youtube");
  });
  it("collapses whitespace and trims", () => {
    expect(cleanTranscript("  what   did\n I search ")).toBe("what did I search");
  });
});

describe("validateSamples", () => {
  it("accepts Float32Array audio", () => {
    expect(validateSamples(seconds(1))).toHaveLength(SAMPLE_RATE);
  });
  it("rejects other types, over-long recordings and non-finite samples", () => {
    expect(() => validateSamples([0.1, 0.2])).toThrow(/Float32Array/);
    expect(() => validateSamples(new Float32Array((MAX_SECONDS + 1) * SAMPLE_RATE))).toThrow(/longer/);
    const bad = seconds(1);
    bad[0] = Number.NaN;
    expect(() => validateSamples(bad)).toThrow(/invalid/);
  });
});

describe("createTranscriber", () => {
  const ok = (text: string): AsrPipeline => async () => ({ text });

  it("transcribes and cleans the text", async () => {
    const t = createTranscriber({ cacheDir: "x", loadPipeline: async () => ok(" What did I search yesterday? ") });
    expect(await t.transcribe(seconds(2))).toBe("What did I search yesterday?");
  });

  it("handles a pipeline that returns chunks", async () => {
    const chunks: AsrPipeline = async () => [{ text: "what did" }, { text: "i search" }];
    const t = createTranscriber({ cacheDir: "x", loadPipeline: async () => chunks });
    expect(await t.transcribe(seconds(2))).toBe("what did i search");
  });

  it("treats very short clips as silence without loading the model", async () => {
    const load = vi.fn(async () => ok("never"));
    const t = createTranscriber({ cacheDir: "x", loadPipeline: load });
    expect(await t.transcribe(seconds(0.1))).toBe("");
    expect(load).not.toHaveBeenCalled();
    expect(t.isReady()).toBe(false);
  });

  it("loads the model once, reports progress, and is ready afterwards", async () => {
    const events: DictationProgress[] = [];
    const load = vi.fn(async (_dir: string, on: (p: DictationProgress) => void) => {
      on({ phase: "downloading", percent: 40 });
      return ok("hi there");
    });
    const t = createTranscriber({ cacheDir: "x", loadPipeline: load, onProgress: (p) => events.push(p) });
    await t.transcribe(seconds(1));
    await t.transcribe(seconds(1));
    expect(load).toHaveBeenCalledTimes(1);
    expect(t.isReady()).toBe(true);
    expect(events).toEqual([{ phase: "downloading", percent: 40 }, { phase: "ready" }]);
  });

  it("passes the cache directory to the loader", async () => {
    const load = vi.fn(async () => ok("hi"));
    await createTranscriber({ cacheDir: "C:/data/models", loadPipeline: load }).transcribe(seconds(1));
    expect(load).toHaveBeenCalledWith("C:/data/models", expect.any(Function));
  });

  it("retries the load after a failure (for example no network on first use)", async () => {
    let attempts = 0;
    const load = vi.fn(async () => {
      attempts += 1;
      if (attempts === 1) throw new Error("download failed");
      return ok("second try");
    });
    const t = createTranscriber({ cacheDir: "x", loadPipeline: load });
    await expect(t.transcribe(seconds(1))).rejects.toThrow("download failed");
    expect(t.isReady()).toBe(false);
    expect(await t.transcribe(seconds(1))).toBe("second try");
    expect(load).toHaveBeenCalledTimes(2);
  });

  it("runs overlapping requests one at a time, in order", async () => {
    const order: string[] = [];
    let active = 0;
    let maxActive = 0;
    const slow: AsrPipeline = async (samples) => {
      active += 1;
      maxActive = Math.max(maxActive, active);
      await new Promise((r) => setTimeout(r, 5));
      order.push(String(samples[0]));
      active -= 1;
      return { text: String(samples[0]) };
    };
    const t = createTranscriber({ cacheDir: "x", loadPipeline: async () => slow });
    const a = seconds(1).fill(1);
    const b = seconds(1).fill(2);
    const results = await Promise.all([t.transcribe(a), t.transcribe(b)]);
    expect(results).toEqual(["1", "2"]);
    expect(order).toEqual(["1", "2"]);
    expect(maxActive).toBe(1);
  });

  it("keeps working after one transcription fails", async () => {
    let n = 0;
    const flaky: AsrPipeline = async () => {
      n += 1;
      if (n === 1) throw new Error("decode error");
      return { text: "fine" };
    };
    const t = createTranscriber({ cacheDir: "x", loadPipeline: async () => flaky });
    await expect(t.transcribe(seconds(1))).rejects.toThrow("decode error");
    expect(await t.transcribe(seconds(1))).toBe("fine");
  });
});
