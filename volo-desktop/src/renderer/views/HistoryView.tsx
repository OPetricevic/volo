import { useState, useEffect } from "react";
import { config } from "../config";

interface HistoryItem {
  id: string;
  transcript: string;
  parsed_action: string;
  parsed_target?: string;
  parsed_query?: string;
  confidence: number;
  executed_at: string;
}

export function HistoryView() {
  const [history, setHistory] = useState<HistoryItem[]>([]);
  const [loading, setLoading] = useState(true);
  const [filter, setFilter] = useState("");

  useEffect(() => {
    loadHistory();
  }, []);

  async function loadHistory() {
    setLoading(true);
    try {
      const response = await fetch(`${config.apiUrl}/api/v1/history?page=1&page_size=50`);
      const data = await response.json();
      setHistory(data.data?.commands || []);
    } catch {
      setHistory([]);
    }
    setLoading(false);
  }

  const filtered = history.filter((item) =>
    item.transcript.toLowerCase().includes(filter.toLowerCase())
  );

  return (
    <div className="flex-1 overflow-y-auto">
      {/* Header bar */}
      <div className="sticky top-0 z-10 bg-[var(--chat)] border-b border-[var(--border)] px-6 py-4">
        <div className="max-w-3xl">
          <h2 className="text-[15px] font-semibold text-[var(--text)]">History</h2>
          <p className="text-[12px] text-[var(--text-muted)] mt-0.5">
            Every voice command you've run
          </p>
          <div className="mt-3 relative">
            <svg
              width="13"
              height="13"
              viewBox="0 0 16 16"
              fill="currentColor"
              className="absolute left-3 top-1/2 -translate-y-1/2 text-[var(--text-faint)]"
            >
              <path d="M7 2.5a4.5 4.5 0 1 0 0 9 4.5 4.5 0 0 0 0-9zM1 7a6 6 0 1 1 10.7 3.7l3.3 3.3-1 1-3.3-3.3A6 6 0 0 1 1 7z" />
            </svg>
            <input
              type="text"
              value={filter}
              onChange={(e) => setFilter(e.target.value)}
              placeholder="Search history..."
              className="w-full pl-9 pr-3 py-2.5 bg-[var(--bg)] border border-[var(--border)] rounded-lg text-[13px] text-[var(--text)] placeholder:text-[var(--text-faint)] outline-none focus:border-[var(--accent)]/50 transition"
            />
          </div>
        </div>
      </div>

      {/* List */}
      <div className="px-6 py-5 max-w-3xl space-y-2">
        {loading ? (
          <p className="text-[13px] text-[var(--text-faint)] text-center py-8">Loading...</p>
        ) : filtered.length === 0 ? (
          <p className="text-[13px] text-[var(--text-faint)] text-center py-8">
            {filter ? "No matching commands." : "No commands yet. Say \"Hey Volo\" to get started."}
          </p>
        ) : (
          filtered.map((item) => <HistoryCard key={item.id} item={item} />)
        )}
      </div>
    </div>
  );
}

function HistoryCard({ item }: { item: HistoryItem }) {
  const time = new Date(item.executed_at).toLocaleString([], {
    month: "short",
    day: "numeric",
    hour: "2-digit",
    minute: "2-digit",
  });

  const actionColors: Record<string, string> = {
    search: "text-[var(--accent)]",
    navigate: "text-[var(--success)]",
    "open-and-search": "text-[var(--accent)]",
    "open-and-play": "text-[var(--success)]",
    "browser-control": "text-[var(--text-muted)]",
  };

  return (
    <div className="rounded-xl border border-[var(--border)] bg-[var(--input)] px-4 py-3 hover:bg-[rgba(255,255,255,0.05)] transition">
      <div className="flex items-start justify-between gap-3">
        <div className="flex-1 min-w-0">
          <p className="text-[13px] text-[var(--text)] truncate">{item.transcript}</p>
          <div className="flex items-center gap-2 mt-1">
            <span className={`text-[11px] font-medium ${actionColors[item.parsed_action] || "text-[var(--text-muted)]"}`}>
              {item.parsed_action}
            </span>
            {item.parsed_target && (
              <span className="text-[11px] text-[var(--text-faint)]">→ {item.parsed_target}</span>
            )}
          </div>
        </div>
        <span className="text-[10px] text-[var(--text-faint)] whitespace-nowrap">{time}</span>
      </div>
    </div>
  );
}
