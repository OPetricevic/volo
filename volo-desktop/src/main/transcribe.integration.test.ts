import fs from "node:fs";
import { describe, expect, it } from "vitest";
import { createTranscriber, type DictationProgress } from "./transcribe";

/**
 * Real-model check, skipped unless you point it at a spoken clip:
 *   VOLO_WHISPER_WAV=clip.wav VOLO_WHISPER_CACHE=some/dir VOLO_WHISPER_EXPECT="search for" npx vitest run transcribe.integration
 * The clip must be 16-bit mono PCM WAV. Windows can make one:
 *   (New-Object System.Speech.Synthesis.SpeechSynthesizer).SetOutputToWaveFile(...); .Speak("...")
 * The first run downloads the model (about 42 MB) into VOLO_WHISPER_CACHE.
 */
const wav = process.env.VOLO_WHISPER_WAV;

function readWav16k(file: string): Float32Array {
  const buf = fs.readFileSync(file);
  const rate = buf.readUInt32LE(24);
  let off = 12;
  while (buf.toString("ascii", off, off + 4) !== "data") off += 8 + buf.readUInt32LE(off + 4);
  const n = buf.readUInt32LE(off + 4) / 2;
  const pcm = new Float32Array(n);
  for (let i = 0; i < n; i++) pcm[i] = buf.readInt16LE(off + 8 + i * 2) / 32768;
  const ratio = rate / 16000;
  const out = new Float32Array(Math.floor(n / ratio));
  for (let i = 0; i < out.length; i++) {
    const p = i * ratio;
    const i0 = Math.floor(p);
    out[i] = pcm[i0] * (1 - (p - i0)) + pcm[Math.min(i0 + 1, n - 1)] * (p - i0);
  }
  return out;
}

describe.skipIf(!wav)("real Whisper model", () => {
  it("transcribes a spoken clip", async () => {
    const events: DictationProgress[] = [];
    const t = createTranscriber({
      cacheDir: process.env.VOLO_WHISPER_CACHE ?? "./.whisper-cache",
      onProgress: (p) => events.push(p),
    });
    const text = await t.transcribe(readWav16k(wav!));
    console.log("transcript:", JSON.stringify(text));
    expect(text.toLowerCase()).toContain((process.env.VOLO_WHISPER_EXPECT ?? "").toLowerCase());
    expect(t.isReady()).toBe(true);
    expect(events.at(-1)).toEqual({ phase: "ready" });
  }, 300_000);
});
