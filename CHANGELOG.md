# Changelog — DioptraEngine

Formato: una sección por versión publicada (`git tag vX.Y.Z`; el binario se compila con
`./scripts/check.ps1 -Version vX.Y.Z`). Lo más reciente arriba.

## v1.4.1 — 2026-11-30

### Catálogo de Skills Ampliado (43) y Fixture de Pruebas sin Datos de Máquina
- **43 skills en `integrations/skills/`:** se suman llm-council, hallmark, humanizer, skill-inspector, leer-documentos y el paquete obra/superpowers (brainstorming, systematic-debugging, test-driven-development, writing-plans, verification-before-completion, entre otras). El instalador portable de Genius las instala junto a las de Genius (gana Genius si el nombre coincide).
- **Pruebas sin datos de la máquina del autor:** `internal/server/guard_test.go` usa el host de ejemplo `dioptra-1-4-1-bh.example.ts.net` en lugar del nombre Tailscale real. Mismo comportamiento probado.
- Versión por defecto del binario: `v1.4.1`.

## v1.4.0 — 2026-11-29

### Seguridad Local con Token y Lienzo con Flujo de Diseño (Intenciones, Notas, Entregas y «Comparar»)
- **Token local para escrituras y `/mcp`:**
  - `dioptra serve` crea antes de escuchar un token aleatorio en `~/.dioptra/token` (32 bytes hex, permisos solo del usuario; DACL restringida en Windows) y lo regenera si está vacío o corrupto.
  - Todas las escrituras HTTP (`POST`/`PUT`/`PATCH`/`DELETE`) y `/mcp` exigen `X-Dioptra-Token: <token>` (o `Authorization: Bearer <token>`); sin token o con token incorrecto → `401 invalid_token` sin efectos. Las lecturas y `GET /api/health` siguen abiertas.
  - El puente stdio `dioptra mcp` y la UI servida por el daemon lo envían solos (la UI lo recibe por `<meta name="dioptra-token">`, sin script inline): los clientes MCP por comando no cambian nada.
  - Un cliente HTTP propio lee `~/.dioptra/token` y lo manda en la cabecera `X-Dioptra-Token` en cada escritura o llamada a `/mcp`.
- **Lienzo sin CORS `*`:** los recursos del lienzo ya no responden `Access-Control-Allow-Origin: *`; las pantallas cargan módulos, fuentes e imágenes desde la ruta con clave aleatoria `/canvas-assets/{key}/` (`ACAO: null` solo para subrecursos con `Origin: null`). Una pantalla abierta en pestaña aparte corre en `sandbox` (`DesignCanvasCSP`) y no puede leer `/` ni el token. Los errores HTTP del lienzo ya no exponen texto interno (se registran en el log).
- **Lienzo con flujo de diseño estilo Gentle:**
  - Intención por comentario — **Directiva / Pregunta / Cambio / Nota** (`intent`, por defecto `change`) —, con pines de color y letra por intención y filtros Abiertos/Aplicados/Resueltos/Todos + chips de intención.
  - Nota de resolución visible junto al pin (una línea, ≤500 caracteres, se borra al reabrir; se guardan `resolvedAt`/`resolvedBy`) y resolución en lote.
  - Entregas por pantalla `sent` / `in_progress` / `implemented` con nota ≤1000 y `preview_url` solo http(s) loopback; insignia de estado por pantalla y evento SSE `canvas_handoff_updated`.
  - Panel **«Comparar»** lado a lado: pantalla del lienzo vs la app en `preview_url` (CSP `frame-src` solo loopback).
  - MCP: nueva herramienta `canvas_handoff`, `canvas_resolve_feedback` acepta `ids[]` (se conserva `annotation_id`) y `canvas_get_feedback` filtra por `intent`. HTTP: `POST …/annotations/resolve` y `GET/PUT /api/canvases/{p}/{c}/handoffs`.
