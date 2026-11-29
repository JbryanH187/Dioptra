# Sistema de Diseño GROMA v1 «Porcelana & Cristal» — Especificación Oficial de la Plataforma Hermana

> **Rol en el ecosistema:** **GROMA** (`groma-portal`) es la plataforma hermana de **DioptraEngine** diseñada como **Portal de Publicación de Reportes y Visibilidad de Arquitectura para los equipos** en **Google Apps Script (`HtmlService`)**.
> **Referencia cruzada:** Dioptra v3 «Reliquia» (`design/reliquia/SPEC.md`, `ui/styles/tokens.css`, reporte Dioptra `r_bfe1b97f6c12`).
> **Fecha:** `2026-11-27` · **Versión:** `rev 1`

## Resumen de Métricas del Sistema

| Métrica del Sistema | Valor | Origen / Alcance |
|---|---|---|
| **Tokens Modo Claro (`:root`)** | `68 vars` | `TokensCss.html` (Porcelana Alabastro) |
| **Overrides Modo Oscuro** | `48 vars` | `[data-theme="dark"]` (Violeta Carbón) |
| **Tokens Modo Impresión** | `24 vars` | `@media print` (Salida PDF editorial) |
| **Animaciones y Física** | `6 seqs` | `2 CSS keyframes + transición iris + motor 2.5D rAF` |
| **Familias Tipográficas** | `3 familias` | `Marcellus + Plus Jakarta Sans + IBM Plex Mono` |
| **Blur / Glassmorphism** | `0 px` | `100% superficies opacas y limpias` |

> [!WARNING] Hallazgo crítico de identidad: GROMA v1 «Porcelana & Cristal» es un sistema hermano, NO un clon de Dioptra v3 «Reliquia»
> Mientras **Dioptra** (*Ocarina of Time*) se define por obsidiana abisal, pergamino cálido, metales cobre/bronce, chaflanes octagonales de 45° y contornos de tinta cel-shaded de `2px`, **GROMA** (*Skyward Sword · Ghirahim* + groma romana) se construye sobre **geometría estrictamente ortogonal de 90°**, superficies de porcelana alabastro (claro) y violeta carbón (oscuro), **dos ejes cromáticos perpendiculares** (Carmesí `#9E1B24` + Cristal Turquesa `#117A91`), filigrana en oro antiguo (`#C29132`), retícula de agrimensura `32×32px` y sombras aéreas suaves. **Nunca mezclar tokens, fuentes ni chaflanes de Dioptra dentro de Groma** para preservar intacta la identidad de ambas herramientas.

> [!NOTE] Separación de alcance: Portal de Publicación y Visibilidad de Arquitectura en Google Apps Script (`HtmlService`)
> El objetivo de esta especificación es blindar el lenguaje visual, los tokens, el emblema animado 2.5D, el cambio de tema circular y la UX orientada a **publicar reportes de Dioptra, sistemas, dependencias, flujos interactivos, diagramas C4, contratos OpenAPI y ADRs** para los equipos en un portal independiente en Light DOM + CSS puro sin frameworks (cero React, cero Tailwind, cero build step), directamente portable a plantillas `<?!= include(...) ?>` de Google Apps Script.

---

## 0. Matriz de Dualidad: Dioptra v3 «Reliquia» vs GROMA v1 «Porcelana & Cristal»

