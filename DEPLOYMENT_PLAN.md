# Volo — Staging & Deployment Plan

_Written 2026-11-28. Builds on `volo-api/docs/ORACLEHOST_DEPLOYMENT_GUIDE.md` (host contract) and `TODO.md` (checklists)._

## 1. Where we are

| Piece | State |
|---|---|
| API (Go) | Feature-complete, tests pass, real ONNX inference verified locally. **Never run against real Postgres/Redis in this environment, Docker image never built.** |
| Extension | Builds, 75 tests, Web Store zip + listing copy ready. **API URL hardcoded to localhost.** |
| Desktop | Builds, 23 tests, NSIS installer builds (unsigned). API URL falls back to a placeholder prod domain. |
| Landing | Builds, responsive, lazy-loaded hero. Not deployed. |
| CI/CD | One workflow: manual **production** deploy to OracleHost. No tests on PRs, no staging job. |
| Infra | Nothing provisioned from this repo's side (app slot, DB, domains, secrets). |

## 2. Blockers found while planning (all fixed in Phase 0 — see below)

1. **No migration runner.** Nothing applies `migrations/*.sql`; the dev compose file only mounts `001_initial.sql`, and `002_macros.sql` is applied by hand. A fresh staging DB would be empty and the API would fail. → build a startup/`-migrate` runner (tracked in `schema_migrations`, advisory-locked).
2. **Clients can't target staging.** `volo-extension/src/shared/api.ts` has `API_BASE = "http://localhost:8080/api/v1"`. → build-time `VITE_API_URL` for extension (desktop already has it), plus `build:staging` scripts.
3. **Model not in CI.** `intent.onnx` is gitignored, so a CI-built image has ML disabled (the API still works, rules only). → publish the model as a GitHub Release asset and download it in the workflow before `docker build`.
4. **CORS needs a stable extension ID.** Unpacked extensions get a per-machine ID. → add a `key` to the manifest for staging so `chrome-extension://<id>` can be allow-listed.
5. **No PR checks.** → workflow running `go test`, `tsc`, `vitest`, builds on every PR.

## 3. Target setup

```
  GitHub (main) ──PR checks──▶ CI (tests, builds)
       │
       ├─ push to `main` ───────▶ deploy to STAGING  (GitHub env `dev`, app-id `volo-dev`)
       └─ manual + approval ────▶ deploy to PRODUCTION (GitHub env `production`, app-id `volo`)

  OracleHost:  /opt/apps/volo-dev  ← own env file, own DB `volo_dev`, own port, own deploy user
               /opt/apps/volo      ← same shape, separate secrets/DB
  Caddy:       api-staging.<domain> → volo-dev      api.<domain> → volo
  Frontend:    staging.<domain> (Pages preview)     <domain>
```

Staging rules: separate database, Redis namespace/DB, JWT secret and Resend/Google/Sentry credentials from production; no production data ever copied in; `VOLO_ENVIRONMENT=staging` (note: only `production` enforces the secret check, so use a strong secret anyway).

## 4. Phases

### Phase 0 — Make the code deployable — **code done 2026-11-28; CI not yet run on GitHub**
- [x] Migration runner + tests (`internal/migrate`, embedded SQL, `VOLO_AUTO_MIGRATE` default on, adopts hand-built DBs, advisory lock). Unit-tested with a fake store; **real-Postgres tests exist but have not run yet** (no Docker here — CI will run them)
- [x] `VITE_API_URL` for extension + desktop; `build:staging` / `build:release` (and `package:*`) refuse to build without an HTTPS, non-localhost URL
- [x] CI: `ci.yml` (PR/main checks); deploy workflow: staging on push to `main`, manual production (main only, environment approval), rollback via `image_tag`
- [x] Model fetched from a GitHub Release in the deploy workflow with SHA-256 verification; missing model fails the deploy (`scripts/model-checksum.ps1` prepares it)
- [x] Smoke test `volo-api/cmd/smoke` (health → CORS → device → 401 checks → command → history → settings/suggestions/macros), runs in the deploy workflow
- [x] Stable staging extension ID `pabajllokeehmijokaoflbbfibfmhiga` (manifest `key` only in staging builds; release builds must not have one); desktop staging builds install side by side and never auto-update
- **Not verifiable from this PC (needs GitHub):** the workflows themselves (structure-checked locally only; `actionlint` was not run), the Docker image build, and the Postgres integration tests. **First push should be to a branch/PR so `ci.yml` runs before anything deploys.**
- **Exit:** CI green on a PR; `docker build` succeeds in CI; migrations apply on an empty DB (verified in CI with the integration tests).

