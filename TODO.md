# TODO — Volo

_Last synced with the code: 2026-11-29._

## Needs you (accounts, servers, a human at the machine)

### Configuration (one-time)
Run `.\scripts\gen-secrets.ps1` first — it creates `.env` from `.env.example` and fills the JWT secret and Redis password.

- [ ] Google OAuth: Google Cloud Console → enable Identity API → OAuth 2.0 credentials → `VOLO_GOOGLE_CLIENT_ID` + `VOLO_GOOGLE_CLIENT_SECRET`
- [ ] Resend: create account, verify sending domain → `VOLO_RESEND_API_KEY` (password reset + email verification need it); set `VOLO_RESET_PASSWORD_URL` / `VOLO_VERIFY_EMAIL_URL` to the real site
- [ ] Sentry: create Go project → `VOLO_SENTRY_DSN`
- [ ] Chrome Web Store developer account ($5) — listing copy + permission justifications are ready in `volo-extension/STORE_LISTING.md`
- [ ] GitHub Releases: `build.publish` already points at `OPetricevic/volo`; publish with `GH_TOKEN` set (`npx electron-builder --win --publish always`)
- [ ] Windows code signing certificate (without one, SmartScreen warns on the installer)

### Staging: done. Production still needs
Staging is fully wired and healthy (API, DNS, TLS, CORS, CI deploy, smoke test every 15 min, backups). For production:
- [ ] A **production** deploy user + GitHub `production` environment with required reviewers (vars `ORACLE_HOST`, `ORACLE_USER`, `ORACLE_APP_ID`, `ORACLE_API_DOMAIN`, `GHCR_IMAGE`, `SMOKE_ORIGIN`; secrets `ORACLE_SSH_KEY`, `ORACLE_KNOWN_HOSTS`; see the OracleHost guide "Workflow Reference")
- [ ] Production DNS (the API hostname must be **one level** below a Cloudflare-managed zone for the free cert, or DNS-only with Caddy's Let's Encrypt cert like staging) and a landing domain
- [ ] Production server env: fresh secrets (not reused from staging), explicit `CORS_ALLOWED_ORIGINS` (store extension ID, desktop none needed, landing), `VOLO_ENVIRONMENT=production`
- [ ] **Off-site backups** (platform backups share the VM's disk; see `volo-api/docs/BACKUP_RESTORE.md`)

### Deploy
- [x] Staging API deployed on the VM (Postgres + Redis native, API in Docker behind Caddy). Production deploy still to do (see above)
- [x] Landing deployed: Cloudflare Workers static assets, auto-deploys from GitHub `main` (root `volo-landing`, config in `volo-landing/wrangler.jsonc`, headers in `public/_headers`); custom domain `volo-dev.petricevicsystems.com` (Cloudflare's free cert only covers one subdomain level, so `dev.volo.…` isn't possible). Production domain still to decide

### Manual testing
- [ ] **You:** end-to-end on staging: load the extension (landing page / GitHub release `staging-0.1.0`), speak, check the popup History tab. (API side is verified by the smoke test; the extension and installer have never been run by a human against staging)
- [ ] Desktop app with Ollama running (install Ollama, then use Settings/installer option)
- [ ] Test the installer end to end on a clean Windows machine/VM (optional-AI page, Ollama download, uninstall)

### Docs
- [x] Docs site live at https://opetricevic.github.io/volo-docs/ (repo `OPetricevic/volo-docs`, GitHub Pages from `main`); refreshed for 0.1.0 and themed like the landing page. Keep it in sync when the API/clients change

---

## Known gaps (found while building; decide when to fix)

- [ ] **Model quality: much better, not done (see `volo-model/README.md`).** 2026-11-29 retrain (model 0.2.0, ~2,300 extra varied phrasings) took the deployed system from 52% (old policy) / 71% (model-first policy) to **96% on `heldout_eval.json` and 88% on the clean `heldout2_eval.json`** (unseen sites and frames; the number to trust). **Entity extraction done (2026-11-29, `volo-api/internal/intent/extract.go`): model-decided results now carry site, query and URL; with a narrow site-search override the deployed system measures 98% / 89%.** Remaining misses: sites and verbs the model has never seen ("swing by", "hop on"). Next: more verb/site variety in the training data, real opt-in transcripts; the clients do not use the server's parse yet (the extension uses local rules), so this only pays off once they do. History of the earlier measurement follows. (Measured 2026-11-29 before the retrain:) On 100 unseen hand-written phrasings: rules only 27%, ONNX model only 71%, old deployed hybrid 52% (templated eval says 100%, which is meaningless). **Policy fixed 2026-11-29: the model now decides the intent and rules only win for exact browser-control commands; the deployed API measures 71% (matches the model alone).** Remaining: the model mislabels open-and-search / navigate / open-and-play as search (see the README confusion list), and a model-decided result carries no site/query. Plan: write more varied training phrasings (keep `heldout_eval.json` out of training) or collect real opt-in transcripts, retrain, add entity extraction (site + query) for model-decided intents, re-run `volo-model/scripts/eval_api.py`.
- [x] Model artifact distribution: solved. CI downloads `intent.onnx` from the `model-0.2.0` GitHub pre-release (default; `MODEL_RELEASE_TAG` overrides) (sha256-checked) and bakes it into the image; `volo-api/models/intent.onnx` stays gitignored.
- [ ] Docker Desktop on this PC still fails to start (stale `dockerInference` socket; `%LOCALAPPDATA%\Docker\run` was moved to `run.stale-backup`, which you can delete). Not blocking: the image is built by CI (linux/arm64) and runs on staging; only local `docker-compose` flows are untested.
- [ ] Windows builds with electron-builder need **Developer Mode** (or an elevated shell) for the code-signing tool cache to extract; locally use `-c.win.signAndEditExecutable=false` for unsigned test builds.
- [ ] Landing page copy review (headlines, descriptions) — needs your voice.

---

## Done ✓

### Deployment prep (Phase 0)
- [x] SQL migration runner (embedded, tracked, locked, adopts hand-built DBs), `VOLO_AUTO_MIGRATE`
- [x] Extension + desktop: build-time `VITE_API_URL`, `build:staging` / `package:staging` / `package:release` with guards; staging extension ID fixed; staging desktop installs side by side, no auto-update
- [x] `ci.yml` + deploy workflow (staging on push to main, manual production, rollback by image tag, model checksum, smoke test)
- [x] `cmd/smoke` post-deploy check
- [x] Fixed: desktop vite config was never loaded (wrong file name); installer/portable artifact name clash

### Desktop
- [x] The session token now lives in the main process, encrypted with `safeStorage` (DPAPI); the renderer never sees it. Verified in real Electron against staging (token encrypted on disk, restart reuses the device)
- [x] Settings: mic mode saves to the API; account buttons are disabled ("soon") instead of doing nothing; fake sidebar conversations replaced with your real recent commands; dead Search / Voice Log buttons removed
- [ ] Still open: real sign-in/sync (needs Google OAuth credentials and the extension/desktop flow), and dictation (mic button in the history chat, local Whisper tiny.en) is built but has only been tested with synthesized speech, never with a real microphone in the app: **you:** open the chat, press the mic, ask a question (first use downloads 42 MB)

### Operations (staging)
- [x] `staging-monitor.yml`: smoke test every 15 min (fixed device id, clears its own history)
- [x] Load test on staging: 100 users / 60 s -> 5170 requests, p95 96 ms, 0% errors; stress run (think 100 ms) -> 6000 ok + 3182 x 429, zero 5xx
- [x] Backup + restore drill on staging passed (platform nightly backups, 60-day retention; see `volo-api/docs/BACKUP_RESTORE.md`). **Gap: backups are on the same disk, no off-site copy**
- [x] Account erasure: deactivated accounts are permanently purged after `VOLO_ACCOUNT_RETENTION_DAYS` (default 30) by a daily job; audit logs de-identified

### Staging clients
- [x] Staging extension (`Volo (Staging)`, fixed ID) and unsigned desktop installer (`Volo-Staging-Setup-0.1.0.exe`) built locally against the staging API; verified API URL baked in, no localhost
- [x] GitHub pre-release `staging-0.1.0` (CI-built extension zip + unsigned installer); landing download buttons point at it
- [x] `build-staging-clients.yml`: manual workflow that builds both on GitHub runners and attaches them to the run (nothing published)

### Desktop API connectivity (found by checking the desktop against the staging API)
- [x] The desktop never authenticated: History/Macros/Chat context called protected endpoints with no token (always 401, hidden by demo fallbacks). Now `api.ts` registers an anonymous device once and sends the token (one re-register + retry on 401)
- [x] The packaged UI loads from `file://` (Origin `null`), which the API's CORS would block. Calls now go through the main process (`api:request` IPC, `net.fetch`) to the single API origin baked in at build time, with a strict allow-list (methods, paths, headers, body size). Verified with real Electron `net.fetch` against staging
- [x] 29 new tests (proxy validation incl. traversal/absolute-URL attacks; token lifecycle)

### This round
- [x] Branding: new logo across extension/desktop/landing, shared microphone helper
- [x] Desktop: Settings + History restyled to match the sidebar/Macros style
- [x] Landing: responsive check at 375px (no overflow); Three.js hero lazy-loaded (732 kB → 233 kB main bundle); `vercel.json`
- [x] Desktop: `OllamaManager.install()` implemented (was called but missing), all `tsc` errors fixed, install tests
- [x] Real ONNX Runtime inference (`-tags onnx`), BERT WordPiece tokenizer in Go, tests verifying parity with HuggingFace tokens and Python predictions, concurrency-safe
- [x] API Dockerfile: glibc + cgo build with bundled `libonnxruntime` (amd64/arm64)
- [x] ML pipeline run locally without Docker: dataset → train → ONNX export (fp32 + int8, self-verifying; no `optimum`); `train.py` fixed for transformers 5
- [x] Desktop installer: optional "Install Volo AI" checkbox page (silent installs: AI on unless `/NOAI`), no inetc plugin; **builds** (`Volo-Setup-0.1.0.exe` + `latest.yml`)
- [x] Desktop auto-updater switched to `electron-updater` (the old Electron `autoUpdater` can't update NSIS installs); publish target set to the real repo
- [x] Real app icon (`assets/icon.ico` multi-size 16–256 + `icon.png`) generated from the new logo
- [x] `.env.example` (root + desktop), `scripts/gen-secrets.ps1`, Resend vars added to prod compose files
- [x] Extension: `npm run package` → Web Store zip, `STORE_LISTING.md`, `PRIVACY.md`; README privacy claim corrected (browser speech service is not local)
- [x] `cmd/loadtest` concurrent-user load tester (unit-tested) + docs

### Earlier
- [x] Phase 1 — Extension (built, tested)
- [x] Phase 2 — Go API (built, tested)
- [x] Phase 3 — ML pipeline scripts
- [x] Phase 4 — Desktop app scaffold
- [x] Phase 5 — Landing page
- [x] Extension ↔ API wiring, retry queue, onboarding, mic permission flow
- [x] Sentry + Prometheus + validation middleware, all metrics wired
- [x] Google OAuth, password reset, email verification, change password, delete account
- [x] Suggestions endpoint, settings sync, macros
- [x] DECISIONS.md + documentation
