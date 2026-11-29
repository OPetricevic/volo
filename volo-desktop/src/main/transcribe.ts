/**
 * Local speech-to-text for dictation in the history chat.
 *
 * The renderer records the microphone and sends 16 kHz mono samples over IPC; this module turns them into
 * text with the Whisper "tiny.en" model running on this machine (onnxruntime-node through transformers.js).
 * Audio never leaves the computer. The only network use is a one-time download of the model files (about
 * 42 MB) from Hugging Face the first time dictation is used; they are cached in the app's data folder.
 *
 * The model loader is injected so the logic here can be tested without the model.
 */

export const MODEL_ID = "Xenova/whisper-tiny.en";
export const SAMPLE_RATE = 16000;
/** Shorter clips are treated as silence; longer ones are refused (dictation is for a question, not a lecture). */
export const MIN_SECONDS = 0.3;
export const MAX_SECONDS = 60;

export type DictationProgress =
  | { phase: "downloading"; percent: number }
  | { phase: "loading" }
  | { phase: "ready" };

export type AsrPipeline = (
  samples: Float32Array,
  options?: Record<string, unknown>
) => Promise<{ text: string } | Array<{ text: string }>>;

export type LoadPipeline = (cacheDir: string, onProgress: (p: DictationProgress) => void) => Promise<AsrPipeline>;

export interface TranscriberOptions {
  cacheDir: string;
  loadPipeline?: LoadPipeline;
  onProgress?: (p: DictationProgress) => void;
}

export interface Transcriber {
  /** Text for 16 kHz mono samples. Loads (and on first use downloads) the model. Calls are queued one at a time. */
  transcribe(samples: Float32Array): Promise<string>;
  isReady(): boolean;
}

/** Whisper writes [BLANK_AUDIO], (music), *sighs* and similar for non-speech; none of that is a question. */
export function cleanTranscript(raw: string): string {
  return raw
    .replace(/\[[^\]]*\]|\([^)]*\)|\*[^*]*\*/g, " ")
    .replace(/\s+/g, " ")
    .trim();
}

export function validateSamples(samples: unknown): Float32Array {
  if (!(samples instanceof Float32Array)) throw new Error("audio must be Float32Array samples");
  if (samples.length > MAX_SECONDS * SAMPLE_RATE) {
    throw new Error(`recording is longer than ${MAX_SECONDS} seconds`);
  }
  for (let i = 0; i < samples.length; i += 997) {
    if (!Number.isFinite(samples[i])) throw new Error("audio contains invalid samples");
  }
  return samples;
}

export function createTranscriber(opts: TranscriberOptions): Transcriber {
  const loadPipeline = opts.loadPipeline ?? loadWhisper;
  const emit = opts.onProgress ?? (() => {});
  let pipe: Promise<AsrPipeline> | null = null;
  let ready = false;
  let queue: Promise<unknown> = Promise.resolve();

  function getPipeline(): Promise<AsrPipeline> {
    pipe ??= loadPipeline(opts.cacheDir, emit).then(
      (p) => {
        ready = true;
        emit({ phase: "ready" });
        return p;
      },
      (err) => {
        pipe = null; // a failed download or load can be retried by pressing the mic again
        throw err;
      }
    );
    return pipe;
  }

  async function run(samples: Float32Array): Promise<string> {
    validateSamples(samples);
    if (samples.length < MIN_SECONDS * SAMPLE_RATE) return "";
    const asr = await getPipeline();
    const out = await asr(samples, { chunk_length_s: 30 });
    const text = Array.isArray(out) ? out.map((o) => o.text).join(" ") : out.text;
    return cleanTranscript(text);
  }

  return {
    transcribe(samples) {
      const result = queue.then(() => run(samples));
      queue = result.catch(() => undefined); // one failed call must not wedge the queue
      return result;
    },
    isReady: () => ready,
  };
}

/** The real loader: Whisper tiny.en (8-bit) through transformers.js, files cached under cacheDir. */
export const loadWhisper: LoadPipeline = async (cacheDir, onProgress) => {
  const { pipeline, env } = await import("@huggingface/transformers");
  env.cacheDir = cacheDir;
  env.allowLocalModels = false;

  onProgress({ phase: "loading" }); // replaced by download progress when the files are not cached yet
  const files = new Map<string, { loaded: number; total: number }>();
  const asr = await pipeline("automatic-speech-recognition", MODEL_ID, {
    dtype: "q8",
    progress_callback: (p: { status: string; file?: string; loaded?: number; total?: number }) => {
      if (p.status === "progress" && p.file && p.total) {
        files.set(p.file, { loaded: p.loaded ?? 0, total: p.total });
        let loaded = 0;
        let total = 0;
        for (const f of files.values()) {
          loaded += f.loaded;
          total += f.total;
        }
        onProgress({ phase: "downloading", percent: total ? Math.min(99, Math.round((loaded / total) * 100)) : 0 });
      }
    },
  });
  return asr as unknown as AsrPipeline;
};
