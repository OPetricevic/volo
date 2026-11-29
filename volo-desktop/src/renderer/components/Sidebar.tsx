import { useEffect, useState } from "react";
import type { View } from "../App";
import { apiFetch } from "../api";

interface SidebarProps {
  activeView: View;
  onNavigate: (view: View) => void;
}

export function Sidebar({ activeView, onNavigate }: SidebarProps) {
  const [recent, setRecent] = useState<string[] | null>(null); // null = loading

  // Your real recent voice commands (refreshed when you switch views), not placeholder conversations.
  useEffect(() => {
    let cancelled = false;
    apiFetch("/api/v1/history?page=1&page_size=8")
      .then((res) => res.json())
      .then((body) => {
        if (!cancelled) setRecent(((body?.data?.commands ?? []) as { transcript: string }[]).map((c) => c.transcript));
      })
      .catch(() => {
        if (!cancelled) setRecent([]);
      });
    return () => {
      cancelled = true;
    };
  }, [activeView]);

  return (
    <aside className="w-[260px] bg-[var(--sidebar)] flex flex-col h-full">
      {/* Workspace header */}
      <div className="px-4 pt-4 pb-3 drag-region">
        <div className="no-drag flex items-center justify-between">
          <div className="flex items-center gap-2">
            <div className="w-5 h-5 bg-[var(--accent)] rounded flex items-center justify-center">
              <span className="text-white text-[8px] font-bold">V</span>
            </div>
            <span className="text-[13px] font-semibold text-[var(--text)]">Volo</span>
          </div>
          <div className="flex items-center gap-0.5">
            <button
              onClick={() => onNavigate("chat")}
              className="w-7 h-7 flex items-center justify-center rounded hover:bg-[var(--border)] text-[var(--text-faint)] hover:text-[var(--text-muted)] transition"
              aria-label="New chat"
            >
              <svg width="14" height="14" viewBox="0 0 16 16" fill="currentColor"><path d="M8 1.5a.75.75 0 0 1 .75.75v5h5a.75.75 0 0 1 0 1.5h-5v5a.75.75 0 0 1-1.5 0v-5h-5a.75.75 0 0 1 0-1.5h5v-5A.75.75 0 0 1 8 1.5z"/></svg>
            </button>
          </div>
        </div>
      </div>

      {/* Navigation */}
      <div className="px-2 space-y-0.5">
        <NavItem
          icon={<svg width="14" height="14" viewBox="0 0 16 16" fill="currentColor"><path d="M2.5 3A1.5 1.5 0 0 1 4 1.5h8A1.5 1.5 0 0 1 13.5 3v7A1.5 1.5 0 0 1 12 11.5H5.7L3 14V11.5h-.5A1.5 1.5 0 0 1 1 10V3.5 3zm2 0v7h1v1.5l1.7-1.5H12V3H4.5z"/></svg>}
          label="Chat"
          active={activeView === "chat"}
          onClick={() => onNavigate("chat")}
        />
        <NavItem
          icon={<svg width="14" height="14" viewBox="0 0 16 16" fill="currentColor"><path d="M8 1.5a6.5 6.5 0 1 0 0 13 6.5 6.5 0 0 0 0-13zM0 8a8 8 0 1 1 16 0A8 8 0 0 1 0 8zm8.5-3.5v3.2l2.4 1.4-.7 1.3L7.5 9V4.5h1z"/></svg>}
          label="History"
          active={activeView === "history"}
          onClick={() => onNavigate("history")}
        />
        <NavItem
          icon={<svg width="14" height="14" viewBox="0 0 16 16" fill="currentColor"><path d="M13 2L3 14h9l-1 8 10-12h-9l1-8z" transform="scale(0.58) translate(3,1)"/></svg>}
          label="Macros"
          active={activeView === "macros"}
          onClick={() => onNavigate("macros")}
        />
      </div>

      {/* Recent voice commands (real data from your history) */}
      <div className="flex-1 overflow-y-auto px-2 mt-4">
        <div className="px-2 pb-1.5">
          <span className="text-[10px] font-semibold text-[var(--text-faint)] uppercase tracking-wider">Recent commands</span>
        </div>
        {recent === null && <p className="px-3 py-1.5 text-[12px] text-[var(--text-faint)]">Loading…</p>}
        {recent?.length === 0 && (
          <p className="px-3 py-1.5 text-[12px] text-[var(--text-faint)]">Nothing yet. Voice commands you run will appear here.</p>
        )}
        {recent?.map((label, i) => (
          <ConvItem key={`${i}-${label}`} label={label} onClick={() => onNavigate("history")} />
        ))}
      </div>

      {/* Bottom — settings */}
      <div className="p-2 border-t border-[var(--border)]">
        <NavItem
          icon={<svg width="14" height="14" viewBox="0 0 16 16" fill="currentColor"><path d="M8 5.5a2.5 2.5 0 1 0 0 5 2.5 2.5 0 0 0 0-5zM4 8a4 4 0 1 1 8 0 4 4 0 0 1-8 0z"/><path d="M9.4 1.2a.75.75 0 0 0-1.4-.1L7.1 3H5.5a.75.75 0 0 0-.6.3l-1 1.4-1.8.2a.75.75 0 0 0-.6 1l.6 1.8-.9 1.6a.75.75 0 0 0 .3 1l1.6 1 .2 1.8a.75.75 0 0 0 1 .6l1.8-.6 1.6.9a.75.75 0 0 0 1-.3l1-1.6 1.8.2a.75.75 0 0 0 .6-1l-.6-1.8.9-1.6a.75.75 0 0 0-.3-1l-1.6-1-.2-1.8a.75.75 0 0 0-1-.6L9.5 3.5l-.1-2.3z"/></svg>}
          label="Settings"
          active={activeView === "settings"}
          onClick={() => onNavigate("settings")}
        />
      </div>
    </aside>
  );
}

function NavItem({ icon, label, active, onClick }: { icon: React.ReactNode; label: string; active: boolean; onClick: () => void }) {
  return (
    <button
      onClick={onClick}
      className={`w-full flex items-center gap-2.5 px-3 py-1.5 rounded-md text-[13px] font-medium transition ${
        active
          ? "bg-[var(--border)] text-[var(--text)]"
          : "text-[var(--text-muted)] hover:bg-[rgba(255,255,255,0.03)] hover:text-[var(--text)]"
      }`}
    >
      <span className={active ? "text-[var(--text)]" : "text-[var(--text-faint)]"}>{icon}</span>
      {label}
    </button>
  );
}

function ConvItem({ label, active, onClick }: { label: string; active?: boolean; onClick?: () => void }) {
  return (
    <div onClick={onClick} className={`px-3 py-1.5 rounded-md text-[12px] cursor-pointer transition truncate ${
      active
        ? "bg-[var(--border)] text-[var(--text)]"
        : "text-[var(--text-muted)] hover:bg-[rgba(255,255,255,0.03)] hover:text-[var(--text)]"
    }`}>
      {label}
    </div>
  );
}
