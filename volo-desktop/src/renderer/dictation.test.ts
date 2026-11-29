import { describe, expect, it, vi } from "vitest";
import {
  createDictation,
  MAX_RECORDING_MS,
  micErrorMessage,
  transcribeErrorMessage,
  type DictationDeps,
  type DictationState,
} from "./dictation";

function setup(over: Partial<DictationDeps> = {}) {
  const states: DictationState[] = [];
  const texts: string[] = [];
  const trackStop = vi.fn();
  const timers: Array<{ fn: () => void; ms: number; cleared: boolean }> = [];
  const deps: DictationDeps = {
    getUserMedia: async () => ({ getTracks: () => [{ stop: trackStop }] }),
    createRecorder: () => ({ start: vi.fn(), stop: async () => new Blob(["x"]) }),
    decode: async () => new Float32Array(16000).fill(0.1),
    transcribe: async () => ({ text: "what did I search yesterday" }),
    setTimer: (fn, ms) => {
      const t = { fn, ms, cleared: false };
      timers.push(t);
      return t;
    },
    clearTimer: (h) => {
      (h as { cleared: boolean }).cleared = true;
    },
    ...over,
  };
  const d = createDictation(deps, (s) => states.push(s), (t) => texts.push(t));
  return { d, states, texts, trackStop, timers };
}

describe("createDictation", () => {
  it("records, transcribes and returns the text", async () => {
    const { d, states, texts, trackStop } = setup();
    await d.start();
    expect(d.state().kind).toBe("recording");
    await d.stop();
    expect(texts).toEqual(["what did I search yesterday"]);
    expect(states.map((s) => s.kind)).toEqual(["recording", "working", "idle"]);
    expect(trackStop).toHaveBeenCalledTimes(1); // the microphone is released
  });

  it("toggle starts and then stops", async () => {
    const { d, texts } = setup();
    await d.toggle();
    expect(d.state().kind).toBe("recording");
    await d.toggle();
    expect(texts).toHaveLength(1);
  });

  it("ignores start while recording or transcribing", async () => {
    const getUserMedia = vi.fn(async () => ({ getTracks: () => [] }));
    const { d } = setup({ getUserMedia });
    await d.start();
    await d.start();
    expect(getUserMedia).toHaveBeenCalledTimes(1);
  });

  it("stops by itself at the maximum length", async () => {
    const { d, texts, timers } = setup();
    await d.start();
    expect(timers[0].ms).toBe(MAX_RECORDING_MS);
    timers[0].fn();
    await vi.waitFor(() => expect(texts).toHaveLength(1));
  });

  it("clears the auto-stop timer when stopped manually", async () => {
    const { d, timers } = setup();
    await d.start();
    await d.stop();
    expect(timers[0].cleared).toBe(true);
  });

  it("reports a blocked microphone and does not leave it open", async () => {
    const denied = Object.assign(new Error("denied"), { name: "NotAllowedError" });
    const { d, states } = setup({ getUserMedia: async () => Promise.reject(denied) });
    await d.start();
    expect(states.at(-1)).toMatchObject({ kind: "error", message: expect.stringContaining("blocked") });
    expect(d.state().kind).toBe("error");
  });

  it("can try again after an error", async () => {
    let calls = 0;
    const { d } = setup({
      getUserMedia: async () => {
        calls += 1;
        if (calls === 1) throw Object.assign(new Error("x"), { name: "NotFoundError" });
        return { getTracks: () => [] };
      },
    });
    await d.start();
    expect(d.state().kind).toBe("error");
    await d.start();
    expect(d.state().kind).toBe("recording");
  });

  it("says so when nothing was heard", async () => {
    const { d, texts } = setup({ transcribe: async () => ({ text: "" }) });
    await d.start();
    await d.stop();
    expect(texts).toEqual([]);
    expect(d.state()).toMatchObject({ kind: "error", message: expect.stringContaining("Didn't catch") });
  });

  it("maps a download failure to a helpful message", async () => {
    const { d } = setup({ transcribe: async () => ({ error: "fetch failed: getaddrinfo ENOTFOUND huggingface.co" }) });
    await d.start();
    await d.stop();
    expect(d.state()).toMatchObject({ kind: "error", message: expect.stringContaining("download the speech model") });
  });

  it("survives a decode failure", async () => {
    const { d, trackStop } = setup({ decode: async () => Promise.reject(new Error("bad audio")) });
    await d.start();
    await d.stop();
    expect(d.state().kind).toBe("error");
    expect(trackStop).toHaveBeenCalled();
  });

  it("shows model download progress only while working", async () => {
    const { d, states } = setup({
      transcribe: () =>
        new Promise((resolve) => {
          setTimeout(() => resolve({ text: "ok" }), 10);
        }),
    });
    d.progress("ignored: not working yet");
    expect(states).toEqual([]);
    await d.start();
    const stopping = d.stop();
    d.progress("Downloading speech model 40%");
    await stopping;
    expect(states).toContainEqual({ kind: "working", message: "Downloading speech model 40%" });
  });

  it("does not report after dispose and releases the microphone", async () => {
    const { d, states, trackStop } = setup();
    await d.start();
    d.dispose();
    const before = states.length;
    await d.stop().catch(() => undefined);
    expect(states.length).toBe(before);
    expect(trackStop).toHaveBeenCalled();
  });
});

describe("error messages", () => {
  it("explains the common microphone failures", () => {
    expect(micErrorMessage(Object.assign(new Error(), { name: "NotAllowedError" }))).toMatch(/blocked/);
    expect(micErrorMessage(Object.assign(new Error(), { name: "NotFoundError" }))).toMatch(/No microphone/);
    expect(micErrorMessage(Object.assign(new Error(), { name: "NotReadableError" }))).toMatch(/in use/);
    expect(micErrorMessage(new Error("weird"))).toMatch(/Couldn't start/);
  });
  it("separates download problems from other failures", () => {
    expect(transcribeErrorMessage("ECONNRESET")).toMatch(/download/);
    expect(transcribeErrorMessage("decode error")).toMatch(/Couldn't transcribe/);
  });
});
