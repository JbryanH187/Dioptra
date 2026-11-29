---
name: empaquetado-y-tareas-pesadas
description: Reglas operativas para crear archivos ZIP/tar, respaldos portables o auditorías masivas de archivos en Windows/Linux sin colgar PowerShell ni multiplicar copias por symlinks.
---

# Empaquetado y tareas pesadas

Cuando el usuario pida empaquetar, comprimir (`.zip`, `.tar`), crear un respaldo portable o inventariar carpetas grandes:

## 1. Medir antes de empaquetar (preflight obligatorio)
- Antes de comprimir, cuenta **archivos y tamaño total en MB** (excluyendo `.git`, `node_modules`, `.pnpm`, `dist`, `build`, `bin`, `obj` por defecto salvo petición expresa).
- Si la carpeta supera **20,000 archivos** o **200 MB**, avisa al usuario con el conteo real y propón excluir `node_modules`/cachés antes de continuar.

## 2. Nunca desreferenciar symlinks sobre `node_modules` / `.pnpm`
- **No uses `tar -L`** ni copias que sigan symlinks dentro de `node_modules` o `.pnpm`: multiplican el tamaño y el número de archivos 5–10× y pueden crear ciclos.
- Usa lista blanca explícita de rutas o excluye patrones (`--exclude=node_modules --exclude=.git --exclude=*.tmp`) y conserva dependencias con lockfiles (`package-lock.json` / `pnpm-lock.yaml`).

## 3. Un solo script con progreso en `bash_background`, fuera de OneDrive
- Escribe el paquete destino fuera de carpetas sincronizadas por OneDrive (ej. `%USERPROFILE%\Downloads` o `%TEMP%`) para evitar bloqueos de sincronización.
- Para tareas que tarden más de ~15 s, lánzalas con **un solo script** vía `bash_background(action: 'start')` que imprima avance periódico y consulta con `bash_background(action: 'output')`.
- **Nunca** hagas bucles `for`/`while` con `Start-Sleep`/`sleep` en `run_commands` para esperar un proceso.

## 4. Verificación rápida en Windows (sin `Group-Object` masivo)
- En PowerShell 5.1, **nunca** uses `Group-Object` sobre `> 5,000` entradas (complejidad cuadrática, congela la CPU).
- Para auditar un `.zip` grande o detectar duplicados/secretos, usa `node -e` (o un `Hashtable`/`HashSet` en memoria en PowerShell) con lectura en streaming y tiempo acotado.
