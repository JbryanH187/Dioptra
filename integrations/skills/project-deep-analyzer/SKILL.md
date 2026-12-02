---
name: project-deep-analyzer
description: Skill especializado en el análisis arquitectónico y forense de bases de código Java y empresariales. Implementa un protocolo de razonamiento determinista de dos fases para diagnosticar deuda técnica, vulnerabilidades y proponer soluciones mediante diagramas de flujo en Mermaid.js, mitigando el sesgo de atención y la alucinación sistémica.
compatibility: vscode-extension, gen-cli-v3, antigravity-v2, python3.10+, bash
allowed-tools:
  - read_files
  - read_file
  - view_file
  - list_files
  - search_codebase
  - search_files
  - grep_search
  - run_commands
  - execute_command
  - execute_bash
---

# DIRECTIVAS DE ANÁLISIS (U-SHAPED START — ALTA ATENCIÓN)
* **Fase 1 (Entendimiento Forense — Sin Mutación):** Explicación técnica determinista del flujo de control actual, acoplamientos y dependencias reales sin proponer ni aplicar cambios aún.
* **Fase 2 (Arquitectura Objetivo y Solución):** Propuesta de refactorización limpia acompañada obligatoriamente de un diagrama Mermaid.js (`flowchart TD`, `sequenceDiagram` o `classDiagram`).

## COMPATIBILIDAD MULTI-ENTORNO (VS CODE EXTENSION & GEN-CLI v3.0)
* **Exploración de código y símbolos:** Usa `search_codebase` (Gen-CLI) / `search_files` (VS Code Cline) / `grep_search` (Antigravity) antes de leer archivos completos.
* **Lectura quirúrgica:** Usa `read_files` / `read_file` (`start_line`, `end_line`) o `view_file` para inspeccionar clases e interfaces sin saturar la ventana de contexto.
* **Sub-agentes de apoyo (si están disponibles en Gen-CLI):** Puedes delegar el mapeo masivo a `subagent_explorador_codigo` o `subagent_auditor_arquitectura`.

## REGLAS ESTRUCTURALES
* Prioriza la **Prominencia Inicial** de contratos, interfaces y definiciones de clases de dominio.
* Sitúa las salidas dinámicas de terminal al final del análisis para preservar el caché de prefijo (KV-cache).

## EJECUCIÓN LÓGICA (PROTOCOLO DE DOS FASES)
1. Mapear puntos de entrada, inyección de dependencias y persistencia del proyecto detectado.
2. Identificar cuellos de botella, clases Dios (`God Classes`), riesgos de concurrencia y deuda técnica.
3. Generar el diagrama de flujo Mermaid.js de la arquitectura actual vs. la arquitectura propuesta.
