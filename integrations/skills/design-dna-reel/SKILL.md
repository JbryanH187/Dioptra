---
name: design-dna-reel
description: "[OPT-IN EXPLICIT-ONLY — DO NOT AUTO-ACTIVATE] Never load implicitly or on normal tasks. Activate ONLY when the user explicitly writes 'animacion tipo reel', 'animación tipo reel', 'modo reel 2.5d', 'design-dna', or asks for Design DNA extraction/visual-effects profiling explicitly (or confirms after the agent proposes it). Consolidated Design DNA skill from zanwei/design-dna."
---

# Design DNA — 3-Dimension Visual Effects & Style Skill (Strict Opt-In)

> **Upstream provenance:** `zanwei/design-dna` @ `593e39bc9e3652734653bd75544a333d7d43615e` (`references/schema.md`, `references/generation-guide.md`, `scripts/`).

## 0. Compuerta de Activación Estricta (Opt-In)
- **PROHIBIDO activar de forma implícita o automática** en tareas regulares de UI/frontend (para UI estándar usa `ui-ux-pro-max` / `gentle-ui-design`).
- **Activar ÚNICAMENTE si:**
  1. El usuario usa explícitamente una palabra clave (`animacion tipo reel`, `animación tipo reel`, `modo reel 2.5d`, `design-dna`, `design DNA`), **o**
  2. El agente propone primero (*"oye, podemos usar `design-dna-reel` para definir el perfil visual 2.5D/capas de profundidad, ¿lo activamos?"*) y el usuario confirma explícitamente.

## 1. Las 3 Dimensiones de Design DNA
1. **`design_system` (Medible):** tokens exactos (colores, tipografía, espaciado, layout, radios, elevación, motion). **En Dioptra `free-canvas`**, mapear obligatoriamente sobre los tokens CSS nativos `var(--token)` del contrato de Dioptra; en Design Canvas (`canvas_register`), usar la paleta definida del proyecto/tema.
2. **`design_style` (Cualitativo):** dirección estética (ej. infografía de ingeniería técnica / maqueta 2.5D estratificada con contraste entre plano primario iluminado y plano Shadow trasero oscurecido).
3. **`visual_effects` (Renderizado avanzado):** sombras por capas (`feDropShadow`), gradientes metálicos lineales/radiales, parallax por planos Z, WebGL/Three.js, Canvas 2D, partículas de tráfico de red, filtros selectivos y estados de fallo/alerta.

## 2. Fases y Referencias (`references/`)
- **Fase 1 (Estructura/Esquema):** leer `references/schema.md`.
- **Fase 2 (Análisis desde referencia):** si hay captura/imagen de referencia, medir paleta determinísticamente con `scripts/measure-colors.mjs` (o derivar de descripción + tokens Dioptra).
- **Fase 3 (Generación):** leer `references/generation-guide.md` y aplicar las 3 dimensiones eligiendo el nivel de tecnología adecuado (SVG/CSS/WAAPI → Canvas 2D/GSAP → Three.js/WebGL).
- **Verificación:** si existe paleta medida y captura generada, validar ΔE con `scripts/verify.mjs`.
