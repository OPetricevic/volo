import { useState, useEffect } from "react";
import { config } from "../config";

type MicMode = "always" | "once" | "off";

export function SettingsView() {
  const [micMode, setMicMode] = useState<MicMode>("always");
  const [ollamaStatus, setOllamaStatus] = useState<"checking" | "running" | "stopped" | "not-installed">("checking");
  const [apiStatus, setApiStatus] = useState<"checking" | "connected" | "offline">("checking");

  useEffect(() => {
    checkStatuses();
  }, []);

  async function checkStatuses() {
    // Check API
    try {
      const res = await fetch(`${config.apiUrl}/health`);
      setApiStatus(res.ok ? "connected" : "offline");
    } catch {
      setApiStatus("offline");
    }

    // Check Ollama
    try {
      const running = await window.volo.getOllamaStatus();
      setOllamaStatus(running ? "running" : "stopped");
    } catch {
      setOllamaStatus("not-installed");
    }
  }

  return (
    <div className="flex-1 overflow-y-auto">
      {/* Header bar */}
      <div className="sticky top-0 z-10 bg-[var(--chat)] border-b border-[var(--border)] px-6 py-4">
        <div className="max-w-3xl">
          <h2 className="text-[15px] font-semibold text-[var(--text)]">Settings</h2>
          <p className="text-[12px] text-[var(--text-muted)] mt-0.5">
            Microphone, connections and your account
          </p>
        </div>
      </div>

      <div className="px-6 py-5 max-w-3xl space-y-6">
        {/* Microphone */}
        <SettingsSection title="Microphone">
          <div className="space-y-2">
            <RadioOption
              label="Always Listen"
              description="Continuously listens for 'Hey Volo'"
              checked={micMode === "always"}
              onChange={() => setMicMode("always")}
            />
            <RadioOption
              label="Click to Talk"
              description="Activate with Ctrl+Shift+V or click the mic button"
              checked={micMode === "once"}
              onChange={() => setMicMode("once")}
            />
            <RadioOption
              label="Off"
              description="Voice disabled — text input only"
              checked={micMode === "off"}
              onChange={() => setMicMode("off")}
            />
          </div>
        </SettingsSection>

        {/* Connection Status */}
        <SettingsSection title="Connections">
          <div className="rounded-xl border border-[var(--border)] bg-[var(--input)] p-4 space-y-3">
            <StatusRow
              label="Volo API"
              status={apiStatus === "connected" ? "online" : apiStatus === "checking" ? "checking" : "offline"}
            />
            <StatusRow
              label="Volo AI (Ollama)"
              status={ollamaStatus === "running" ? "online" : ollamaStatus === "checking" ? "checking" : "offline"}
            />
            {ollamaStatus === "not-installed" && (
              <p className="text-[11px] text-[var(--text-faint)] pl-5">
                Volo AI is not installed. Reinstall Volo with the AI option enabled, or install Ollama manually.
              </p>
            )}
          </div>
        </SettingsSection>

        {/* Account */}
        <SettingsSection title="Account">
          <div className="rounded-xl border border-[var(--border)] bg-[var(--input)] p-4">
            <div className="flex items-center gap-3">
              <div className="w-9 h-9 rounded-full bg-[var(--accent)]/10 border border-[var(--accent)]/20 flex items-center justify-center">
                <span className="text-[13px] font-medium text-[var(--accent)]">U</span>
              </div>
              <div>
                <p className="text-[13px] font-medium text-[var(--text)]">Anonymous User</p>
                <p className="text-[11px] text-[var(--text-muted)]">Sign in to sync across devices</p>
              </div>
            </div>
            <div className="mt-4 flex gap-2">
              <button className="px-4 py-2 text-[12px] font-medium bg-[var(--accent)] text-white rounded-lg hover:bg-[var(--accent-hover)] transition">
                Sign in with Google
              </button>
              <button className="px-4 py-2 text-[12px] font-medium border border-[var(--border)] text-[var(--text-muted)] rounded-lg hover:text-[var(--text)] hover:bg-[rgba(255,255,255,0.03)] transition">
                Create Account
              </button>
            </div>
          </div>
        </SettingsSection>

        {/* About */}
        <SettingsSection title="About">
          <div className="rounded-xl border border-[var(--border)] bg-[var(--input)] p-4 text-[12px] text-[var(--text-muted)] space-y-1">
            <p className="text-[var(--text)]">Volo Desktop v0.1.0</p>
            <p>Voice-first browser assistant</p>
          </div>
        </SettingsSection>
      </div>
    </div>
  );
}

function SettingsSection({ title, children }: { title: string; children: React.ReactNode }) {
  return (
    <section>
      <h3 className="text-[10px] font-semibold uppercase tracking-wider text-[var(--text-faint)] mb-2.5 px-1">{title}</h3>
      {children}
    </section>
  );
}

function RadioOption({
  label,
  description,
  checked,
  onChange,
}: {
  label: string;
  description: string;
  checked: boolean;
  onChange: () => void;
}) {
  return (
    <label
      className={`flex items-start gap-3 p-3.5 rounded-xl border cursor-pointer transition ${
        checked
          ? "border-[var(--accent)]/40 bg-[var(--accent)]/5"
          : "border-[var(--border)] bg-[var(--input)] hover:bg-[rgba(255,255,255,0.05)]"
      }`}
    >
      <input type="radio" checked={checked} onChange={onChange} className="mt-0.5 accent-[var(--accent)]" />
      <div>
        <div className="text-[13px] font-medium text-[var(--text)]">{label}</div>
        <div className="text-[11px] text-[var(--text-muted)] mt-0.5">{description}</div>
      </div>
    </label>
  );
}

function StatusRow({ label, status }: { label: string; status: "online" | "offline" | "checking" }) {
  const colors = {
    online: "bg-[var(--success)]",
    offline: "bg-[var(--danger)]",
    checking: "bg-[var(--warning)] animate-pulse",
  };
  const labels = {
    online: "Connected",
    offline: "Offline",
    checking: "Checking...",
  };

  return (
    <div className="flex items-center gap-3">
      <div className={`w-2 h-2 rounded-full ${colors[status]}`} />
      <span className="text-[13px] text-[var(--text)]">{label}</span>
      <span className="text-[11px] text-[var(--text-muted)] ml-auto">{labels[status]}</span>
    </div>
  );
}