### Phase 1 — Provision staging _(you; OracleHost admin)_ — **slot, DB, env file and Caddy route already exist (see §8); remaining: DNS, GHCR access, GitHub environment**
- [ ] App slot `volo-dev`: env file under `/etc/apps/volo-dev/`, DB `volo_dev`, Redis, port, deploy user
- [ ] DNS + Caddy route for `api-staging.<domain>` (and `staging.<domain>` for the frontend)
- [ ] GitHub environment `dev`: vars `ORACLE_HOST`, `ORACLE_USER`, `ORACLE_APP_ID=volo-dev`, `ORACLE_API_DOMAIN`, `ORACLE_PORT`, `GHCR_IMAGE`; secret `ORACLE_SSH_KEY`
- [ ] Run `.\scripts\gen-secrets.ps1` and put the values in the staging env file (never in Git)
- [ ] Staging third-party accounts: Resend (verified domain), Google OAuth client with staging redirect URIs, Sentry project/environment
- **Exit:** `ssh` deploy works from CI; `curl https://api-staging.<domain>/api/health` reachable once an image is deployed.

### Phase 2 — First staging deploy _(Claude + you)_
- [ ] Merge Phase 0 → `main` triggers the deploy; watch the logs for `ONNX model loaded successfully`, migrations applied, healthcheck green
- [ ] Smoke script passes against staging; `/metrics` scraped; a deliberate error shows up in Sentry (staging)
- [ ] Fix what the first real run breaks (expect some: this stack has only ever run locally)
- **Exit:** staging stays healthy for 24h with the smoke test scheduled (e.g. every 15 min via Actions cron).

### Phase 3 — Staging clients _(Claude builds, you test)_
- [ ] Extension `build:staging` → load unpacked in Chrome; confirm CORS + auth + voice → history round trip
- [ ] Desktop `build:staging` unsigned installer; test the optional-AI page on a clean Windows VM/machine
- [ ] Landing preview deploy at `staging.<domain>` (Cloudflare Pages per the OracleHost guide; `vercel.json` is only needed if you choose Vercel)

### Phase 4 — Validate on staging _(you drive, Claude supports)_
- [ ] End-to-end checklist: register, verify email (real Resend), password reset, Google sign-in, macros, settings sync across two devices, delete account
- [ ] Load test: `go run ./cmd/loadtest -url https://api-staging.<domain> -users 100 -duration 60s` (target: p95 < 500 ms, error rate < 1%; also run once with `-think 100ms` to confirm the 429 limiter engages rather than 5xx)
- [ ] Backup + **restore drill** of the staging DB (a backup you haven't restored isn't a backup)
- [ ] Retrain the model on real transcripts if available; rerun the ONNX Go tests

### Phase 5 — Promote to production _(gate, then go)_
Go/no-go checklist:
- [ ] Phase 4 complete with no open P1s
- [ ] **Decide account-erasure behavior** (currently soft-delete only; `PRIVACY.md` reflects that) and implement a purge job if needed
- [ ] `production` env: required reviewer, fresh secrets (not reused from staging), `VOLO_CORS_ORIGINS` = real origins + published extension ID (no `*`), `VOLO_ENVIRONMENT=production`
- [ ] Postgres backups scheduled + restore tested; Prometheus/Grafana + alerts on health and 5xx rate
- [ ] Release order: API → landing → desktop (signed, GitHub Release) → extension (Web Store; start with **unlisted/trusted testers**, then public)
- Rollback: redeploy the previous image SHA from the workflow input; DB migrations must stay backward compatible for one release.

## 4b. Versioning