| Dimensión | Dioptra v3 «Reliquia» (Productor Local) | GROMA v1 «Porcelana & Cristal» (Portal Hermano) |
|---|---|---|
| **Propósito** | Motor local MCP + visor técnico de reportes, auditorías y lienzos de ingeniería | Portal corporativo en Google Apps Script para publicar reportes de Dioptra y visibilizar arquitectura a los equipos |
| **Referencia Estética** | *Ocarina of Time* + dioptra griega (códice mineral cel-shaded) | *Skyward Sword · Ghirahim* + groma romana (agrimensura ortogonal de precisión) |
| **Tema por Defecto** | Oscuro («Reliquia abisal» `#0B1017`) | Claro («Porcelana Alabastro» `#F7F5FA`) |
| **Tema Alterno** | Claro («Pergamino de piedra» `#EDE7D5`) | Oscuro («Violeta Carbón» `#110D19`) |
| **Geometría y Bordes** | Chaflanes octagonales de 45° (`4/7/10px`) + tinta `2px` + sombras duras `0 blur` | Ortogonal estricta de 90° (`border-radius: 0`) + bordes `1px` + escuadras doradas `9×9px` + sombras aéreas suaves |
| **Acentos Funcionales** | Cobre (`#D96B27`), Bronce (`#C88A36`), Oro (`#F4C430`) | Dos ejes perpendiculares: Carmesí (`#9E1B24`) + Cristal Turquesa (`#117A91`) + Oro antiguo (`#C29132`) |
| **Textura Ambiental** | Grano mineral `feTurbulence` (`0.03` / `0.018`) | Retícula de agrimensura `32×32px` (`--grid-dot`) |
| **Tipografía** | `Cinzel` + `Poppins` + `JetBrains Mono` | `Marcellus` + `Plus Jakarta Sans` + `IBM Plex Mono` |
| **Emblema Vivo** | `<dx-sigil>` (ojo Bellum con 5 tentáculos y parpadeo WAAPI) | `#svg-groma` (`window.GromaIcono` 2.5D con cruz de 4 brazos, 4 plomadas pendulares y 2 rayos perpendiculares) |
| **Rail Colapsado** | `72px` con numerales romanos `I`–`X` | `70px` con códigos de sistema de 2 letras (`CK`, `CS`, `IN`) |
| **Modo Presentación** | Popover fullscreen por diagrama/lienzo | Modo Presentación nativo (`tecla F` / botón `Presentar`) con navegación `← / →` entre artefactos |
| **Glassmorphism / Blur** | `0 px` (100% opaco) | `0 px` (100% opaco) |

---

## 1. Identidad Visual «Porcelana & Cristal» y Recetas Materiales

La UI de **GROMA v1** traduce la naturaleza de la *groma* romana (trazado rápido de ángulos rectos de 90° mediante cruz y cuatro plomadas) y la estética de **Ghirahim** (*Skyward Sword*) en cuatro pilares innegociables:

- **Superficies 100% opacas en escalera de 4 peldaños:** Porcelana Alabastro (`#F7F5FA → #FFFFFF → #F0ECF6 → #E6DFEE`) en modo claro por defecto, y Violeta Carbón (`#110D19 → #181324 → #221B33 → #2C2342`) en modo oscuro. Cero `backdrop-filter`, cero brillos plásticos.
- **Geometría ortogonal de 90° + Escuadras de mira doradas:** Esquinas rectas limpias (`border-radius: 0`), bordes finos de `1px` (`--line-mid`), y escuadras `L` de `9×9px` en oro antiguo (`2px solid var(--gilt)`) en vértices opuestos (superior izquierdo e inferior derecho) aplicadas mediante `::before` y `::after` en bloques focales (`.gr-reticle`).
- **Dualidad cromática funcional de los dos rayos de Groma:** Los dos ejes perpendiculares del icono animado gobiernan la semántica del portal: **Carmesí** (`--crimson`) para acciones primarias, foco activo y dependencias salientes (*Depende de*), y **Cristal Turquesa** (`--crystal`) para flujos vivos, estados vigentes, salud documental al 100% y consumidores (*Consumido por*).
- **Retícula de agrimensura ambiental (`32×32px`):** En lugar de grano de piedra, `body::before` dibuja una cuadrícula ortogonal fija ultra-tenue (`--grid-dot`) que evoca planos técnicos y parcelación romana sin competir con la lectura.