- **Migración `9`:** columnas `intent`/`resolved_at`/`resolved_by`/`part_id` en anotaciones, `chosen_board`/`asset_key` en lienzos y tabla `canvas_handoffs`; compatible con bases v8 sin pérdida de datos. Nota de downgrade: un lienzo registrado por v1.3.2 sobre una base v9 recibe su clave al abrirse.
- **Integración Gentle Shell:** extensión `integrations/gentle-shell/dioptra-goal-close.ts` reparada (sin BOM, acentos UTF-8 correctos y `tool: 'Gentle Shell'`).
- **Notas de actualización:**
  - Reiniciar el daemon (`:7474`) tras actualizar el binario.
  - Los clientes HTTP de terceros que escriben o usan `/mcp` necesitan el token (`X-Dioptra-Token`).
  - Una nota de resolución con estado `open` ahora responde `400`.
  - `[::1]` no se puede usar en `frame-src` (CSP no admite hosts IPv6): para «Comparar» use `localhost` o `127.0.0.1`.

## v1.3.2 — 2026-11-27

### Organización por Defecto «Hoy», Menú `⋯` en Carpetas/Subcarpetas, Protección de Foco y Rendimiento
- **Vista por Defecto «Hoy» (Conservando 100% del Historial):**
  - `<dx-timeline>` muestra por defecto lo trabajado hoy (`[Hoy · N]` vs `[Historial · Total]`), manteniendo intactos todos los archivos `.md` y filas SQLite de fechas anteriores.
  - Al escribir una búsqueda, consulta automáticamente sobre todo el historial para hallar reportes previos sin pasos extra.
- **Menú `⋯` en Cada Carpeta y Subcarpeta (`dx-ws` y `dx-subws`):**
  - **Ordenar por fechas:** `↓ Más recientes primero` o `↑ Más antiguos primero`, más alcance temporal por carpeta (`Según vista global`, `Mostrar todas las fechas` o `Solo trabajados hoy`).
  - **Descartar carpeta / subcarpeta (no destructivo):** oculta cualquier workspace o sub-equipo de la barra lateral sin borrar archivos en disco, con barra inferior de restauración en 1 clic.
  - Posicionamiento `100%` compatible con `MainCSP` (`style-src 'self'`, cero atributos `style=""` inline mediante `CSSStyleSheet.replaceSync`).
- **Cero Robo de Foco + Toast con Acción + Tarjetas Brillantes sin Revisar:**
  - Al llegar un reporte nuevo o actualizado por SSE/sync mientras lees otro documento, Dioptra **ya no cambia automáticamente de pantalla**: muestra un Toast interactivo con botón **`Abrir →` / `Ver cambios →`** (con pausa al pasar el cursor) e ilumina con brillo dorado Reliquia (`NUEVO` / `REV N` + contador por carpeta) las tarjetas pendientes hasta que las abras o marques como revisadas.
- **Optimizaciones de Rendimiento Backend y Frontend:**
  - **SQLite WAL + Migración `8`:** `synchronous=NORMAL`, `temp_store=MEMORY`, `cache_size=-16000`, índices cubrientes (`idx_reports_disksync`, `idx_reports_projects_cover`, `idx_reports_activity_sort`) y `ListProjects` con CTE `ROW_NUMBER()` `O(R)` sin subconsultas correlacionadas.
  - **Cero doble trabajo y `gzip` con `sync.Pool`:** `GetEnvelopeJSON` evita `Unmarshal+Marshal` en `GET /api/reports/{id}`, compresión `gzip` (`BestSpeed`) para JSON y assets JS/CSS (`mermaid.min.js` `2.75 MB` → `~820 KB`), `ConvertMarkdownStructure` elimina doble ejecución de D2/Chroma en `GuardExternalEnvelope`/`Synthesize`, caché `sync.Map` de lexers Chroma y cachés `(mtime, size)` en `/api/sessions` (cero `2N-4N` consultas SQLite por poll).
  - **UI reactiva ligera:** singletons `Intl.DateTimeFormat`, actualización `O(1)` de `activeId` en sitio, listeners globales diferidos en `<dx-share-menu>` y sincronización `sse_status` multi-pestaña por `BroadcastChannel`.