Volo is pre-1.0, so everything is versioned **0.x** and GitHub releases are marked **pre-release** until we decide it is ready for 1.0.0:
extension, desktop and landing are `0.1.0`; the model release is `model-0.2.0` (bump the minor, e.g. `model-0.2.0`, when the
model is retrained, and point `MODEL_RELEASE_TAG` at it). Desktop releases stay normal (non-pre-release) GitHub releases for now
because electron-updater ignores pre-releases unless `allowPrerelease` is set.

## 5. Decisions needed from you

1. **Hosting target:** OracleHost as in the guide? (Is the host x86 or ARM? The image handles both, but I'd like to know.)
2. **Domains:** base domain and the staging/prod subdomain names.
3. **Staging trigger:** auto-deploy on every push to `main` (recommended), or manual only?
4. **Frontend host:** Cloudflare Pages (guide's recommendation) vs Vercel.
5. **Model artifact:** GitHub Release asset (recommended; simple, no LFS quota) vs Git LFS vs baked into a private base image.

## 6. Risks

| Risk | Mitigation |
|---|---|
| Stack has never run end to end (Docker unavailable on the dev PC) | Phase 0 CI builds the image and runs migrations against a real Postgres service container; Phase 2 expects fixes |
| Docker Desktop broken locally | Either repair it (stale `dockerInference` socket) or rely on CI/staging for container testing |
| Model trained on ~440 templated examples | Rules still handle most traffic; treat ML as a fallback until retrained on real data |
| Extension CORS/ID mismatch is easy to get wrong | Stable manifest `key` for staging; ID documented; smoke test sends the extension `Origin` header |
| Secrets leaking into Git/CI logs | `.env` gitignored, secrets only in GitHub environments/server env files, `gen-secrets.ps1` never prints values |

## 7. Extra problems Phase 0 turned up (already fixed)

- `volo-desktop/electron-vite.config.ts` was **never loaded**: electron-vite only reads `electron.vite.config.ts` (dot, not hyphen). Renamed; build output verified identical.
- The desktop NSIS installer and portable build shared one file name (`Volo-Setup-<v>.exe`), so the portable overwrote the installer, and `latest.yml` (the auto-update feed) pointed at it. Separate artifact names now.
- electron-builder auto-generates an update feed from the git remote even with `--publish never`; staging builds now set `publish: null` explicitly.
- Default `VOLO_CORS_ORIGINS=*` answers `Access-Control-Allow-Origin: *`; the smoke test fails on that unless told otherwise, so staging/prod must list explicit origins.

## 8. Server state (inspected read-only, 2026-11-28)

Live host details (IP, user, ports, domains) are deliberately **not** recorded here: this repo is public.

| Check | Result |
|---|---|
| Reachable / up | Yes, 30 weeks uptime (not reclaimed as idle) |
| Architecture | **aarch64 (ARM64)**, 2 vCPU, 11 GB RAM, ~36 GB disk free |
| Platform pieces | Docker, native Postgres 16, Redis, Caddy all running; `deploy-oracle-app` installed |
| Volo slots | `volo` and `volo-dev` slots, env files, Caddy routes, DBs and DB roles **already provisioned** (June); never deployed (`:bootstrap` image placeholder, nothing listening) |
| Env files | Contain every variable the API reads (checked by key name only; values not read) |
| Databases | Exist but have **0 tables** -> first start applies migrations via the new runner |
| DNS | Both Volo API hostnames returned **NXDOMAIN** from the local resolver -> A records still needed |
| GHCR access | Server is **not logged in** to ghcr.io and anonymous pull is denied |
| Other tenants | Two `physio-tracker` apps share the host (don't disturb: shared Postgres/Redis/Caddy) |

Consequences already handled in code: CI/deploy now build **linux/arm64** on a native ARM runner (an amd64 image would die with `exec format error`); the Docker image uses the aarch64 onnxruntime wheel automatically.

Still needed (you): create DNS A records for the staging and production API hostnames; make the `volo-api` GHCR package **public** after its first push (simplest; avoids a token on the host) or run `docker login ghcr.io` on the server with a read-only token; confirm `CORS_ALLOWED_ORIGINS` / `APP_ENV` values in the two env files; consider whether the host-side `compose.yaml` should be refreshed from `volo-api/docker-compose.oracle.yml` (the server copy omits `VOLO_AUTO_MIGRATE`, which defaults to on, so it works as is).