| Receta Material | Fórmula CSS Clave | Uso en el Portal GROMA | Selector |
|---|---|---|---|
| **Losa Ortogonal con Mira 90°** | `background: var(--sky-surface); border: 1px solid var(--line-mid); box-shadow: var(--elev-sm);` + `::before` (`top/left: -1px`, `border-top/left: 2px solid var(--gilt)`) y `::after` (`bottom/right: -1px`, `border-bottom/right: 2px solid var(--gilt)`) | Tarjetas KPI, fichas de sistema, inspector de mapa, paneles de detalle de flujo/C4 y estados vacíos | `.gr-card.gr-reticle` |
| **Botón de Precisión & CTA Carmesí** | `height: 34px; border: 1px solid var(--line-mid);` con transición `140ms`; variante primaria en `background: var(--crimson); color: var(--on-crimson);` con hover `--crimson-strong` | Acciones de barra, filtros, controles de flujo, navegación y botón `Publicar` | `.gr-btn`, `.gr-btn-primary` |
| **Filete Tricolor de Masthead** | `::before` superior de `2.5px`: `linear-gradient(90deg, var(--crimson) 0%, var(--gilt) 52%, var(--crystal) 100%)` | Cabecera fija superior (firma visual instantánea de los 3 pigmentos de Ghirahim) | `.gr-masthead::before` |
| **Retícula Ortogonal Ambiental** | `body::before` `position: fixed; inset: 0; pointer-events: none;` con dos `linear-gradient` perpendiculares `1px` cada `32px × 32px` en `--grid-dot` | Lienzo global (desactivado automáticamente en `@media print`) | `body::before` |
| **Tabla Técnica de Alta Densidad** | Marco `1px solid var(--line-mid)` sin chaflanes ni sombras por fila; cabecera `--sky-raised` en `IBM Plex Mono` `11px`; divisores `--line-hair` y hover `--row-hover` | Catálogo de sistemas, cambios recientes, listados de flujos, C4, APIs e historial | `.gr-table-wrap`, `.gr-table` |

---

## 2. Catálogo Exhaustivo de Design Tokens (Claro, Oscuro e Impresión)

> **Regla de contraste WCAG 2.x verificada:** Todos los pares texto/superficie alcanzan **≥ 4.5:1 (AA/AAA)** en ambos modos. En modo claro, `--gilt` (`#C29132`) se reserva estrictamente para escuadras, filetes y gráficos; para texto dorado o etiquetas sobre porcelana se utiliza siempre `--gilt-text` (`#7A5612`, contraste `6.6:1+`).

### Superficies y Estructura

| Token CSS | Claro (Porcelana Alabastro) | Oscuro (Violeta Carbón) | Rol Visual |
|---|---|---|---|
| `--sky-canvas` | `#F7F5FA` | `#110D19` | Lienzo base de `body` (L0) |
| `--sky-surface` | `#FFFFFF` | `#181324` | Tarjetas, tablas, sidebar, masthead e inspector (L1) |
| `--sky-raised` | `#F0ECF6` | `#221B33` | Cabeceras de tabla, tags, hover de controles (L2) |
| `--sky-elevated` | `#E6DFEE` | `#2C2342` | Pistas de barras de progreso y elementos elevados (L3) |
| `--sky-sunken` | `#F3EFF8` | `#0B0812` | Buscador, pozos de código, pie de sidebar y caja del emblema |
| `--line-hair` | `rgba(44, 34, 61, 0.13)` | `rgba(195, 185, 214, 0.14)` | Divisores internos de filas y metadatos |
| `--line-mid` | `rgba(44, 34, 61, 0.24)` | `rgba(195, 185, 214, 0.25)` | Contornos estructurales de tarjetas, tablas y botones |
| `--line-strong` | `#2C223D` | `#C3B9D6` | Borde exterior de diálogos `<dialog>` |
| `--grid-dot` | `rgba(110, 97, 138, 0.085)` | `rgba(116, 230, 247, 0.065)` | Retícula ortogonal `32×32px` |
| `--scrim` | `rgba(27, 20, 38, 0.48)` | `rgba(7, 4, 14, 0.76)` | Velo de drawer móvil y `dialog::backdrop` |

