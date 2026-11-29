import { contextBridge, ipcRenderer } from "electron";
import type { ApiRequest, ApiResult } from "../main/apiProxy";
import type { DictationProgress } from "../main/transcribe";

/**
 * Preload script — exposes safe IPC methods to the renderer.
 * The renderer cannot access Node.js or Electron directly.
 */
contextBridge.exposeInMainWorld("volo", {
  // Window controls
  minimize: () => ipcRenderer.send("window:minimize"),
  maximize: () => ipcRenderer.send("window:maximize"),
  close: () => ipcRenderer.send("window:close"),

  // External links
  openExternal: (url: string) => ipcRenderer.send("open-external", url),

  // Volo API (made by the main process: no CORS, restricted to the configured API)
  apiRequest: (req: ApiRequest) => ipcRenderer.invoke("api:request", req) as Promise<ApiResult>,

  // Dictation (speech-to-text runs locally in the main process)
  dictation: {
    status: () => ipcRenderer.invoke("dictation:status") as Promise<{ ready: boolean }>,
    transcribe: (samples: Float32Array) =>
      ipcRenderer.invoke("dictation:transcribe", samples) as Promise<{ text?: string; error?: string }>,
    onProgress: (callback: (p: DictationProgress) => void) => {
      const handler = (_e: unknown, p: DictationProgress) => callback(p);
      ipcRenderer.on("dictation:progress", handler);
      return () => ipcRenderer.removeListener("dictation:progress", handler);
    },
  },

  // Ollama
  getOllamaStatus: () => ipcRenderer.invoke("ollama:status") as Promise<boolean>,
  installOllama: () => ipcRenderer.invoke("ollama:install") as Promise<{ success: boolean; error?: string }>,

  // Voice activation from main process (global hotkey)
  onActivateVoice: (callback: () => void) => {
    ipcRenderer.on("activate-voice", callback);
    return () => ipcRenderer.removeListener("activate-voice", callback);
  },
});

// Type declaration for the renderer
export type VoloAPI = {
  minimize: () => void;
  maximize: () => void;
  close: () => void;
  openExternal: (url: string) => void;
  apiRequest: (req: ApiRequest) => Promise<ApiResult>;
  dictation: {
    status: () => Promise<{ ready: boolean }>;
    transcribe: (samples: Float32Array) => Promise<{ text?: string; error?: string }>;
    onProgress: (callback: (p: DictationProgress) => void) => () => void;
  };
  getOllamaStatus: () => Promise<boolean>;
  installOllama: () => Promise<{ success: boolean; error?: string }>;
  onActivateVoice: (callback: () => void) => () => void;
};