- **Identidad visual, GROMA v1 y catálogo de skills (PR #1):**
  - Favicon SVG del ojo Dioptra con parpadeo sutil (`ui/favicon.svg`, `dioptra-sigil.js`) e inyección inline en bundles HTML autónomos (`internal/export/bundle.go`).
  - Especificación sanitizada GROMA v1 Porcelana & Cristal + lienzo UX de 13 pantallas (`design/groma/SPEC.md`, `design/canvas/groma-portal-v1/`) y respaldo de 15 skills cross-tool (`integrations/skills/`).

## v1.3.1 — 2026-11-26

### Compartir Selectivo de Solo Ícono y Ampliación Híbrida de `free-canvas` (`8 MiB` + `font-src 'self'` + Auto-Rescate)
- **Límite Unificado de `8 MiB` + Fuentes Locales `0 KB` en `free-canvas`:**
  - `MaxCanvasHTMLBytes` sube de `1 MiB` (`validator.go`) y `200 KB` (`shared.js` en bundles offline) a **`8 MiB`** (alineado con `MaxStaticAssetBytes`), extrayendo siempre el HTML hacia `canvas_blocks` (`/canvas/{docId}/{blockId}`) para mantener ligero `envelope_json`; si un artefacto supera `8 MiB`, muestra un resumen compacto sin volcar base64 crudo.
  - `CanvasIsolatedCSP` habilita `font-src 'self' data:` para que `Poppins` y `JetBrains Mono` carguen nativamente desde `/fonts/` sin inflar el HTML con `@font-face` base64.
  - Auto-rescate idempotente al abrir SQLite (`rescueOversizeDegradedCanvases`) que restaura automáticamente reportes previos degradados por el tope de `1 MiB` (como `r_ac5055c34bbe`).
- **Botón `icon-only` sin texto (`<dx-share-menu icon-only>`):**
  - Integrado directamente en la barra flotante de **Diagramas (`<dx-diagram-block>`)**, en **Láminas individuales de Lienzos (`<dx-design-canvas>`, `?board=<file>`)**, en **Lienzos embebidos (`<dx-free-canvas>`)** y en el encabezado de **Secciones desplegables (`<dx-collapsible-section>`)** sin abrir/cerrar el `<details>` al hacer clic.
  - Popover en **Top Layer (`popover="manual"` + `CSSStyleSheet.replaceSync`)** que escapa cualquier contenedor `overflow: hidden` manteniendo `0` atributos `style=""` inline (`MainCSP` intacta).
- **Exportación de Solo Contenido (`?block=<path>` y `ScopeEnvelopeToBlockPath`):**
  - Al compartir desde el encabezado de una **sección desplegable**, exporta **únicamente su contenido interno (`blocks[]`)** sin el resto del reporte ni el marco colapsable exterior (Rich Clipboard Confluence/Docs, `.pptx`, `.html` autónomo, impresión aislada `@media print` y `publishers.json`).
  - Al compartir desde un **diagrama**, ofrece además **Copiar imagen PNG 2× Retina al portapapeles** (`ClipboardItem image/png` para pegar directo en Docs/Slides/Confluence/Chat), **Descargar PNG 2× HD**, **Descargar SVG vectorial** con paleta Dioptra embebida, **`.pptx` de 1 lámina**, **`.html` autónomo** y envío vía **`publishers.json`**.

## v1.3.0 — 2026-11-26

### «Dioptra Share Hub» 100% Agnóstico de Motores Externos (`0` SDKs · `CGO_ENABLED=0`)
- **Botón y Popover Unificado `Compartir` (`<dx-share-menu>`):** disponible en reportes y en el visor de Lienzos (`100%` compatible con `MainCSP`, cero `style=""` inline) con redacción automática de secretos y rutas (`e2e.RedactText`) y exclusión estricta de `/api/source` y `roots.json`.
- **4 Formatos Portables Universales:**
  1. **PDF Editorial Vectorial (`@media print`):** desbloquea `100dvh`/`overflow: hidden` en Light DOM y en los `9` Custom Elements con Shadow DOM, elimina `filter: drop-shadow` bitmap, aplica paleta editorial clara sobre papel y auto-expande secciones colapsables en `beforeprint`.
  2. **Generador `.pptx` Nativo OOXML con `.mp4` Embebido (`internal/export/pptx.go`):** escrito en Go puro (`archive/zip` + `encoding/xml` + `image/png`) para reportes y lienzos 16:9 con KPIs, tablas editables DrawingML (`<a:tbl>`) y empaquetado de video `ppt/media/mediaN.mp4` compatible con **Google Slides (Drive)**, **Confluence** y **PowerPoint**.
  3. **Copiar Rico para Confluence y Google Docs (`internal/export/clipboard.go`):** escribe `ClipboardItem` dual (`text/html` semántico con estilos inline + diagramas SVG data-URI y `text/plain` GFM) para pegar documentos enteros en 1 clic sin adjuntos.
  4. **Bundles Autónomos Offline (`internal/export/bundle.go`):** `.html` único con `data-dx-mode="preview"` (`srcdoc` offline + `mermaid.min.js` condicional) para reportes y `.zip` autocontenido con contención `EvalSymlinks` para Lienzos multipantalla.
- **Conector Declarativo Universal (`~/.dioptra/publishers.json` + `dioptra publishers`):** soporta exclusivamente 3 primitivos neutros pre-declarados localmente (`folder` para unidades sincronizadas como *Google Drive Desktop* / *OneDrive*, `webhook` multipart con `HMAC-SHA256` y guardia anti-SSRF, y `command` vía `exec.CommandContext` sin shell), más recetas opcionales de referencia en `integrations/publishers/`.

### Correcciones en MCP y Visor de Evidencias
- **Esquema MCP de Anotaciones (`B-DIOPTRA-01`):** `CanvasAnnotation.Geometry` pasa de `json.RawMessage` (`[]byte`) a `map[string]any` no-nulo, resolviendo la validación de salida en `canvas_get_feedback` y `canvas_resolve_feedback` con trazos `highlight`.
- **Referencias Multi-Archivo, Rangos y Sub-Equipos en `<dx-evidence>` (`B-DIOPTRA-02`):** `inferColumnType` usa `refCellExactRe` anclado; `parseRefValue` y `DxDataTable` soportan múltiples referencias por celda, backticks y rangos (`:172-228` / `#L172-L228`) resaltando el bloque completo sin caer en el fallback `:1`; y `GET /api/source` resuelve automáticamente aliases y sub-equipos hacia la raíz registrada de su workspace padre.

## v1.2.2 — 2026-11-23

- **Registros acotados de actividad en `<dx-sessions>`:** `/api/sessions` lee el campo opcional `activity` (hasta 6 entradas acotadas por sesión) desde `gentle-shell.agent-status/v1` y la barra lateral muestra en vivo qué subagente o proceso en segundo plano corre en cada terminal de Genius Shell.
- **Salud con versión (`/api/health`):** expone `"version"` para introspección directa desde `/presentation` y clientes locales.
- **Skills canónicas de lienzo y equipo (`37cea0e`):** nuevas skills `arquitectura-lienzo-ux` (plano estructural agnóstico al estilo) y `dioptra-design-canvas` (protocolo MCP + visor), más actualización de `trabajo-en-equipo` (rol `ux`) y `dioptra-report-writer` (diagramas v1.2).
- **Incluye `v1.2.1` (`664d744`):** `DesignCanvasCSP` permite Google Fonts (`fonts.googleapis.com` / `fonts.gstatic.com`) e imágenes `https:` manteniendo `connect-src 'none'` y `<iframe sandbox="allow-scripts">`.

## v1.2.0 — 2026-11-23

### Workspaces jerárquicos y Sync interactivo de duplicados
- **Jerarquía `Workspace → Sub-equipos`:** tabla `workspace_groups` (SQLite v6) para anidar sub-equipos (p. ej. `tsugi-backend`, `tsugi-mobile`, `tsugi-db`, `tsugi-ux`) dentro de un workspace padre plegable manteniendo cada tablero independiente.
- **Sync de duplicados bajo demanda:** herramientas MCP `workspace_audit` / `workspace_organize` y CLI `dioptra db audit` / `dioptra db group` que detectan duplicados ortográficos (`SnapProof` ↔ `snapshooter`, `genius-shell` ↔ `GeniusShell`) y sub-equipos, recordando pares marcados como independientes (`workspace_audit_ignores`).
- **Barra lateral unificada:** `<dx-timeline>` resuelve aliases y agrupa sub-equipos en vivo vía `/api/projects` + SSE `workspaces_updated`.

### Sesiones de Genius Shell ubicables (`<dx-sessions>`)
- Cada sesión abierta de Genius Shell ahora es clickeable para filtrar y abrir su workspace en Dioptra, resuelve aliases / `roots.json` / workspace padre y recupera el título real de la sesión cuando está en espera (`idle`).

### Diagramas siempre renderizados
- Parser Mermaid→D2 ampliado: operador `&` (`A --> B & C`), subgrafos anidados, `direction`, `stateDiagram-v2`, `erDiagram`, `classDiagram`, `Note`/`alt`/`loop` en `sequenceDiagram` y cajas ASCII en fences de texto.
- Fallback local *lazy* de Mermaid JS (`/vendor/mermaid.min.js`, 0 KB en carga inicial, CSP `script-src 'self'`, estilos adoptados vía `CSSStyleSheet`) para el resto de diagramas (`gantt`, `pie`, `mindmap`, etc.): ningún diagrama Mermaid vuelve a quedar en texto plano.

### Lienzos multipantalla opt-in + Comentarios y Marcador (`T1`)
- Registro opt-in de lienzos locales (`design_canvases`, SQLite v7) servidos con aislamiento estricto (`DesignCanvasCSP`, `connect-src 'none'`, `EvalSymlinks` contención, `<iframe sandbox="allow-scripts">`).
- Visor modal **88–90% de pantalla** (`<dx-design-canvas>`) con modo **Lienzo** (zoom, pestañas de versión, notas) y modo **Prototipo interactivo** navegable.
- **Capa de anotaciones visuales (`canvas-annotator.js`):** herramientas **Pin**, **Caja** y **Marcador** en coordenadas normalizadas `0..1` + sonda DOM de solo lectura vía `postMessage` (`dxProbePoint`), panel lateral de hilos y herramientas MCP `canvas_register`, `canvas_list`, `canvas_get_feedback`, `canvas_resolve_feedback`.
- **Rol nativo `ux`** en el tablero multiagente (`dev`, `tester`, `po`, `ux`, `moderador`).

## v1.1.0 — 2026-11-21

### Tablero de equipo (Dev · Tester · PO)
- Tablero por proyecto con el rol de cada agente y la tarea que le toca.
- **Moderador contra alucinaciones entre agentes:**
  - revisa evidencias (comando, `archivo:línea`, enlace);
  - detecta decisiones en conflicto, rebotes y acaparamiento;
  - solo él usa «verificado» y «alerta».
- La conversación del equipo es visible: decisiones, preguntas abiertas y el reporte «Chat del equipo».
- **Tus aprobaciones:**
  - En modo manual (por defecto), una tarea aprobada por el PO espera tu casilla en el visor.
  - El modo automático solo lo activas tú.
  - Ningún agente puede firmar como el usuario.
- **Menos ruido del moderador:**
  - las preguntas de tareas ya cerradas no alertan;
  - «estancada» solo se marca si el resto del tablero siguió avanzando sin esa tarea.

### Observador E2E (v1)
- Documenta pruebas de punta a punta a partir de un HAR y publica su reporte en vivo.

### CLI
- `dioptra start`: deja el demonio corriendo en segundo plano y termina.
- `dioptra autostart on | off | status`: arranque al iniciar sesión en Windows, sin ventana y sin permisos de administrador. El `doctor` muestra su estado.

### Mantenimiento
- `store.go` partido por responsabilidad (F7).