### Textos y Acentos Funcionales

| Token CSS | Claro | Oscuro | Rol y Uso |
|---|---|---|---|
| `--text-primary` | `#1B1426` | `#F5F1FA` | Títulos `<h1>`/`<h2>`, nombres de sistema y foco principal |
| `--text-secondary` | `#342945` | `#D7CEE6` | Prosa de ADRs (`72ch`), descripciones y celdas |
| `--text-soft` | `#594C6E` | `#A89BBF` | Metadatos, fechas, cabeceras de columna y breadcrumbs |
| `--text-disabled` | `#9B90AD` | `#65597A` | Sistemas en estado *Próximamente* y controles deshabilitados |
| `--crimson` / `-strong` | `#9E1B24` / `#7E131B` | `#D93846` / `#EF5360` | Eje 1: CTA primario, pestaña activa, dependencias salientes |
| `--crimson-soft` / `-ring` | `rgba(158,27,36,0.09)` / `0.30` | `rgba(217,56,70,0.16)` / `0.42` | Fondos seleccionados y anillo de foco en inputs |
| `--crystal` / `-bright` | `#117A91` / `#2AA8C4` | `#5CE1F5` / `#8FF0FF` | Eje 2: flujos vivos, consumidores, salud 100%, splitter |
| `--crystal-soft` | `rgba(17, 122, 145, 0.10)` | `rgba(92, 225, 245, 0.13)` | Halo de nodo activo en flujos y rombos de sección |
| `--gilt` / `--gilt-text` | `#C29132` / `#7A5612` | `#D4A446` / `#F0CE7C` | Escuadras de mira 90°, bordes de emblema y texto dorado accesible |

### Semántica, Elevación y Layout

| Nivel / Familia | Claro (fg / bg / border) | Oscuro (fg / bg / border) | Aplicación |
|---|---|---|---|
| **Vigente (`b-ok`)** | `#0E6375` / `#E1F5F8` / `#2AA8C4` | `#74E6F7` / `#112A33` / `#2AA8C4` | Sistemas y artefactos vigentes |
| **En construcción / Revisar (`b-wip`)** | `#7A5612` / `#FCF3DA` / `#D4A446` | `#F5D78A` / `#2E2514` / `#C29132` | Borradores, en construcción y alertas `>90 días` |
| **Método HTTP / Info (`b-info`)** | `#8A1620` / `#FCE9EB` / `#D1323E` | `#FF9BA4` / `#33161E` / `#D93846` | Badges `POST`/`GET`, callouts de ADR y etiquetas de reel |
| **Obsoleto / Próximamente (`b-old`)** | `#594C6E` / `#ECE7F3` / `#C3B9D6` | `#A89BBF` / `#241D35` / `#44395C` | Versiones reemplazadas y roadmap futuro |
| **Dimensiones de Shell** | `--sidebar-width: 282px` (arrastrable `220–420px`) · `--inspector-width: 304px` · `--header-height: 58px` · `--content-max-width: 1240px` | Idéntico | Compartido entre ambos temas |

---

## 3. Sistema de Modo Claro / Oscuro, Anti-FOUC y Transición Circular

