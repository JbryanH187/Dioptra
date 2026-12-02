# Dioptra Cross-Tool Skills Catalog (`integrations/skills/`)

Portable, security-audited skill pack compatible with **Antigravity**, **Claude Code**, **Gentle Shell / Pi**, **Cursor**, **Codex**, and **VS Code AI agents**. Copy any folder under your agent's global `skills/` directory (e.g., `~/.gemini/config/skills/` or `~/.claude/skills/`).

## 1. Dioptra Core & Architecture Skills (8)

| Skill | Purpose | Path |
|---|---|---|
| `dioptra-report-writer` | Write rich Markdown reports for `publish_report` (KPIs, typed tables, callouts, Mermaid, checklists) | [`dioptra-report-writer/SKILL.md`](./dioptra-report-writer/SKILL.md) |
| `dioptra-design-canvas` | Publish & iterate multi-screen HTML canvases (`Lienzo` + `Prototipo`, Pin/Box/Highlight feedback) | [`dioptra-design-canvas/SKILL.md`](./dioptra-design-canvas/SKILL.md) |
| `dioptra-workspace-sync` | Keep Dioptra SQLite workspaces, sub-teams, and source roots synchronized | [`dioptra-workspace-sync/SKILL.md`](./dioptra-workspace-sync/SKILL.md) |
| `arquitectura-lienzo-ux` | Style-agnostic structural blueprint for multi-screen UX canvases (`v1`/`v2`/`v3`, bands, spacing math) | [`arquitectura-lienzo-ux/SKILL.md`](./arquitectura-lienzo-ux/SKILL.md) |
| `trabajo-en-equipo` | Multi-role (`dev`, `ux`, `tester`, `po`, `moderador`) coordination through Dioptra's team board | [`trabajo-en-equipo/SKILL.md`](./trabajo-en-equipo/SKILL.md) |
| `observador-e2e` | Document manual end-to-end test runs from HAR captures and service logs | [`observador-e2e/SKILL.md`](./observador-e2e/SKILL.md) |
| `seguridad-api-pragmatica` | Pragmatic 3-layer API & backend security copilot (Auth/BOLA, OWASP API4, prompt-injection defense) | [`seguridad-api-pragmatica/SKILL.md`](./seguridad-api-pragmatica/SKILL.md) |
| `empty-library-animation-skill` | Opt-in 60 FPS zero-library GPU/WAAPI animation architect for CSP-isolated canvases | [`empty-library-animation-skill/SKILL.md`](./empty-library-animation-skill/SKILL.md) |

## 2. Engineering, Product & QA Custom Skills (10)

| Skill | Purpose | Path |
|---|---|---|
| `zero-guessing-traceability` | Read-Before-Mapping protocol, bidirectional `[Req-ID ↔ file:line]` traceability, and final self-audit | [`zero-guessing-traceability/SKILL.md`](./zero-guessing-traceability/SKILL.md) |
| `interrogar-diseno` | Structured design interview (*grill-me*) before planning ambiguous features or refactors | [`interrogar-diseno/SKILL.md`](./interrogar-diseno/SKILL.md) |
| `auditor-reglas-negocio` | Read-only gap analysis auditing user stories and business rules against real source code | [`auditor-reglas-negocio/SKILL.md`](./auditor-reglas-negocio/SKILL.md) |
| `refinador-historias-po` | Senior PO INVEST diagnosis + Gherkin (`Dado/Cuando/Entonces`) acceptance criteria | [`refinador-historias-po/SKILL.md`](./refinador-historias-po/SKILL.md) |
| `project-deep-analyzer` | Two-phase deterministic architectural/forensic codebase analysis with Mermaid diagrams | [`project-deep-analyzer/SKILL.md`](./project-deep-analyzer/SKILL.md) |
| `java-legacy-refactor-pro` | Atomic-mutation refactoring loop for Java legacy modernization (SOLID + Clean Architecture) | [`java-legacy-refactor-pro/SKILL.md`](./java-legacy-refactor-pro/SKILL.md) |
| `prompt-injection-guardian` | Proactive detection of adversarial prompt-injection vectors in newly cloned repositories | [`prompt-injection-guardian/SKILL.md`](./prompt-injection-guardian/SKILL.md) |
| `empaquetado-y-tareas-pesadas` | Safe ZIP/tar packaging and large-tree auditing rules on Windows/Linux without symlink loops | [`empaquetado-y-tareas-pesadas/SKILL.md`](./empaquetado-y-tareas-pesadas/SKILL.md) |
| `antigravity-design-expert` | Spatial/interactive UI/UX engineering skill for glassmorphism and 3D CSS/motion interfaces | [`antigravity-design-expert/SKILL.md`](./antigravity-design-expert/SKILL.md) |
| `improve-animations` | Read-only senior motion audit & self-contained animation fix planning | [`improve-animations/SKILL.md`](./improve-animations/SKILL.md) |

## 3. Strict Opt-In 2.5D / Reel Media Skills (5)

> **Policy:** Never auto-activate on normal coding/UI tasks. Activate only on explicit user trigger (`animacion tipo reel`, `modo reel 2.5d`, or explicit confirmation).

