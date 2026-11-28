/**
 * Volo Content Script
 * Runs on every page. Handles voice recognition via Web Speech API.
 *
 * NOTE: This file is built as a content script (classic script, no ES imports).
 * All dependencies are inlined here to avoid chunk splitting issues.
 */

// === Inlined types ===
type MicMode = "always" | "once" | "off";
type VoiceState = "idle" | "listening" | "processing" | "wake-word-detected" | "error";

// === Inlined wake word detection ===
const WAKE_WORD = "hey volo";

function containsWakeWord(transcript: string): boolean {
  return transcript.toLowerCase().trim().includes(WAKE_WORD);
}

function extractAfterWakeWord(transcript: string): string | null {
  const lower = transcript.toLowerCase().trim();
  const idx = lower.indexOf(WAKE_WORD);
  if (idx === -1) return null;
  const after = lower.slice(idx + WAKE_WORD.length).trim();
  return after.length > 0 ? after : "";
}

// === Inlined storage ===
async function getMicMode(): Promise<MicMode> {
  const result = await chrome.storage.local.get("volo_mic_mode");
  return (result["volo_mic_mode"] as MicMode) || "always";
}

// === State ===
let recognition: SpeechRecognition | null = null;
let voiceState: VoiceState = "idle";
let micMode: MicMode = "always";
let wakeWordDetected = false;
let commandBuffer = "";
let silenceTimer: ReturnType<typeof setTimeout> | null = null;
let statusBadge: HTMLElement | null = null;

// === Init ===
async function init() {
  micMode = await getMicMode();
  updateStatusBadge();

  if (micMode === "always") {
    startListening();
  }

  chrome.runtime.onMessage.addListener((message: { type: string; mode?: MicMode; command?: { action: string; query?: string } }) => {
    switch (message.type) {
      case "SET_MIC_MODE":
        micMode = message.mode!;
        updateStatusBadge();
        if (micMode === "off") {
          stopListening();
        } else if (micMode === "always") {
          startListening();
        }
        break;
      case "ACTIVATE_LISTENING":
        startListening();
        break;
      case "EXECUTE_COMMAND":
        if (message.command) {
          executeLocalCommand(message.command);
        }
        break;
    }
  });
}

function startListening() {
  if (recognition) return;

  const SpeechRecognitionCtor = window.SpeechRecognition || window.webkitSpeechRecognition;

  if (!SpeechRecognitionCtor) {
    console.warn("[Volo] Web Speech API not supported in this browser.");
    setState("error");
    return;
  }

  recognition = new SpeechRecognitionCtor();
  recognition.continuous = true;
  recognition.interimResults = true;
  recognition.lang = "en-US";

  recognition.onstart = () => {
    setState("listening");
    console.log("[Volo] Listening...");
  };

  recognition.onresult = (event: SpeechRecognitionEvent) => {
    const lastResult = event.results[event.results.length - 1];
    const transcript = lastResult[0].transcript;
    const isFinal = lastResult.isFinal;

    if (!wakeWordDetected) {
      if (containsWakeWord(transcript)) {
        wakeWordDetected = true;
        commandBuffer = extractAfterWakeWord(transcript) || "";
        setState("wake-word-detected");
        showOverlay();

        if (isFinal && commandBuffer.length > 0) {
          processCommand(commandBuffer);
        } else {
          resetSilenceTimer();
        }
      }
    } else {
      const afterWake = extractAfterWakeWord(transcript);
      commandBuffer = afterWake || transcript;

      if (isFinal) {
        processCommand(commandBuffer);
      } else {
        resetSilenceTimer();
      }
    }
  };

  recognition.onerror = (event: SpeechRecognitionErrorEvent) => {
    console.warn("[Volo] Speech error:", event.error);
    if (event.error === "not-allowed") {
      setState("error");
    } else {
      setState("idle");
    }
  };

  recognition.onend = () => {
    if (micMode === "always" && voiceState !== "processing" && voiceState !== "error") {
      wakeWordDetected = false;
      commandBuffer = "";
      setTimeout(() => {
        if (micMode === "always") {
          recognition = null;
          startListening();
        }
      }, 300);
    } else {
      if (voiceState !== "error") {
        setState("idle");
      }
      recognition = null;
    }
  };

  try {
    recognition.start();
  } catch (e) {
    console.warn("[Volo] Failed to start recognition:", e);
    recognition = null;
  }
}

function stopListening() {
  if (recognition) {
    recognition.abort();
    recognition = null;
  }
  wakeWordDetected = false;
  commandBuffer = "";
  setState("idle");
  hideOverlay();
}

function processCommand(command: string) {
  if (!command.trim()) {
    wakeWordDetected = false;
    commandBuffer = "";
    hideOverlay();
    return;
  }

  setState("processing");
  console.log("[Volo] Command:", command);

  chrome.runtime.sendMessage({
    type: "COMMAND_DETECTED",
    transcript: command.trim(),
  });

  wakeWordDetected = false;
  commandBuffer = "";
  clearSilenceTimer();
  hideOverlay();

  setTimeout(() => {
    if (micMode === "always") {
      setState("listening");
    } else {
      setState("idle");
    }
  }, 500);
}

function resetSilenceTimer() {
  clearSilenceTimer();
  silenceTimer = setTimeout(() => {
    if (wakeWordDetected && commandBuffer.trim()) {
      processCommand(commandBuffer);
    }
  }, 2000);
}

function clearSilenceTimer() {
  if (silenceTimer) {
    clearTimeout(silenceTimer);
    silenceTimer = null;
  }
}

function setState(state: VoiceState) {
  voiceState = state;
  updateStatusBadge();
  chrome.runtime.sendMessage({
    type: "VOICE_STATE_CHANGED",
    state,
  }).catch(() => {});
}

