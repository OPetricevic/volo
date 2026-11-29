/**
 * Dictation for the history chat: record the microphone, hand 16 kHz samples to the main process (which
 * transcribes them locally with Whisper), and give the text back to the caller.
 *
 * The browser pieces (microphone, recorder, audio decoding, the IPC call) are injected so the state machine
 * can be tested without a microphone; browserDeps() builds the real ones.
 */

export type DictationState =
  | { kind: "idle" }
  | { kind: "recording" }
  | { kind: "working"; message: string }
  | { kind: "error"; message: string };

export interface TrackLike {
  stop(): void;
}
export interface StreamLike {
  getTracks(): TrackLike[];
}
export interface RecorderLike {
  start(): void;
  /** Stops recording and resolves with everything recorded. */
  stop(): Promise<Blob>;
}

export interface DictationDeps {
  getUserMedia(): Promise<StreamLike>;
  createRecorder(stream: StreamLike): RecorderLike;
  /** Decode a recording to 16 kHz mono samples. */
  decode(blob: Blob): Promise<Float32Array>;
  transcribe(samples: Float32Array): Promise<{ text?: string; error?: string }>;
  setTimer(fn: () => void, ms: number): unknown;
  clearTimer(handle: unknown): void;
}

/** Recording stops by itself shortly before the main process would refuse it as too long (60 s). */
export const MAX_RECORDING_MS = 55_000;

export function micErrorMessage(err: unknown): string {
  const name = err instanceof Error ? err.name : "";
  if (name === "NotAllowedError" || name === "SecurityError") {
    return "Microphone access is blocked. Allow it in Windows Settings, Privacy and security, Microphone.";
  }
  if (name === "NotFoundError" || name === "OverconstrainedError") {
    return "No microphone found. Plug one in and try again.";
  }
  if (name === "NotReadableError") {
    return "The microphone is in use by another app.";
  }
  return "Couldn't start the microphone.";
}

export function transcribeErrorMessage(error: string): string {
  if (/network|fetch|download|ENOTFOUND|ECONN|offline|getaddrinfo/i.test(error)) {
    return "Couldn't download the speech model (it is needed once). Check your connection and try again.";
  }
  return "Couldn't transcribe that. Try again.";
}

export interface Dictation {
  start(): Promise<void>;
  stop(): Promise<void>;
  toggle(): Promise<void>;
  /** Download progress for the first-use model download, from the main process. */
  progress(message: string): void;
  dispose(): void;
  state(): DictationState;
}

export function createDictation(
  deps: DictationDeps,
  onState: (s: DictationState) => void,
  onText: (text: string) => void
): Dictation {
  let state: DictationState = { kind: "idle" };
  let stream: StreamLike | null = null;
  let recorder: RecorderLike | null = null;
  let timer: unknown = null;
  let disposed = false;

  function set(next: DictationState) {
    state = next;
    if (!disposed) onState(next);
  }

  function release() {
    if (timer !== null) deps.clearTimer(timer);
    timer = null;
    stream?.getTracks().forEach((t) => t.stop());
    stream = null;
    recorder = null;
  }

  async function start() {
    if (state.kind === "recording" || state.kind === "working") return;
    try {
      stream = await deps.getUserMedia();
      recorder = deps.createRecorder(stream);
      recorder.start();
    } catch (err) {
      release();
      set({ kind: "error", message: micErrorMessage(err) });
      return;
    }
    if (disposed) {
      release();
      return;
    }
    set({ kind: "recording" });
    timer = deps.setTimer(() => void stop(), MAX_RECORDING_MS);
  }

  async function stop() {
    if (state.kind !== "recording" || !recorder) return;
    const rec = recorder;
    set({ kind: "working", message: "Transcribing…" });
    try {
      const blob = await rec.stop();
      release();
      const samples = await deps.decode(blob);
      const res = await deps.transcribe(samples);
      if (disposed) return;
      if (res.error) {
        set({ kind: "error", message: transcribeErrorMessage(res.error) });
      } else if (!res.text) {
        set({ kind: "error", message: "Didn't catch that. Try again." });
      } else {
        set({ kind: "idle" });
        onText(res.text);
      }
    } catch (err) {
      release();
      set({ kind: "error", message: transcribeErrorMessage(err instanceof Error ? err.message : "") });
    }
  }

  return {
    start,
    stop,
    toggle: () => (state.kind === "recording" ? stop() : start()),
    progress(message) {
      if (state.kind === "working") set({ kind: "working", message });
    },
    dispose() {
      disposed = true;
      release();
    },
    state: () => state,
  };
}

// ─── Browser implementation ──────────────────────────────────────────────

export function browserDeps(): DictationDeps {
  return {
    getUserMedia: () =>
      navigator.mediaDevices.getUserMedia({
        audio: { echoCancellation: true, noiseSuppression: true, channelCount: 1 },
      }),
    createRecorder(stream) {
      const media = stream as MediaStream;
      const mimeType = ["audio/webm;codecs=opus", "audio/webm"].find((m) => MediaRecorder.isTypeSupported(m));
      const rec = new MediaRecorder(media, mimeType ? { mimeType } : undefined);
      const chunks: Blob[] = [];
      rec.ondataavailable = (e) => {
        if (e.data.size > 0) chunks.push(e.data);
      };
      return {
        start: () => rec.start(),
        stop: () =>
          new Promise<Blob>((resolve, reject) => {
            rec.onstop = () => resolve(new Blob(chunks, { type: rec.mimeType }));
            rec.onerror = () => reject(new Error("recording failed"));
            rec.stop();
          }),
      };
    },
    async decode(blob) {
      const ctx = new AudioContext({ sampleRate: 16000 });
      try {
        const audio = await ctx.decodeAudioData(await blob.arrayBuffer());
        if (audio.numberOfChannels === 1) return audio.getChannelData(0).slice();
        // Mix down to mono
        const out = new Float32Array(audio.length);
        for (let c = 0; c < audio.numberOfChannels; c++) {
          const data = audio.getChannelData(c);
          for (let i = 0; i < out.length; i++) out[i] += data[i] / audio.numberOfChannels;
        }
        return out;
      } finally {
        void ctx.close();
      }
    },
    transcribe: (samples) => window.volo.dictation.transcribe(samples),
    setTimer: (fn, ms) => setTimeout(fn, ms),
    clearTimer: (h) => clearTimeout(h as ReturnType<typeof setTimeout>),
  };
}
