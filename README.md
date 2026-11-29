<p align="center">
  <img src="https://img.shields.io/badge/version-0.1.0-blue" alt="Version">
  <img src="https://img.shields.io/badge/license-MIT-green" alt="License">
  <img src="https://img.shields.io/badge/platform-Windows-lightgrey" alt="Platform">
</p>

<h1 align="center">Volo</h1>

<p align="center">
  <strong>Voice-first browser assistant.</strong><br>
  Say "Hey Volo" to search, navigate, and control your browser with your voice.<br>
  Ask about your history in natural language. It learns your patterns over time.
</p>

<p align="center">
  <a href="#quick-start">Quick Start</a> •
  <a href="#features">Features</a> •
  <a href="#architecture">Architecture</a> •
  <a href="#development">Development</a> •
  <a href="#documentation">Documentation</a>
</p>

---

## Quick Start

**Prerequisites:** Docker, Node.js 18+, Go 1.21+, Make

<details>
<summary>Installing prerequisites (Windows)</summary>

```powershell
# Install Chocolatey (if you don't have it) — run as Admin
Set-ExecutionPolicy Bypass -Scope Process -Force
[System.Net.ServicePointManager]::SecurityProtocol = [System.Net.ServicePointManager]::SecurityProtocol -bor 3072
iex ((New-Object System.Net.WebClient).DownloadString('https://community.chocolatey.org/install.ps1'))

# Install everything
choco install docker-desktop nodejs-lts golang make -y

# Restart your terminal after install
```

Or install individually:
- [Docker Desktop](https://docs.docker.com/desktop/install/windows-install/)
- [Node.js](https://nodejs.org/) (LTS)
- [Go](https://go.dev/dl/)
- Make: `choco install make` or `winget install GnuWin32.Make`

</details>

```bash
# Clone
git clone https://github.com/OPetricevic/volo.git
cd volo

# One command — installs deps, starts services, builds extension
make setup
```

That's it. After setup completes:

- **API** runs at `http://localhost:8080/health`
- **Extension** is built — load `volo-extension/dist` in `chrome://extensions` (Developer mode)
- **Desktop app:** `make desktop`
- **Landing page:** `make landing`

```bash
# Other commands
make start    # Start services (if stopped)
make stop     # Stop services
make test     # Run all 200+ tests
make build    # Build everything
make clean    # Full reset (removes data)
```

## Features

- **Voice Commands** — Say "Hey Volo, search React hooks" or "open YouTube play lofi"
- **AI History Chat** — Ask "What did I listen to yesterday?" and get answers from your own data
- **Instant Execution** — Commands execute in <10ms locally, no round-trip needed
- **Pattern Learning** — Learns your habits, surfaces frequent commands faster
- **Cross-Platform** — Browser extension (Chrome/Edge/Opera) + Desktop app (Windows)
- **Privacy First** — AI chat runs locally on your machine (Ollama); speech-to-text uses your browser's built-in service. See [PRIVACY.md](PRIVACY.md)
- **Offline-First** — Works without internet, syncs when connected

## Architecture

```
                    ┌─────────────────────────┐
                    │         User            │
                    │  "Hey Volo, open YouTube │
                    │   play lofi"            │
                    └────────────┬────────────┘
                                 │
                    ┌────────────┴────────────┐
                    │                         │
          ┌─────────┴──────────┐   ┌─────────┴──────────┐
          │ Browser Extension  │   │   Desktop App       │
          │ (Chrome/Edge/Opera)│   │   (Electron)        │
          │                    │   │                     │
          │ • Voice recognition│   │ • Voice + AI chat   │
          │ • Wake word detect │   │ • Local Ollama      │
          │ • Command execution│   │ • Embedded browser  │
          └─────────┬──────────┘   └─────────┬──────────┘
                    │                         │
                    └────────────┬────────────┘
                                 │
                    ┌────────────┴────────────┐
                    │        Go API           │
                    │                         │
                    │ • Auth (JWT + Google)    │
                    │ • Command history        │
                    │ • Pattern learning       │
                    │ • Suggestions            │
                    │ • Postgres + Redis       │
                    └─────────────────────────┘
```

## Project Structure

```
volo/
├── volo-extension/     Browser extension (React, Manifest V3, Web Speech API)
├── volo-desktop/       Desktop app (Electron, React)
├── volo-api/           Backend (Go, Chi, Postgres, Redis)
├── volo-model/         ML training pipeline (Python, DistilBERT, ONNX)
├── volo-landing/       Marketing site (React, Vite, Tailwind)
├── docker-compose.dev.yml   Full dev environment
├── SPEC.md             Project specification
├── DECISIONS.md        Architecture decisions
├── TODO.md             Current task list
└── DOCS.md             Documentation index
```

## Development

### Prerequisites

- Node.js 20+
- Go 1.22+
- Docker (for Postgres, Redis, ML training)

### Running Tests

```bash
# Extension (50 tests)
cd volo-extension && npm test

# API (105+ tests)
cd volo-api && go test -short ./...

# Desktop (20 tests)
cd volo-desktop && npm test
```

### Full Stack (Docker)

```bash
docker compose -f docker-compose.dev.yml up -d
```

This starts: Postgres (5432), Redis (6379), Go API with hot-reload (8080), Jupyter for ML (8888), Ollama (11434).

## Tech Stack

| Layer | Technology |
|-------|-----------|
| Extension | React, TypeScript, Manifest V3, Web Speech API, Vite |
| Desktop | Electron, React, TypeScript, Tailwind |
| API | Go, Chi, PostgreSQL, Redis, JWT |
| ML | Python, PyTorch, HuggingFace, DistilBERT, ONNX |
| Landing | React, TypeScript, Vite, Tailwind |
| Infra | Docker, Caddy, Prometheus, Grafana, Sentry |

## Documentation

| Document | Description |
|----------|-------------|
| [SPEC.md](./SPEC.md) | Full project specification |
| [DECISIONS.md](./DECISIONS.md) | 16 architecture decisions with reasoning |
| [Docs site](https://opetricevic.github.io/volo-docs/) | Browsable documentation (architecture, API reference, clients, model, operations); source in the `volo-docs` repo |
| [DOCS.md](./DOCS.md) | Documentation index (links to all docs) |
| [TODO.md](./TODO.md) | Current task list |
| [ORACLEHOST_DEPLOYMENT_GUIDE.md](./volo-api/docs/ORACLEHOST_DEPLOYMENT_GUIDE.md) | OracleHost-specific deployment handoff based on the live server and platform contract |
| [DOCS.html](./DOCS.html) | Visual documentation (open in browser) |
| [SPEC.html](./SPEC.html) | Visual spec (open in browser) |

## Contributing

This is a bachelor thesis project. Contributions welcome after initial release.

## License

MIT