| Skill | Upstream Provenance | Path |
|---|---|---|
| `design-dna-reel` | `zanwei/design-dna` | [`design-dna-reel/SKILL.md`](./design-dna-reel/SKILL.md) |
| `gsap-motion-reel` | `greensock/gsap-skills` | [`gsap-motion-reel/SKILL.md`](./gsap-motion-reel/SKILL.md) |
| `threejs-25d-reel` | `CloudAI-X/threejs-skills` | [`threejs-25d-reel/SKILL.md`](./threejs-25d-reel/SKILL.md) |
| `hyperframes-reel` | `heygen-com/hyperframes` (telemetry disabled) | [`hyperframes-reel/SKILL.md`](./hyperframes-reel/SKILL.md) |
| `explainroo-reel` | `vincentsch/explainroo` | [`explainroo-reel/SKILL.md`](./explainroo-reel/SKILL.md) |

## 4. Council, Writing, Design & Security Companion Skills (5)

| Skill | Upstream Provenance | License | Path |
|---|---|---|---|
| `llm-council` | `aiwithremy/claude-skills-llm-council` (5-advisor council + anonymous peer review) | — | [`llm-council/SKILL.md`](./llm-council/SKILL.md) |
| `hallmark` | `Nutlope/hallmark` (anti-AI-slop design skill, 50 themes + `sloplint.mjs`) | MIT | [`hallmark/SKILL.md`](./hallmark/SKILL.md) |
| `humanizer` | `blader/humanizer` (remove 26 AI writing patterns while keeping user voice) | MIT | [`humanizer/SKILL.md`](./humanizer/SKILL.md) |
| `leer-documentos` | Companion skill for `microsoft/markitdown` (`markitdown-mcp` / CLI) | MIT | [`leer-documentos/SKILL.md`](./leer-documentos/SKILL.md) |
| `skill-inspector` | `NVIDIA/SkillSpector` (requires `skillspector` CLI: `pip install 'skillspector[mcp] @ git+https://github.com/NVIDIA/SkillSpector.git'`) | Apache-2.0 | [`skill-inspector/SKILL.md`](./skill-inspector/SKILL.md) |

## 5. `obra/superpowers` Software Engineering Workflow Suite (15, MIT)

Portable copy of all 15 modular skills from [`obra/superpowers`](https://github.com/obra/superpowers):

| Skill | Purpose | Path |
|---|---|---|
| `brainstorming` | Socratic design refinement before implementation | [`brainstorming/SKILL.md`](./brainstorming/SKILL.md) |
| `writing-plans` | Detailed bite-sized implementation plans | [`writing-plans/SKILL.md`](./writing-plans/SKILL.md) |
| `executing-plans` | Inline plan execution with checkpoints | [`executing-plans/SKILL.md`](./executing-plans/SKILL.md) |
| `subagent-driven-development` | Per-task subagent execution + two-stage review | [`subagent-driven-development/SKILL.md`](./subagent-driven-development/SKILL.md) |
| `dispatching-parallel-agents` | Concurrent independent subagent workflows | [`dispatching-parallel-agents/SKILL.md`](./dispatching-parallel-agents/SKILL.md) |
| `test-driven-development` | Strict RED-GREEN-REFACTOR TDD loop | [`test-driven-development/SKILL.md`](./test-driven-development/SKILL.md) |
| `systematic-debugging` | 4-phase root-cause debugging workflow | [`systematic-debugging/SKILL.md`](./systematic-debugging/SKILL.md) |
| `verification-before-completion` | Fresh verification evidence before claiming success | [`verification-before-completion/SKILL.md`](./verification-before-completion/SKILL.md) |
| `requesting-code-review` | Pre-merge / inter-task review checklist | [`requesting-code-review/SKILL.md`](./requesting-code-review/SKILL.md) |
| `receiving-code-review` | Rigorous technical handling of review feedback | [`receiving-code-review/SKILL.md`](./receiving-code-review/SKILL.md) |
| `using-git-worktrees` | Isolated git worktree branch setup | [`using-git-worktrees/SKILL.md`](./using-git-worktrees/SKILL.md) |
| `finishing-a-development-branch` | Post-test branch integration options | [`finishing-a-development-branch/SKILL.md`](./finishing-a-development-branch/SKILL.md) |
| `using-superpowers` | Skill discovery & activation bootstrap | [`using-superpowers/SKILL.md`](./using-superpowers/SKILL.md) |
| `writing-skills` | Authoring and verifying new agent skills | [`writing-skills/SKILL.md`](./writing-skills/SKILL.md) |
| `diagnosing-superpowers` | Session diagnostics & bundle reporting | [`diagnosing-superpowers/SKILL.md`](./diagnosing-superpowers/SKILL.md) |

## 6. Recommended Third-Party / Upstream Skills (Install from Source)

To keep this repository clean and respect upstream licenses, install these companion suites directly from their maintainers rather than vendoring copies:

- **Gentle AI harness & engineering discipline (15 skills, Apache-2.0/MIT):** `gentleman-programming` (`gentle-ai`, `gentle-design`, `gentle-ui-design`, `gentle-ai-tui-design`, `judgment-day`, `rdd-defect-workflow`, `branch-pr`, `chained-pr`, `cognitive-doc-design`, `comment-writer`, `issue-creation`, `work-unit-commits`, `skill-creator`, `skill-improver`, `skill-registry`).
- **Git workflow & semantic releases:** `addyosmani/agent-skills` (`git-workflow-and-versioning`).
- **Reverse engineering:** `morluto/rea` (`reverse-engineer-anything`).
- **Product & UI catalogs:** `ui-ux-pro-max`, `agile-product-owner`, `product-manager-toolkit`.
