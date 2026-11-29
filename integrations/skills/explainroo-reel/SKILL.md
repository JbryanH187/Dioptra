---
name: explainroo-reel
description: "[OPT-IN EXPLICIT-ONLY — DO NOT AUTO-ACTIVATE] Never load implicitly or on normal tasks. Activate ONLY when the user explicitly writes 'animacion tipo reel', 'animación tipo reel', 'video explicativo reel', 'explainroo', or asks for a narrated MP4 explainer video explicitly (or confirms after the agent proposes it). Consolidated Explainroo skill from vincentsch/explainroo."
---

# Explainroo Narrated Explainer Video Skill (Strict Opt-In)

> **Upstream provenance:** `vincentsch/explainroo` @ `195f918a2dbecdda83e4f0741229a63fe2ab45e0`.

## 0. Compuerta de Activación Estricta (Opt-In)
- **PROHIBIDO activar de forma implícita o automática** en tareas regulares.
- **Activar ÚNICAMENTE si:**
  1. El usuario usa explícitamente una palabra clave (`animacion tipo reel`, `animación tipo reel`, `video explicativo reel`, `explainroo`), **o**
  2. El agente pregunta primero (*"oye, podemos usar `explainroo-reel` para generar un video explicativo narrado, ¿lo activamos?"*) y el usuario confirma explícitamente.

## 1. Prerrequisitos Locales (Verificar ANTES de ejecutar)
Explainroo genera MP4 narrado localmente (`script.md` + `scenes.js` → Kokoro TTS → Whisper word alignment → Chromium frames → FFmpeg MP4):
- **Node.js 20.11+**: requerido (verificar con `node -v`).
- **FFmpeg**: requerido obligatoriamente para ensamblar MP4. Verificar con `Get-Command ffmpeg` o `which ffmpeg`; si no está instalado, informar al usuario antes de ejecutar render.
- **Español (`language: "es"` en `video.json`) con voz local gratuita Kokoro**: requiere además **`espeak-ng`** instalado en el equipo (o usar voz grabada del usuario / servicio externo solo si el usuario lo autoriza explícitamente).
- **Privacidad y seguridad:** Nunca ejecutes `explainroo share` ni `explainroo publish` sin autorización explícita del usuario (suben archivos a servicios externos).

## 2. Flujo de Trabajo (`npx --yes explainroo`)
1. **Diagnóstico:** `npx --yes explainroo doctor --language es` (solo usar `--fetch` si el usuario autoriza descargar los modelos Kokoro/Whisper ~1.1 GB).
2. **Inicializar proyecto:** `npx --yes explainroo init videos/<nombre> --format vertical-short --theme studio --title "..."` (o `--size 16:9`). Configurar `"language": "es"`, `"watermark": false`, `"captions": "auto"` en `video.json`.
3. **Guion (`script.md`):** escribir hechos 100% verificados contra código/evidencia; nunca inventar métricas ni servicios.
4. **Voz y timestamps:** `npx --yes explainroo voice videos/<nombre>` y `npx --yes explainroo words videos/<nombre>`.
5. **Escenas (`scenes.js`):** una función por escena anclando cada nodo/flecha/capa visual a palabras exactas del guion o `[#marker]`.
6. **Verificación visual antes de render:** `check` → `still` → `sheet` → inspeccionar frames → `render` → `verify`.
7. **Docs puntuales bajo demanda:** `npx --yes explainroo docs <topic>` (`writing`, `pictures`, `scene-api`, `short-video`, `languages`, `troubleshooting`).
