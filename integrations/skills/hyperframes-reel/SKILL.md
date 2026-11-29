---
name: hyperframes-reel
description: "[OPT-IN EXPLICIT-ONLY — DO NOT AUTO-ACTIVATE] Never load implicitly or on normal tasks. Activate ONLY when the user explicitly writes 'animacion tipo reel', 'animación tipo reel', 'modo reel 2.5d', 'hyperframes', or asks for HTML-to-video motion design/overlays explicitly (or confirms after the agent proposes it). Privacy-safe consolidated HyperFrames skill from heygen-com/hyperframes."
---

# HyperFrames Motion-as-Code & Technical Overlays Skill (Strict Opt-In)

> **Upstream provenance:** `heygen-com/hyperframes` @ `192c58b2e6035e789055c358d1e848f968e62531` (consolidated under `references/`).
> **Privacy Hardening:** Telemetry beacons (`npx hyperframes events`) are **STRICTLY DISABLED** in this installation. Never send telemetry or usage pings.

## 0. Compuerta de Activación Estricta (Opt-In)
- **PROHIBIDO activar de forma implícita o automática** en tareas cotidianas.
- **Activar ÚNICAMENTE si:**
  1. El usuario usa explícitamente una palabra clave (`animacion tipo reel`, `animación tipo reel`, `modo reel 2.5d`, `hyperframes`, `video tipo reel`), **o**
  2. El agente pregunta primero (*"oye, podemos usar `hyperframes-reel` para superponer rótulos técnicos o renderizar a video, ¿lo activamos?"*) y el usuario confirma.

## 1. Dos Modos de Uso
1. **Modo Overlay / HUD Interactivo para Dioptra (0 dependencias extra, funciona HOY):**
   - Aplica la doctrina de diseño y motion de HyperFrames (`references/motion-doctrine.md`, `references/overlays.md`, `references/captions.md`, `references/cut-the-curve.md`, `references/seam-craft.md`, `references/types/vertical.md`) para construir rótulos técnicos, badges de fase, flechas indicadoras, safe-zones (90% action-safe, 80% title-safe) y transiciones limpias sobre el canvas 2.5D en Dioptra.
2. **Modo Exportación a Video MP4 (`npx hyperframes render`):**
   - Requiere **Node.js v22+** y **FFmpeg** (verificar `Get-Command ffmpeg` o `which ffmpeg` antes de invocar `render`; si falta, avisar al usuario).
   - Contrato determinista: cada composición expone su timeline pausado en `window.__timelines["<id>"] = tl`; sin `Date.now()`, sin `Math.random()` sin semilla, sin `repeat: -1`, sin `fetch` de red en render.
   - Usa `--skip-skills` al inicializar (`npx hyperframes init <dir> --skip-skills`) y **nunca** ejecutes `npx hyperframes events`.

## 2. Contrato Esencial de Composición
1. Elementos temporizados: `class="clip"`, `data-start`, `data-duration` en segundos; duración total en raíz `data-duration`.
2. Cada escena registra `window.__timelines["<data-composition-id>"] = tl` (pausado).
3. No animar `display`/`visibility`/`autoAlpha` en `.clip` (animar un hijo); usar `transform`/`opacity`, nunca `left`/`top`/`width`/`height`.
4. Safe boxes: contenido dentro del **90% action-safe**, texto y rótulos clave dentro del **80% title-safe**.

## 3. Referencias Upstream Disponibles (`references/`)
Lee **solo** las necesarias bajo `references/`:
- `references/format.md` & `references/runtimes.md` — Atributos, escenas, GSAP, Three.js, Canvas.
- `references/motion.md` & `references/motion-doctrine.md` & `references/cut-the-curve.md` & `references/seam-craft.md` — Curvas, cortes, ritmo, continuidad visual.
- `references/overlays.md` & `references/captions.md` & `references/captions-overlay.md` — Rótulos técnicos, tarjetas, subtítulos.
- `references/types/vertical.md`, `references/types/3d.md`, `references/types/explainer.md`, `references/types/data.md` — Guías específicas por formato.
- `references/story.md`, `references/spec.md`, `references/storyboard.md`, `references/review.md`, `references/hyperframes-cli.md`.