1. **HTML por defecto (`light`):** `<html lang="es" data-theme="light">` establece **Porcelana Alabastro** de arranque para una entrada corporativa luminosa.
2. **Bootstrap síncrono anti-FOUC (`ThemeInit.html`):** Se ejecuta en `<head>` antes del CSS; lee `localStorage['groma-ghirahim-theme']` dentro de `try/catch` (obligatorio en iframes de Google Apps Script con bloqueo de cookies de terceros), cae a `matchMedia('(prefers-color-scheme: dark)')` y fija `document.documentElement.dataset.theme`.
3. **Transición circular iris (`View Transitions API`):** Al pulsar el botón Luna/Sol calcula el centro `(x, y)` del botón y el radio `r = Math.hypot(max(x, W-x), max(y, H-y))`, escribe `--gr-x`, `--gr-y`, `--gr-r` y ejecuta `document.startViewTransition(apply)` animando `::view-transition-new(root)` en `520ms cubic-bezier(0.2, 0, 0, 1)`. Al completar el cambio dispara `window.GromaIcono.calibrar()` para dar una sacudida armónica al emblema. Si el navegador no soporta View Transitions o está activo `prefers-reduced-motion: reduce`, aplica el cambio instantáneamente.
4. **Impresión editorial (`@media print`):** Desbloquea `height: 100dvh; overflow: hidden`, oculta sidebar, splitter, masthead, barra de herramientas del visor, inspector y toast, forzando fondo `#FFFFFF` y texto `#1B1426` para exportar ADRs, contratos API o diagramas limpios desde `window.print()`.

---

## 4. Tipografía, Iconografía y Emblema Vivo (Groma-Ghirahim 2.5D)

GROMA utiliza 3 familias tipográficas distintas a las de Dioptra, cargadas en Google Apps Script desde Google Fonts CDN:

```html
<link rel="preconnect" href="https://fonts.googleapis.com">
<link rel="preconnect" href="https://fonts.gstatic.com" crossorigin>
<link rel="stylesheet" href="https://fonts.googleapis.com/css2?family=IBM+Plex+Mono:wght@400;500;600&family=Marcellus&family=Plus+Jakarta+Sans:wght@400;500;600;700&display=swap">
```

| Familia y Token | Pesos | Uso Editorial y Técnico |
|---|---|---|
| **Marcellus** (`--font-display`) | `400` | Marca `GROMA`, títulos `<h1>` (`24–32px`), `<h2>` de sección (`19px`), cifras KPI (`32px`) y títulos de diálogo |
| **Plus Jakarta Sans** (`--font-sans`) | `400, 500, 600, 700` | Interfaz general (`14px/1.55`), botones, pestañas, tablas, sidebar y prosa de ADRs (`15px/1.7`, `72ch`) |
| **IBM Plex Mono** (`--font-mono`) | `400, 500, 600` | Rutas HTTP (`POST /checkout/v2/pagos`), versiones (`v2.3`), fechas `tabular-nums`, tags, códigos de sistema (`CK`, `CS`, `IN`), breadcrumbs y bloques de código |

### Iconografía y Emblema Vivo (`window.GromaIcono`)
- **Iconos funcionales 100% SVG inline (0 emojis):** Todos comparten `viewBox="0 0 24 24"`, `fill="none"`, `stroke="currentColor"`, `stroke-width="1.8"`.
- **Emblema interactivo 2.5D (`#svg-groma`):** Integrado en la cabecera de la barra lateral (`58×64px` en `.gr-emblem-stage` con filete superior carmesí y borde oro antiguo). Proyecta en 2.5D los 4 brazos ortogonales con Z-order dinámico (`capa-brazos-fondo` / `capa-brazos-frente`), física pendular amortiguada para las 4 plomadas de cristal turquesa, seguimiento ocular suave del puntero y los dos rayos punteados perpendiculares (`#B82936` y `#2AA8C4`).
- **API pública del emblema:** `window.GromaIcono.calibrar()` (se dispara al hacer clic sobre el icono, al cambiar tema y al publicar un artefacto), `orientar(grados)`, `reposar()` y `activar()`. En modo `prefers-reduced-motion: reduce`, el bucle `requestAnimationFrame` se detiene en el primer frame estático.

---

## 5. Catálogo de Animaciones, Física y Micro-Interacciones

Toda la física de GROMA es sobria, precisa y sin rebote (*zero-bounce*), priorizando propiedades compuestas por GPU (`transform`, `opacity`):

