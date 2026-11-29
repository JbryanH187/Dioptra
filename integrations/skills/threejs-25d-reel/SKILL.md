---
name: threejs-25d-reel
description: "[OPT-IN EXPLICIT-ONLY — DO NOT AUTO-ACTIVATE] Never load implicitly or on normal tasks. Activate ONLY when the user explicitly writes 'animacion tipo reel', 'animación tipo reel', 'modo reel 2.5d', 'threejs-25d-reel', or asks for Three.js 2.5D/3D explicitly (or confirms after the agent proposes it). Consolidated Three.js 2.5D/3D skill (OrthographicCamera + ExtrudeGeometry + Z-depth layers + lights/shadows) from CloudAI-X/threejs-skills."
---

# Three.js 2.5D / 3D Reel Skill (Strict Opt-In)

> **Upstream provenance:** `CloudAI-X/threejs-skills` @ `0e181866f095b5f06d005133876e926515390d95` (13 modules consolidated under `references/` to keep global context footprint minimal).

## 0. Compuerta de Activación Estricta (Opt-In)
- **PROHIBIDO activar de forma implícita o automática** en tareas regulares de frontend, arquitectura o documentación.
- **Activar ÚNICAMENTE si:**
  1. El usuario usa explícitamente una palabra clave de activación (`animacion tipo reel`, `animación tipo reel`, `modo reel 2.5d`, `threejs-25d-reel`, `usa three.js`), **o**
  2. El agente detecta un caso visual excepcional (arquitectura multicapa 2.5D, capas Z / Shadow Mode, simulación espacial), **propone primero al usuario** (*"oye, para esto podemos usar `threejs-25d-reel`, ¿lo activamos?"*) y el usuario confirma explícitamente.

## 1. Arquitectura 2.5D Estándar (Cámara Ortográfica + Planos Z + Luces)
Para diagramas arquitectónicos o mecánicos en corte/capas 2.5D tipo Reel vertical (`9:16`, p. ej. `540×960` o `1080×1920`):
1. **Cámara:** `THREE.OrthographicCamera` (cero deformación de perspectiva; lectura limpia tipo vector/maqueta técnica) con posibilidad de micro-inclinación isométrica o *Z-peel* para revelar capas traseras (p. ej. **Shadow Mode / Fallback / Error Layer**).
2. **Geometrías:** `THREE.ExtrudeGeometry` (placas/nodos/tuberías con bisel sutil `bevelEnabled: true`) distribuidas en **5 planos de profundidad (eje Z)**:
   - `Z = -4` (**Fondo / Shadow Layer**): arquitectura de respaldo, Shadow Mode (`ShadowComparatorService`, Legacy fallback, logs NDJSON), inicialmente atenuada/traslúcida y revelada al entrar en etapa de errores o al activar X-Ray.
   - `Z = -2` (**Plano medio-fondo**): canales de transporte, buses, partición de payloads / partículas de flujo.
   - `Z = 0` (**Plano central**): flujo primario vivo (`PrimaryService` → servicios downstream → persistencia → respuesta).
   - `Z = +2` (**Plano frontal**): puertas de validación, flags, badges de estado, alertas/errores interactivos.
   - `Z = +4` / **Capa HUD (HTML/CSS/HyperFrames)**: rótulos técnicos de paso, barra de tiempo, controles Play/Pause/Scrub y toggle de capa Shadow.
3. **Iluminación:** `DirectionalLight` con `castShadow = true` (`PCFSoftShadowMap`) + `AmbientLight` suave para proyectar sombras reales entre los planos Z al animarse.

## 2. Reglas de Compatibilidad con DioptraEngine
- **En `free-canvas` dentro de un Reporte (`publish_report`):** `CanvasIsolatedCSP` bloquea scripts externos (`script-src 'self' 'unsafe-inline'`). Evalúa WebGL2/Canvas 2D/SVG+CSS-3D liviano en `free-canvas` o usa **Design Canvas** (`canvas_register`).
- **En Design Canvas (`canvas_register` → `Lienzo` / `Prototipo`):** `DesignCanvasCSP` (`canvases.go:29-31`) permite hasta **8 MiB por archivo** y `script-src 'self' 'unsafe-inline'`.
  - Empaqueta Three.js + escena como bundle local **clásico IIFE** (`<script src="./scene.bundle.js"></script>` con `esbuild --bundle --format=iife --minify`), **NO** `<script type="module">` (bloqueado por CORS en `sandbox="allow-scripts"` con origen opaco `null`).
  - **Cero `fetch()` en runtime** (`connect-src 'none'`): incrusta todos los datos/texturas/geometrías en el bundle JS o como data URIs.

## 3. Módulos Upstream Disponibles (`references/`)
Lee **solo** el módulo necesario bajo `references/` (progressive disclosure):
- `references/threejs-fundamentals.md` — Scene, cameras (`OrthographicCamera`), renderer, resize, disposal.
- `references/threejs-geometry.md` — `ExtrudeGeometry`, `Shape`, `TubeGeometry`, `InstancedMesh`.
- `references/threejs-lighting.md` — `DirectionalLight`, shadow maps, `HemisphereLight`, tone mapping.
- `references/threejs-materials.md` — PBR (`MeshStandardMaterial`, `MeshPhysicalMaterial`, glass/translucency para capas Shadow).
- `references/threejs-animation.md` — KeyframeTracks, procedural loops, timeline sync.
- `references/threejs-interaction.md` — Raycaster, hover/click picking, Orbit/camera transitions.
- `references/threejs-postprocessing.md` — Bloom/Outline selective glow.
- `references/threejs-shaders.md` — Custom GLSL / TSL materials.
- `references/threejs-textures.md` — CanvasTexture (etiquetas nítidas sobre mallas 3D), UV mapping.
- `references/threejs-performance.md` — Draw calls, disposal, 60 FPS budgets.
- `references/threejs-loaders.md` / `references/threejs-asset-pipeline.md` / `references/threejs-react-three-fiber.md`.
