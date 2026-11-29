import { useEffect, useRef, useState } from "react";
import { createPortal } from "react-dom";
import { WINGET_AVAILABLE, WINGET_COMMAND } from "../config";

/** "Install via WinGet": a small dialog with a copyable command, like Raycast's. */
export function WingetModal({ open, onClose }: { open: boolean; onClose: () => void }) {
  const [copied, setCopied] = useState(false);
  const closeRef = useRef<HTMLButtonElement>(null);

  useEffect(() => {
    if (!open) return;
    setCopied(false);
    closeRef.current?.focus();
    const onKey = (e: KeyboardEvent) => e.key === "Escape" && onClose();
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [open, onClose]);

  if (!open) return null;

  async function copy() {
    try {
      await navigator.clipboard.writeText(WINGET_COMMAND);
      setCopied(true);
      setTimeout(() => setCopied(false), 1800);
    } catch {
      /* clipboard blocked: the command is selectable text */
    }
  }

  // Portal to <body>: animated (transformed) ancestors would otherwise clip position:fixed to themselves.
  return createPortal(
    <div
      className="fixed inset-0 z-[100] flex items-center justify-center px-4 bg-black/60 backdrop-blur-sm"
      onClick={onClose}
      role="presentation"
    >
      <div
        role="dialog"
        aria-modal="true"
        aria-labelledby="winget-title"
        className="w-full max-w-md rounded-2xl p-6 text-left"
        style={{ background: "rgba(14,14,20,0.96)", border: "0.8px solid rgba(255,255,255,0.1)", boxShadow: "0 24px 80px -12px rgba(0,0,0,0.7)" }}
        onClick={(e) => e.stopPropagation()}
      >
        <h3 id="winget-title" className="text-lg font-semibold text-white">Install via WinGet</h3>

        {WINGET_AVAILABLE ? (
          <p className="mt-2 text-sm text-white/55">Prefer the terminal? Paste this into PowerShell or Command Prompt:</p>
        ) : (
          <p className="mt-2 text-sm text-white/55">
            <span className="inline-block mr-2 px-2 py-0.5 rounded-md text-[11px] font-medium text-amber-300/90 bg-amber-300/10 border border-amber-300/20 align-middle">
              Coming soon
            </span>
            Volo isn't in the WinGet catalog yet. Once the first public release is out, this is the command:
          </p>
        )}

        <div className="mt-4 flex items-center gap-2 rounded-xl px-4 py-3 font-mono text-[13px] text-white/90 bg-white/[0.04] border border-white/[0.08]">
          <span className="select-all flex-1 truncate">{WINGET_COMMAND}</span>
        </div>

        <div className="mt-5 flex justify-end gap-2">
          <button
            ref={closeRef}
            onClick={onClose}
            className="px-4 py-2 rounded-lg text-[13px] font-medium text-white/70 hover:text-white bg-white/[0.05] border border-white/[0.08] transition"
          >
            Close
          </button>
          <button
            onClick={copy}
            disabled={!WINGET_AVAILABLE}
            className="px-4 py-2 rounded-lg text-[13px] font-semibold text-[#060609] bg-white transition disabled:opacity-35 disabled:cursor-not-allowed"
          >
            {copied ? "Copied" : "Copy"}
          </button>
        </div>
      </div>
    </div>,
    document.body,
  );
}