| Secuencia / Token | Valores y Curva | Dónde se Aplica |
|---|---|---|
| `--dur-fast` / `--dur-norm` | `140ms` / `220ms` · `cubic-bezier(0.2, 0, 0, 1)` | Hovers de filas/botones, expansión de sidebar, drawer móvil y toast HUD |
| `--dur-delib` (`gr-theme-reveal`) | `520ms` · `clip-path: circle(0 → r)` | Revelado circular de cambio entre Porcelana Alabastro y Violeta Carbón |
| `gr-pulse` | `1.1s linear infinite` (`left: -14px → 100%`) | Cápsula carmesí viajando sobre conectores cristal turquesa en el simulador de flujos |
| `.gr-splitter:hover::after` | `scaleX(3)` en `140ms` (color `--crystal`) | Feedback táctil al redimensionar la barra lateral |
| Motor 2.5D `requestAnimationFrame` | Rigidez `0.03`, amortiguación `0.85`, péndulo `0.92` | Rotación de la cruceta, oscilación de plomadas, arete y mirada en `#svg-groma` |

> **Salvaguardas `prefers-reduced-motion: reduce` integradas desde el día 1:** Anulación global de duraciones (`0.001ms`), `scroll-behavior: auto`, cancelación automática del loop `rAF` del emblema y cambio de tema instantáneo sin `startViewTransition`.

---

## 6. Arquitectura de Shell, Navegación y UX de Visibilidad de Arquitectura

A diferencia de una gaceta de reportes, la UX de **GROMA** está diseñada para responder preguntas de arquitectura e incidentes en **≤ 2 clics**:

1. **Shell `100dvh` en 4 estados:**
   - **Escritorio expandido (`≥ 1024px`):** Sidebar arrastrable (`220–420px`, default `282px`) con árbol `Vista Global` + `Dominios → Sistemas` (ej. *Comercio → Checkout 2.0*, *Finanzas → Crédito*, *Logística → Inventario*) y conmutador de rol `Publicador / Lector` confinado al pie del panel.
   - **Rail colapsado (`70px`):** Iconos de Catálogo/Mapa + códigos técnicos de 2 letras (`CK`, `CS`, `IN`) con tooltip nativo (reemplazando numerales romanos para reconocimiento inmediato).
   - **Drawer móvil (`< 1024px`):** Cajón deslizable `min(310px, 86vw)` con `.gr-scrim`.
   - **Modo Presentación (`tecla F` o botón `Presentar`):** Colapsa sidebar, masthead e inspector derecho (`grid-template-columns: 0 0 minmax(0, 1fr)`) para proyectar flujos animados y diagramas C4 a pantalla completa en juntas, con `Esc` para salir y flechas `← / →` entre artefactos hermanos.
2. **Cuatro vistas canónicas (cero modales para lectura):**
   - **Catálogo de Sistemas:** 4 KPIs con escuadras de mira (`Sistemas`, `Artefactos vigentes`, `Flujos interactivos`, `Salud documental %`), filtros por estado, tabla escaneable con barra de salud documental (C4 + Flujo + API + ADR) y tabla de cambios recientes con alerta automática de obsolescencia (`>90 días`).
   - **Mapa Ortogonal de Dependencias:** Grafo SVG con conectores de 90° en dos ejes: **carmesí** (`Depende de`) y **cristal turquesa** (`Consumido por`), más ficha lateral interactiva con salto directo al sistema.
   - **Vista de Sistema:** Cabecera con versión y acceso al mapa, pestañas integradas (`Resumen`, `Flujos`, `Diagramas`, `APIs`, `Docs & ADRs`, `Videos`, `Historial`) con contadores vivos y ficha de relaciones clicables.
   - **Visor Full-Width + Inspector Colapsable:** Ruta dedicada por artefacto con banner de advertencia si se visualiza una versión `obsoleta`, lienzo especializado por tipo (`Flujo interactivo paso a paso`, `C4 clicable con zoom`, `Contrato API con Request/Response/cURL y consumidores`, `ADR editorial a 72ch`, `Video con capítulos`) e inspector derecho con historial clicable de versiones y exportación PDF.