function executeLocalCommand(command: { action: string; query?: string }) {
  if (command.query === "scroll-down") {
    window.scrollBy({ top: 400, behavior: "smooth" });
  } else if (command.query === "scroll-up") {
    window.scrollBy({ top: -400, behavior: "smooth" });
  }
}

// === Overlay UI ===
let overlay: HTMLElement | null = null;

function showOverlay() {
  if (overlay) return;

  overlay = document.createElement("div");
  overlay.id = "volo-overlay";
  overlay.innerHTML = `
    <div style="
      position: fixed;
      top: 20px;
      right: 20px;
      z-index: 2147483647;
      background: #0a0a0c;
      border: 1px solid rgba(14, 165, 233, 0.3);
      border-radius: 10px;
      padding: 10px 18px;
      display: flex;
      align-items: center;
      gap: 10px;
      box-shadow: 0 4px 20px rgba(0, 0, 0, 0.5), 0 0 0 1px rgba(255, 255, 255, 0.04);
      font-family: 'Inter', -apple-system, system-ui, sans-serif;
      animation: volo-fade-in 0.2s ease;
    ">
      <div style="
        width: 8px;
        height: 8px;
        background: #22c55e;
        border-radius: 50%;
        animation: volo-pulse 1.2s infinite;
      "></div>
      <span style="color: #d0d6e0; font-size: 12px; font-weight: 500;">Listening...</span>
    </div>
    <style>
      @keyframes volo-pulse {
        0%, 100% { opacity: 1; transform: scale(1); }
        50% { opacity: 0.5; transform: scale(1.3); }
      }
      @keyframes volo-fade-in {
        from { opacity: 0; transform: translateY(-8px); }
        to { opacity: 1; transform: translateY(0); }
      }
    </style>
  `;
  document.body.appendChild(overlay);
}

function hideOverlay() {
  if (overlay) {
    overlay.remove();
    overlay = null;
  }
}

function updateStatusBadge() {
  if (micMode === "off") {
    if (statusBadge) {
      statusBadge.remove();
      statusBadge = null;
    }
    return;
  }

  if (!document.body) {
    window.addEventListener("DOMContentLoaded", updateStatusBadge, { once: true });
    return;
  }

  if (!statusBadge) {
    statusBadge = document.createElement("div");
    statusBadge.id = "volo-status-badge";
    statusBadge.style.position = "fixed";
    statusBadge.style.right = "16px";
    statusBadge.style.bottom = "16px";
    statusBadge.style.zIndex = "2147483646";
    statusBadge.style.display = "flex";
    statusBadge.style.alignItems = "center";
    statusBadge.style.gap = "8px";
    statusBadge.style.padding = "8px 12px";
    statusBadge.style.borderRadius = "999px";
    statusBadge.style.background = "rgba(10, 10, 12, 0.88)";
    statusBadge.style.backdropFilter = "blur(10px)";
    statusBadge.style.boxShadow = "0 10px 30px rgba(0, 0, 0, 0.25)";
    statusBadge.style.border = "1px solid rgba(255, 255, 255, 0.1)";
    statusBadge.style.fontFamily = "'Inter', -apple-system, BlinkMacSystemFont, 'Segoe UI', sans-serif";
    statusBadge.style.pointerEvents = "none";
    statusBadge.innerHTML = `
      <div id="volo-status-dot" style="width:8px;height:8px;border-radius:999px;"></div>
      <span id="volo-status-text" style="color:#e5e7eb;font-size:12px;font-weight:500;"></span>
    `;
    document.body.appendChild(statusBadge);
  }

  const dot = statusBadge.querySelector("#volo-status-dot") as HTMLElement | null;
  const text = statusBadge.querySelector("#volo-status-text") as HTMLElement | null;
  if (!dot || !text) return;

  const status = getStatusBadgeState();
  dot.style.background = status.color;
  dot.style.boxShadow = `0 0 0 4px ${status.glow}`;
  dot.style.animation = status.pulse ? "volo-status-pulse 1.4s infinite" : "none";
  text.textContent = status.text;

  if (!document.getElementById("volo-status-badge-style")) {
    const style = document.createElement("style");
    style.id = "volo-status-badge-style";
    style.textContent = `
      @keyframes volo-status-pulse {
        0%, 100% { transform: scale(1); opacity: 1; }
        50% { transform: scale(1.25); opacity: 0.7; }
      }
    `;
    document.head.appendChild(style);
  }
}

function getStatusBadgeState(): { text: string; color: string; glow: string; pulse: boolean } {
  if (voiceState === "processing") {
    return {
      text: "Volo processing...",
      color: "#f59e0b",
      glow: "rgba(245, 158, 11, 0.22)",
      pulse: false,
    };
  }

  if (voiceState === "wake-word-detected") {
    return {
      text: 'Volo heard "Hey Volo"',
      color: "#38bdf8",
      glow: "rgba(56, 189, 248, 0.25)",
      pulse: true,
    };
  }

  if (voiceState === "error") {
    return {
      text: "Volo needs microphone permission",
      color: "#ef4444",
      glow: "rgba(239, 68, 68, 0.22)",
      pulse: false,
    };
  }

  if (micMode === "once") {
    return {
      text: "Volo ready - press Ctrl+Shift+V",
      color: "#38bdf8",
      glow: "rgba(56, 189, 248, 0.25)",
      pulse: false,
    };
  }

  return {
    text: 'Volo ready - say "Hey Volo"',
    color: "#22c55e",
    glow: "rgba(34, 197, 94, 0.22)",
    pulse: voiceState === "listening",
  };
}

// Start
init();
