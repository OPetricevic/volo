import voloLogo from "../assets/logo_transparent_white.png";
import { LINKS } from "../config";

const linkCls = "text-sm text-white/35 hover:text-white/75 transition-colors";

export function Footer() {
  return (
    <footer className="border-t border-white/[0.06] py-12 md:py-16">
      <div className="max-w-6xl mx-auto px-4 sm:px-6">
        <div className="flex flex-col md:flex-row justify-between gap-10">
          <div className="max-w-xs">
            <a href="#" className="inline-flex items-center gap-2.5">
              <img src={voloLogo} alt="Volo" className="w-7 h-7 object-contain drop-shadow-[0_0_10px_rgba(255,255,255,0.18)]" />
              <span className="text-sm font-semibold text-white/85">Volo</span>
            </a>
            <p className="mt-3 text-xs leading-relaxed text-white/30">
              A voice-first browser assistant. Free and open source.
            </p>
          </div>

          <div className="grid grid-cols-2 sm:grid-cols-3 gap-x-12 gap-y-8">
            <div className="flex flex-col gap-2.5">
              <span className="text-[11px] font-semibold uppercase tracking-wider text-white/25">Product</span>
              <a href="#features" className={linkCls}>Features</a>
              <a href="#how-it-works" className={linkCls}>How it works</a>
              <a href="#download" className={linkCls}>Download</a>
            </div>
            <div className="flex flex-col gap-2.5">
              <span className="text-[11px] font-semibold uppercase tracking-wider text-white/25">Resources</span>
              <a href={LINKS.docs} className={linkCls}>Docs</a>
              <a href={LINKS.releases} className={linkCls}>Releases</a>
              <a href={LINKS.privacy} className={linkCls}>Privacy</a>
            </div>
            <div className="flex flex-col gap-2.5">
              <span className="text-[11px] font-semibold uppercase tracking-wider text-white/25">Project</span>
              <a href={LINKS.github} className={linkCls}>GitHub</a>
              <a href={LINKS.issues} className={linkCls}>Report an issue</a>
            </div>
          </div>
        </div>

        <div className="mt-10 pt-6 border-t border-white/[0.04] text-center text-xs text-white/20">
          Bachelor Thesis · Omar Petricevic · 2025
        </div>
      </div>
    </footer>
  );
}