3. **Búsqueda global inmediata (`Ctrl+K` o `/`):** `<dialog>` nativo que filtra sistemas, endpoints, ADRs, etiquetas y responsables al instante.

---

## 7. Anatomía de Componentes de Arquitectura

| Componente | Selector CSS | Anatomía Visual y Comportamiento |
|---|---|---|
| **Tarjeta KPI / Ficha Ortogonal** | `.gr-card.gr-reticle` | Superficie `--sky-surface`, borde `1px`, escuadras doradas `9×9px` en vértices opuestos, cifra en `Marcellus` `32px` |
| **Tabla de Catálogo y Artefactos** | `.gr-table-wrap > .gr-table` | Cabeceras `IBM Plex Mono` `11px` uppercase, barra de salud documental (`.gr-health`), badges semánticos y fila clicable completa |
| **Simulador de Flujo Animado** | `.gr-flow-canvas` | Nodos rectangulares con filete superior carmesí y halo turquesa al activarse, pulso animado en conectores, controles Play/Pausa/Paso y tarjeta técnica inferior |
| **Visor C4 y Mapa 90°** | `.gr-svg-box` | Lienzo SVG responsive con trazos ortogonales de 90°, zoom `85% / 100% / 115%` e inspección al clic de cada nodo |
| **Visor de Contrato API** | `.gr-api-wrap`, `.gr-code-box` | Badge HTTP (`POST`/`GET`), ruta monoespaciada, pestañas `Request / Response / cURL`, botón copiar con fallback `execCommand` y tarjeta de consumidores |
| **Documento ADR Editorial** | `.gr-prose`, `.gr-callout` | Columna centrada `max-width: 72ch`, encabezados `Marcellus` con subrayado `--gilt-line` y callout con borde izquierdo carmesí `3px` |
| **Inspector Lateral de Versiones** | `.gr-inspector` | Panel colapsable `304px` con vigencia, versión, autor, etiquetas clicables (disparan búsqueda) e historial de versiones con salto directo |
| **Command Palette & Wizard Publicar** | `dialog.gr-dialog` | Diálogos nativos con `::backdrop` scrim, cabecera `--sky-raised` en `Marcellus`, validación paso a paso (3 pasos) y versionado automático a `obsoleto` |

---

## 8. Blueprint de Portabilidad a Google Apps Script (`HtmlService`)

| Decisión | Pieza de GROMA | Estrategia en Google Apps Script |
|---|---|---|
| **Portar íntegro** | `TokensCss.html` + `GromaPrimitives.html` | Copiar las variables de Porcelana/Violeta Carbón, retícula `32×32px`, escuadras `.gr-reticle`, shell 3 modos y `@media print` |
| **Portar íntegro** | Emblema `#svg-groma` + `ThemeInit.html` | Mantener el SVG inline 2.5D y el bootstrap síncrono con `try/catch` en `localStorage` para iframes restrictivos |
| **Adaptar a Apps Script** | Deep-linking y carga de datos | Leer `?sys=&doc=` con `google.script.url.getLocation`, actualizar URL con `google.script.history.replace`, inyectar catálogo en `window.__GROMA_BOOT__` desde `doGet(e)` y cargar cuerpos largos/guardar publicaciones vía `google.script.run` |
| **Adaptar a Apps Script** | Almacenamiento de artefactos | Guardar metadatos en una hoja de Google Sheets (`Sistemas`, `Artefactos`, `Dependencias`) y archivos pesados (HTMLs de flujos, PDFs, videos) en carpetas estructuradas de Google Drive enlazadas por File ID |
| **Omitir** | Selectores de rol visibles en producción | Resolver rol (`publicador` vs `lector`) en servidor con `Session.getActiveUser().getEmail()` contra una lista de permisos en Sheets |

---

## 9. Starter Kit Copiable para Google Apps Script

