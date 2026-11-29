---
name: gsap-motion-reel
description: "[OPT-IN EXPLICIT-ONLY — DO NOT AUTO-ACTIVATE] Never load implicitly or on normal tasks. Activate ONLY when the user explicitly writes 'animacion tipo reel', 'animación tipo reel', 'modo reel 2.5d', 'gsap-motion-reel', or asks for GSAP explicitly (or confirms after the agent proposes it). Consolidated GSAP animation/SVG/2.5D kinematics skill from greensock/gsap-skills."
---

# GSAP Motion & 2.5D SVG/Canvas Skill (Strict Opt-In)

> **Upstream provenance:** `greensock/gsap-skills` @ `aed9cfd3277740755f6bfc1155c7aa645403b760` (8 modules + `llms.txt` consolidated under `references/`).

## 0. Compuerta de Activación Estricta (Opt-In)
- **PROHIBIDO activar de forma implícita o automática** en tareas regulares de frontend, UI o reportes estándar.
- **Activar ÚNICAMENTE si:**
  1. El usuario usa explícitamente una palabra clave de activación (`animacion tipo reel`, `animación tipo reel`, `modo reel 2.5d`, `gsap-motion-reel`, `usa gsap`), **o**
  2. El agente detecta que una visualización narrativa compleja requiere timelines deterministas/cinemática SVG y **propone primero al usuario** (*"oye, podemos usar `gsap-motion-reel`, ¿lo activamos?"*) y el usuario confirma explícitamente.

## 1. Patrón 2.5D por Capas (SVG / HTML5 Canvas + GSAP Timeline)
- Construye la escena en capas separadas (capas traseras más oscuras/desenfocadas con `feDropShadow` y profundidad parallax; capa central iluminada; capa frontal con controles/rótulos).
- Usa **una única línea de tiempo maestra pausable y reproducible (`gsap.timeline({ paused: true })`)** para permitir:
  - Play / Pause / Step / Scrubber interactivo en Dioptra, y
  - Compatibilidad 100% directa con HyperFrames (`window.__timelines["main"] = tl`) si después se exporta a video MP4.
- Respeta siempre `gsap.matchMedia()` / `@media (prefers-reduced-motion: reduce)` y limpia en desmontaje con `gsap.context()`.

## 2. Reglas de Compatibilidad con DioptraEngine
- **En `free-canvas` (Reporte):** límite total **8 MiB** (`validator.go`), sin scripts externos (`CanvasIsolatedCSP`). `gsap.min.js` pesa ~72 KB: puede incrustarse inline si se necesita; si buscas aún más ligereza, evalúa `empty-library-animation-skill` (WAAPI 0 KB).
- **En Design Canvas (`canvas_register`):** permite hasta **8 MiB** y `<script src="./gsap.min.js"></script>` local en formato clásico UMD/IIFE (sin CDNs).

## 3. Módulos Upstream Disponibles (`references/`)
Lee **solo** el módulo requerido bajo `references/`:
- `references/llms.txt` — Índice rápido oficial de APIs GSAP.
- `references/gsap-core.md` — Tweens (`to`, `from`, `fromTo`, `set`), eases, staggers, properties.
- `references/gsap-timeline.md` — Secuenciación determinista, labels, position parameters, seeking.
- `references/gsap-plugins.md` — `MotionPathPlugin`, `DrawSVGPlugin`, `MorphSVGPlugin`, `Flip`.
- `references/gsap-performance.md` — GPU transforms, `force3D`, `quickTo`, cleanup.
- `references/gsap-utils.md` — `interpolate`, `mapRange`, `clamp`, `pipe`, `selector`.
- `references/gsap-scrolltrigger.md` / `references/gsap-frameworks.md` / `references/gsap-react.md`.
