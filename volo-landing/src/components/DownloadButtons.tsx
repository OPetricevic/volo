import { useState } from "react";
import { LINKS, VERSION } from "../config";
import { WingetModal } from "./WingetModal";

const btnPrimary =
  "w-full sm:w-auto inline-flex items-center justify-center gap-2.5 px-7 py-3.5 bg-white text-[#060609] font-semibold rounded-full hover:shadow-[0_0_30px_rgba(255,255,255,0.15)] transition-all text-center text-[15px]";
const btnSecondary =
  "w-full sm:w-auto inline-flex items-center justify-center gap-2.5 px-7 py-3.5 glass-card text-white/90 font-medium rounded-full hover:text-white hover:border-white/[0.15] transition-all text-center text-[15px]";

/**
 * The two install buttons plus the version line, used in the hero and at the bottom of the page.
 * Both buttons start the download directly (Chrome only allows one-click install from the Web Store,
 * so until Volo is listed there the extension is downloaded as a zip).
 */
export function DownloadButtons() {
  const [wingetOpen, setWingetOpen] = useState(false);

  return (
    <>
      <div className="flex flex-col sm:flex-row items-center justify-center gap-3 sm:gap-4">
        <a href={LINKS.extensionZip} className={btnPrimary} rel="noopener">
          <svg width="16" height="16" viewBox="0 0 16 16" fill="none" aria-hidden="true">
            <circle cx="8" cy="8" r="7" stroke="currentColor" strokeWidth="1.2" />
            <circle cx="8" cy="8" r="3" fill="currentColor" opacity="0.9" />
            <path d="M8 1a7 7 0 0 1 4.95 2.05L8 8" stroke="currentColor" strokeWidth="1.2" fill="none" />
          </svg>
          Add to Browser
        </a>
        <a href={LINKS.windowsInstaller} className={btnSecondary} rel="noopener">
          <svg width="16" height="16" viewBox="0 0 16 16" fill="currentColor" aria-hidden="true">
            <path d="M0 2.3l6.5-.9v6.3H0V2.3zm7.3-1L15.8.1v7.6H7.3V1.3zM15.8 8.4V16l-8.5-1.2V8.4h8.5zM6.5 14.7L0 13.8V8.4h6.5v6.3z" />
          </svg>
          Download for Windows
        </a>
      </div>

      <p className="mt-5 text-xs text-white/60">
        v{VERSION} · Windows 10+ · Chrome, Edge &amp; Opera ·{" "}
        <button
          type="button"
          onClick={() => setWingetOpen(true)}
          className="underline decoration-white/20 underline-offset-2 hover:text-white/70 hover:decoration-white/50 transition"
        >
          Install via WinGet
        </button>
      </p>

      <WingetModal open={wingetOpen} onClose={() => setWingetOpen(false)} />
    </>
  );
}