### `Code.gs`
```javascript
function doGet(e) {
  var tpl = HtmlService.createTemplateFromFile('Index');
  tpl.initialSys = (e && e.parameter && e.parameter.sys) ? String(e.parameter.sys) : '';
  tpl.initialDoc = (e && e.parameter && e.parameter.doc) ? String(e.parameter.doc) : '';
  tpl.bootstrapJson = JSON.stringify(getGromaCatalog());
  return tpl.evaluate()
    .setTitle('GROMA · Portal de Arquitectura')
    .setXFrameOptionsMode(HtmlService.XFrameOptionsMode.ALLOWALL)
    .addMetaTag('viewport', 'width=device-width, initial-scale=1');
}

function include(filename) {
  return HtmlService.createHtmlOutputFromFile(filename).getContent();
}

function getGromaCatalog() {
  var email = Session.getActiveUser().getEmail() || 'lector@ejemplo.com';
  return {
    userEmail: email,
    role: 'publicador', // Validar contra hoja de permisos en producción
    sistemas: [
      { id: 'checkout-2', code: 'CK', dominio: 'Comercio', nombre: 'Checkout 2.0', estado: 'Publicado', version: 'v2.3', owner: 'Coordinación de Arquitectura' }
    ],
    docs: []
  };
}
```

### `ThemeInit.html`
```html
<script>
(function () {
  var theme = 'light';
  try {
    var saved = window.localStorage.getItem('groma-ghirahim-theme');
    if (saved === 'light' || saved === 'dark') theme = saved;
    else if (window.matchMedia && window.matchMedia('(prefers-color-scheme: dark)').matches) theme = 'dark';
  } catch (e) { theme = 'light'; }
  document.documentElement.dataset.theme = theme;
})();
</script>
```

### `Index.html` (esqueleto de ensamble)
```html
<!doctype html>
<html lang="es" data-theme="light">
<head>
  <meta charset="utf-8">
  <title>GROMA · Portal de Arquitectura</title>
  <?!= include('ThemeInit'); ?>
  <link rel="preconnect" href="https://fonts.googleapis.com">
  <link rel="preconnect" href="https://fonts.gstatic.com" crossorigin>
  <link rel="stylesheet" href="https://fonts.googleapis.com/css2?family=IBM+Plex+Mono:wght@400;500;600&family=Marcellus&family=Plus+Jakarta+Sans:wght@400;500;600;700&display=swap">
  <?!= include('TokensCss'); ?>
  <?!= include('GromaPrimitives'); ?>
</head>
<body>
  <!-- Ensamblar .gr-shell con sidebar, emblema #svg-groma, masthead y <main id="app"> -->
  <script>
    window.__GROMA_BOOT__ = <?!= bootstrapJson ?>;
    window.__GROMA_INIT__ = { sys: <?= initialSys ?>, doc: <?= initialDoc ?> };
  </script>
  <?!= include('GromaJs'); ?>
</body>
</html>
```

---

## 10. Próximos Pasos (Checklist de Implementación)

- [ ] Crear el proyecto en Google Apps Script con los parciales `Code.gs`, `Index.html`, `ThemeInit.html`, `TokensCss.html`, `GromaPrimitives.html` y `GromaJs.html` @frontend [info]
- [ ] Modelar la hoja de cálculo maestra (`Sistemas`, `Artefactos`, `Dependencias`, `Permisos`) y la estructura de carpetas en Google Drive para servir flujos HTML, OpenAPI y videos `/preview` @backend [warning]
- [ ] Conectar `google.script.url.getLocation` y `google.script.history.replace` para enlaces profundos `?sys=<id>&doc=<id>` compartibles en reuniones y chat @frontend [info]
- [ ] Empaquetar los 3 niveles LOD del emblema **Groma-Ghirahim** (`full` en sidebar expandido, `mark` simplificado en rail `70px` y `glyph` en favicon/móvil) @design [info]
- [ ] Validar contraste WCAG AA/AAA en Porcelana Alabastro y Violeta Carbón, navegación por teclado (`Ctrl+K`, `/`, `F`, `Esc`), `prefers-reduced-motion` y exportación PDF con `window.print()` @qa [warning]
