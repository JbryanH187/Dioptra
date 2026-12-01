# AGENTS.md — Directives for AI Coding Agents in DioptraEngine

This file defines onboarding, skill-discovery, MCP delivery, and engineering rules for any AI agent (Antigravity, Genius Shell, Claude Code, Cursor, Codex, etc.) operating inside **DioptraEngine**.

---

## 1. Project Identity & Architecture

**DioptraEngine (`dioptra`)** is a local-first, single-binary (`CGO_ENABLED=0`) technical report viewer and MCP server written in pure Go, with embedded Shadow DOM Web Components (`ui/embed.go`), pure-Go SQLite (`modernc.org/sqlite`) using WAL + FTS5/BM25, and zero external runtime dependencies or CDNs.

- **Entrypoints:** `cmd/dioptra/` (`serve`, `mcp`, `start`, `autostart`, `open`, `render`, `doctor`, `stats`, `db`, `roots`, `publishers`, `version`, `help`)
- **Core packages:**
  - `internal/render/` — Deterministic Markdown-to-UI conversion (`fast_goldmark`, KPI grids, typed tables, callouts, checklists, Chroma code/diffs, D2/Mermaid SVG)
  - `internal/contract/` — Layout contract (`dioptra-synth/1.1`) and Fidelity Guardian validator for `blocks_override` / `free-canvas`
  - `internal/store/` — SQLite persistence, aliases, sub-teams, source roots, and disk sync
  - `internal/server/` — Loopback-only (`127.0.0.1:7474`) HTTP server, SSE hub, Host/Origin/`Sec-Fetch-Site`/CSP guards, and token auth (`~/.dioptra/token`)
  - `internal/mcpserver/` — Stdio & streamable HTTP MCP bridge
  - `internal/e2e/` — Live E2E observation & HAR ingestion with PII/secret redaction
- **Frontend:** `ui/` (native Shadow DOM Web Components + self-hosted fonts; no React/Tailwind/Node build step)

---

## 2. Onboarding & Presentation Protocol

When a user clones this repo and asks you to **present Dioptra**, **verify the setup**, or **onboard a workspace**:

1. **Read real files before summarizing** (`README.md`, `CONTRIBUTING.md`, `cmd/dioptra/main.go`, `integrations/skills/`). Never guess symbols, flags, or tool names.
2. **Summarize capabilities accurately:**
   - **Zero-API-key Markdown-first rendering** at `http://127.0.0.1:7474`
   - **MCP tool groups:**
     - Reports & Layout: `publish_report`, `list_reports`, `get_report_state`, `dioptra_context`, `get_layout_contract` (resource `dioptra://contract/layout`)
     - Workspaces & Sync: `workspace_audit`, `workspace_organize`
     - Multi-role Team Board: `board_list`, `board_task`
     - UX Design Canvas: `canvas_register`, `canvas_list`, `canvas_get_feedback`, `canvas_resolve_feedback`
     - E2E Observer: `e2e_start`, `e2e_record`, `e2e_ingest_har`, `e2e_finish`
3. **Check local binary & skills health** when asked to validate the environment:
   - Run `dioptra doctor` (or `go build -trimpath -ldflags "-s -w" -o dioptra ./cmd/dioptra` if no binary is built yet).
   - Inspect `integrations/skills/` (and `integrations/skills/README.md` when present on the checked-out branch) to report which skills are available in the repo vs installed in the user's global skills folder.

---

## 3. Bundled Skills & External Skill Packs

### Bundled Skills (`integrations/skills/`)

This repository bundles portable, security-audited skills under `integrations/skills/` (for example `dioptra-report-writer`, `dioptra-design-canvas`, `dioptra-workspace-sync`, `arquitectura-lienzo-ux`, `trabajo-en-equipo`, `observador-e2e`, `seguridad-api-pragmatica`, and any additional catalog entries documented in `integrations/skills/README.md`).

- **Installing bundled skills:** When the user asks to install Dioptra's skills, copy the folders from `integrations/skills/` into the active agent's global `skills/` directory (`~/.agents/skills/`, `~/.genius_code/skills/`, `~/.gemini/config/skills/`, or `~/.claude/skills/`) without deleting unrelated user skills.
- **Strict Opt-In Policy (2.5D / Reel / Heavy Media skills):** Never auto-activate `threejs-25d-reel`, `gsap-motion-reel`, `hyperframes-reel`, `explainroo-reel`, or `design-dna-reel` on ordinary coding, report, or UI tasks. Activate them only on explicit user request/confirmation.

### External Skill Bundles (e.g., `diagrama-capas-interactivo`)

Some external/portable skill packs (such as `diagrama-capas-interactivo` for interactive multi-tab layered architecture diagrams) are distributed separately outside this repository.

- If the user provides an external skill bundle, follow its `README.md`, install it into the active global `skills/` directory, and verify prerequisites (e.g., `Node.js >= 18` + Microsoft Edge or Google Chrome for headless `verify.mjs` checks).
- Never invent APIs, gateways, databases, or flows when building diagrams from a repo — read the real source files first and pass every required validation/verification gate before delivering.

---

## 4. Using Dioptra MCP Effectively

- **Output threshold:** Keep short answers (< ~40 lines) directly in chat. Publish extensive audits, architecture specs, plans, reviews, or postmortems via `publish_report`, then reply in chat with a concise executive summary plus `id`, `url`, and `cost.consoleLine`.
- **Idempotency (zero duplicate reports):** Reuse the same `id`, `idempotency_key`, or `(project, title)` with `change_note` when updating an existing report.
- **Human-in-the-loop checklists:** When a report contains `- [ ]` tasks, call `get_report_state` before executing changes so you act only on approved (`done: true`) items.
- **UX Design Canvases (`dioptra-design-canvas`):** Keep canvas files under `design/canvas/<canvas-id>/project/`, register with `canvas_register`, read human Pin/Box/Marker comments with `canvas_get_feedback`, and mark fixes with `canvas_resolve_feedback(..., status: "applied")`.

---

## 5. Development, Verification & Sanitization Rules

Follow [`CONTRIBUTING.md`](./CONTRIBUTING.md) whenever modifying DioptraEngine itself:

1. **Invariants:** Keep `CGO_ENABLED=0`, zero external CDNs/runtime dependencies, loopback-only (`127.0.0.1`) security guards, and `TestCorpus_NoSilentContentLoss` passing.
2. **Required checks before committing:**
   ```bash
   gofmt -l cmd internal ui
   go vet ./...
   go test -race ./...
   node --experimental-vm-modules scripts/check-ui.mjs ui/components/*.js ui/app.js ui/theme-init.js
   ```
   On Windows PowerShell: `.\scripts\check.ps1`
3. **Branching & Hygiene:** Never commit directly to `main`; use focused `feat/` or `fix/` branches.
4. **Public Repo Sanitization Gate (STRICT):** Never commit binaries (`*.exe`, `*.db`), tokens, secrets, machine-specific Tailscale/host names, internal corporate endpoints, or proprietary business examples.
