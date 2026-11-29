// ==========================================================================
// DioptraEngine Viewer — ui/components/dx-share-menu.js
// <dx-share-menu> (SHARE-06 + Scoped Block/Section Share):
// Botón y menú popover unificado «Compartir» (con modo `icon-only` y `toolbar`)
// 100% agnóstico de motores externos y 100% compatible con MainCSP (cero style="").
// ==========================================================================

import { adoptSheets, clearNode, createSheet, createUiIcon, el } from './shared.js';

// --------------------------------------------------------------------------
// dxFetchWrite: helper común de TODAS las escrituras de la UI (S1 v1.4.0).
// El demonio entrega su token local en <meta name="dioptra-token"> (sin script
// inline, compatible con script-src 'self'); toda escritura (POST/PUT/PATCH/
// DELETE) lo envía en X-Dioptra-Token. Vive aquí porque este módulo ya está
// embebido y lo importan dx-design-canvas.js y app.js.
// --------------------------------------------------------------------------
export function dxLocalToken() {
  const meta = typeof document !== 'undefined' ? document.querySelector('meta[name="dioptra-token"]') : null;
  return meta ? String(meta.getAttribute('content') || '').trim() : '';
}

export function dxFetchWrite(url, { method = 'POST', body, headers = {}, ...rest } = {}) {
  const h = new Headers(headers);
  if (!h.has('Accept')) h.set('Accept', 'application/json');
  if (body !== undefined && !h.has('Content-Type')) h.set('Content-Type', 'application/json');
  const token = dxLocalToken();
  if (token) h.set('X-Dioptra-Token', token);
  return fetch(url, { ...rest, method, headers: h, body, credentials: 'same-origin' });
}

const shareMenuSheet = createSheet(`
  *, *::before, *::after {
    box-sizing: border-box;
  }

  :host {
    position: relative;
    display: inline-flex;
    align-items: center;
    font-family: var(--font-sans);
  }

  :host([hidden]) {
    display: none;
  }

  .trigger {
    display: inline-flex;
    align-items: center;
    justify-content: center;
    gap: 6px;
    height: var(--row-height, 32px);
    padding: 0 var(--spacing-3, 12px);
    border-radius: var(--rounded-sm, 2px);
    border: var(--border-width, 1px) solid var(--color-control-border, var(--color-border-strong));
    background: var(--color-interactive-secondary, #172230);
    color: var(--color-text-primary, #F1E9D8);
    box-shadow: var(--shadow-inset, none);
    font: inherit;
    font-size: var(--fs-caption, 12px);
    font-weight: var(--fw-semibold, 600);
    line-height: 1;
    cursor: pointer;
    white-space: nowrap;
    transition: background-color var(--motion-duration-fast, 140ms) var(--motion-easing-standard, ease),
                border-color var(--motion-duration-fast, 140ms) var(--motion-easing-standard, ease),
                color var(--motion-duration-fast, 140ms) var(--motion-easing-standard, ease),
                transform var(--motion-duration-instant, 80ms) var(--motion-easing-standard, ease);
  }

  :host([compact]) .trigger {
    height: 28px;
    padding: 0 10px;
    border-radius: var(--rounded-xs, 2px);
    border-color: var(--color-border-translucent);
    background: var(--color-surface-base);
    box-shadow: none;
  }

  :host([icon-only]) .trigger {
    width: 28px;
    height: 28px;
    padding: 0;
    gap: 0;
    border-color: var(--color-border-translucent);
    background: var(--color-surface-sunken, rgba(11, 16, 23, 0.72));
    color: var(--color-text-soft, #ADA390);
    box-shadow: none;
  }

  :host([icon-only][compact]) .trigger {
    width: 26px;
    height: 26px;
    background: transparent;
  }

  :host([icon-only][toolbar]) .trigger {
    width: 28px;
    height: 28px;
    border: 0;
    background: transparent;
    color: var(--color-text-primary, #F1E9D8);
    box-shadow: none;
  }

  :host([icon-only]) .trigger-label {
    display: none;
  }

  .trigger:hover {
    background: var(--color-interactive-secondary-hover, #1E2C3D);
    border-color: var(--color-border-strong, #825F2E);
    color: var(--color-accent-fg, #EE823A);
  }

  :host([icon-only][toolbar]) .trigger:hover {
    background: var(--color-surface-hover, #172230);
    border-color: transparent;
    color: var(--color-accent-fg, #EE823A);
  }

  .trigger[aria-expanded="true"] {
    background: var(--color-accent-soft, rgba(217, 107, 39, 0.14));
    border-color: var(--color-accent-ring, rgba(238, 130, 58, 0.45));
    color: var(--color-accent-fg, #EE823A);
  }

  .trigger[data-ok="true"] {
    background: var(--color-sev-success-bg, #182E2F);
    border-color: var(--color-sev-success-border, #3BA676);
    color: var(--color-sev-success-fg, #6FE3AE);
  }

  .trigger:active {
    transform: scale(0.97);
  }

  .trigger:focus-visible {
    outline: none;
    box-shadow: var(--focus-ring);
  }

  .icon-slot {
    display: inline-flex;
    align-items: center;
    justify-content: center;
  }

  .panel {
    position: absolute;
    top: calc(100% + 6px);
    right: 0;
    z-index: var(--z-popover, 40);
    width: 320px;
    max-width: calc(100vw - 24px);
    margin: 0;
    padding: var(--spacing-2, 8px);
    border-radius: var(--rounded-md, 3px);
    border: 2px solid var(--color-ink, #06080C);
    background: var(--color-surface-elevated, #1E2C3D);
    color: var(--color-text-primary, #F1E9D8);
    box-shadow: 0 16px 36px rgba(0, 0, 0, 0.48), inset 0 0 0 1px var(--color-border-strong, #825F2E);
    display: flex;
    flex-direction: column;
    gap: 2px;
  }

  .panel[popover] {
    position: fixed;
    inset: auto;
  }

  .panel[hidden] {
    display: none;
  }

  .sec-label {
    margin: 4px 8px 2px;
    font-family: var(--font-display, Georgia, serif);
    font-size: var(--fs-micro, 11px);
    font-weight: var(--fw-semibold, 600);
    letter-spacing: 0.08em;
    text-transform: uppercase;
    color: var(--color-bronze-text, var(--color-accent-fg));
  }

  .sep {
    height: 1px;
    margin: 4px 6px;
    background: var(--color-border-translucent, rgba(214, 203, 182, 0.18));
  }

  .item {
    display: flex;
    align-items: flex-start;
    gap: 10px;
    width: 100%;
    padding: 8px 10px;
    border: 1px solid transparent;
    border-radius: var(--rounded-sm, 2px);
    background: transparent;
    color: var(--color-text-primary, #F1E9D8);
    font: inherit;
    text-align: left;
    cursor: pointer;
    transition: background-color var(--motion-duration-fast, 140ms) var(--motion-easing-standard, ease),
                border-color var(--motion-duration-fast, 140ms) var(--motion-easing-standard, ease);
  }

  .item:hover:not(:disabled) {
    background: var(--color-surface-hover, #172230);
    border-color: var(--color-border-translucent);
  }

  .item:focus-visible {
    outline: none;
    box-shadow: var(--focus-ring);
  }

  .item:disabled {
    opacity: 0.55;
    cursor: wait;
  }

  .item-icon {
    flex: none;
    margin-top: 2px;
    color: var(--color-accent-fg, #EE823A);
    display: inline-flex;
  }

  .item-body {
    flex: 1 1 auto;
    min-width: 0;
    display: flex;
    flex-direction: column;
    gap: 2px;
  }

  .item-title {
    font-size: var(--fs-caption, 12px);
    font-weight: var(--fw-semibold, 600);
    color: var(--color-text-primary, #F1E9D8);
    line-height: 1.3;
  }

  .item-sub {
    font-size: var(--fs-micro, 11px);
    color: var(--color-text-soft, #ADA390);
    line-height: 1.3;
  }

  .dest-tag {
    flex: none;
    font-family: var(--font-mono);
    font-size: 10px;
    padding: 1px 6px;
    border-radius: var(--rounded-xs, 2px);
    background: var(--color-surface-sunken, #0B1017);
    border: 1px solid var(--color-border-translucent);
    color: var(--color-text-soft);
    text-transform: uppercase;
  }

  @media (prefers-reduced-motion: reduce) {
    .trigger, .item { transition: none; }
    .trigger:active { transform: none; }
  }

  @media (forced-colors: active) {
    .trigger, .panel, .item {
      border: 1px solid CanvasText;
      box-shadow: none;
      background: Canvas;
      color: CanvasText;
    }
  }

  @media print {
    :host {
      display: none !important;
    }
  }
`);

function notifyApp(prefix, accent) {
  window.dispatchEvent(new CustomEvent('dx-notify', {
    detail: { prefix, accent }
  }));
}

function safeFileSlug(raw, fallback = 'dioptra') {
  const s = String(raw || '')
    .normalize('NFD')
    .replace(/[\u0300-\u036f]/g, '')
    .toLowerCase()
    .replace(/[^a-z0-9]+/g, '-')
    .replace(/^-+|-+$/g, '')
    .slice(0, 64);
  return s || fallback;
}

function triggerBrowserDownload(href, filename = '') {
  const a = document.createElement('a');
  a.href = href;
  a.setAttribute('download', filename || '');
  a.rel = 'noopener';
  document.body.appendChild(a);
  a.click();
  a.remove();
}

export class DxShareMenu extends HTMLElement {
  static get observedAttributes() {
    return ['icon-only', 'tooltip'];
  }

  constructor() {
    super();
    this._ctx = {
      targetType: 'report',
      scopeKind: 'full',
      id: '',
      project: '',
      title: '',
      blockPath: '',
      boardFile: '',
      onPrint: null,
      diagramExporter: null,
      standaloneHtmlGetter: null
    };
    this._open = false;
    this._destinations = null;
    this._loadingPubs = false;
    this._flashTimer = null;
    this._posSheet = createSheet('');

    this._onDocPointerDown = (e) => {
      if (!this._open) return;
      const path = typeof e.composedPath === 'function' ? e.composedPath() : [];
      if (!path.includes(this)) {
        this.close();
      }
    };
    this._onDocKeyDown = (e) => {
      if (!this._open) return;
      if (e.key === 'Escape') {
        e.stopPropagation();
        this.close();
        this._triggerBtn?.focus();
      }
    };
    this._onViewportMove = () => {
      if (this._open) this._syncPopoverPosition();
    };

    this.attachShadow({ mode: 'open' });
    adoptSheets(this.shadowRoot, shareMenuSheet, this._posSheet);
    this._build();
  }

  attributeChangedCallback() {
    this._syncTriggerAria();
  }

  connectedCallback() {
    this._syncTriggerAria();
  }

  disconnectedCallback() {
    this.close();
    if (this._flashTimer) clearTimeout(this._flashTimer);
  }

  _attachOpenListeners() {
    if (this._listenersAttached) return;
    this._listenersAttached = true;
    document.addEventListener('pointerdown', this._onDocPointerDown);
    document.addEventListener('keydown', this._onDocKeyDown);
    window.addEventListener('resize', this._onViewportMove, { passive: true });
    window.addEventListener('scroll', this._onViewportMove, { capture: true, passive: true });
  }

  _detachOpenListeners() {
    if (!this._listenersAttached) return;
    this._listenersAttached = false;
    document.removeEventListener('pointerdown', this._onDocPointerDown);
    document.removeEventListener('keydown', this._onDocKeyDown);
    window.removeEventListener('resize', this._onViewportMove);
    window.removeEventListener('scroll', this._onViewportMove, true);
  }

  get context() {
    return this._ctx;
  }

  set context(val) {
    this._ctx = {
      targetType: val?.targetType === 'canvas' ? 'canvas' : 'report',
      scopeKind: val?.scopeKind || 'full',
      id: String(val?.id || ''),
      project: String(val?.project || ''),
      title: String(val?.title || ''),
      blockPath: String(val?.blockPath || ''),
      boardFile: String(val?.boardFile || ''),
      onPrint: typeof val?.onPrint === 'function' ? val.onPrint : null,
      diagramExporter: val?.diagramExporter || null,
      standaloneHtmlGetter: typeof val?.standaloneHtmlGetter === 'function' ? val.standaloneHtmlGetter : null
    };
    this._syncTriggerAria();
    if (this._open) this._renderMenu();
  }

  _syncTriggerAria() {
    if (!this._triggerBtn) return;
    const customTip = this.getAttribute('tooltip');
    const scope = this._ctx?.scopeKind || 'full';
    const defaultTip =
      scope === 'diagram'
        ? 'Compartir este diagrama (PNG 2x, SVG, .pptx, HTML…)'
        : scope === 'section'
        ? 'Compartir solo el contenido de esta sección'
        : scope === 'free-canvas'
        ? 'Compartir solo este lienzo interactivo'
        : 'Exportar o compartir en formatos universales (PDF, .pptx, Confluence/Docs, Offline)';
    const tip = customTip || defaultTip;
    this._triggerBtn.title = tip;
    this._triggerBtn.setAttribute('aria-label', this.hasAttribute('icon-only') ? tip : 'Compartir');
  }

  _build() {
    clearNode(this.shadowRoot);
    this._iconSlot = el('span', { className: 'icon-slot' }, createUiIcon('share', 14));
    this._triggerLabel = el('span', { className: 'trigger-label' }, 'Compartir');
    this._triggerBtn = el(
      'button',
      {
        type: 'button',
        className: 'trigger',
        'aria-haspopup': 'menu',
        'aria-expanded': 'false'
      },
      this._iconSlot,
      this._triggerLabel
    );
    this._syncTriggerAria();

    // Evitar que al estar dentro de <summary> de una sección colapsable se abra/cierre la sección
    this._triggerBtn.addEventListener('click', (e) => {
      e.preventDefault();
      e.stopPropagation();
      this.toggle();
    });
    this._triggerBtn.addEventListener('keydown', (e) => {
      if (e.key === ' ' || e.key === 'Enter') {
        e.stopPropagation();
      }
    });

    this._panel = el('div', { className: 'panel', role: 'menu', hidden: true });
    if (typeof HTMLElement !== 'undefined' && 'popover' in HTMLElement.prototype) {
      this._panel.setAttribute('popover', 'manual');
    }
    this._panel.addEventListener('click', (e) => e.stopPropagation());
    this._panel.addEventListener('keydown', (e) => this._handleMenuKeyNav(e));

    this.shadowRoot.append(this._triggerBtn, this._panel);
  }

  _syncPopoverPosition() {
    if (!this._panel || !this._triggerBtn || !this._panel.hasAttribute('popover')) return;
    const rect = this._triggerBtn.getBoundingClientRect();
    const panelW = Math.min(320, Math.max(220, window.innerWidth - 24));
    const panelRect = this._panel.getBoundingClientRect();
    const panelH = panelRect.height || 260;

    let left = rect.right - panelW;
    if (left < 12) left = 12;
    if (left + panelW > window.innerWidth - 12) {
      left = Math.max(12, window.innerWidth - panelW - 12);
    }

    let top = rect.bottom + 6;
    if (top + panelH > window.innerHeight - 12 && rect.top - panelH - 6 >= 12) {
      top = rect.top - panelH - 6;
    }
    this._posSheet.replaceSync(
      `.panel[popover] { top: ${Math.round(top)}px; left: ${Math.round(left)}px; width: ${Math.round(panelW)}px; }`
    );
  }

  toggle() {
    if (this._open) this.close();
    else this.open();
  }

  open() {
    this._open = true;
    this._attachOpenListeners();
    this._triggerBtn.setAttribute('aria-expanded', 'true');
    this._panel.hidden = false;
    this._renderMenu();
    if (typeof this._panel.showPopover === 'function') {
      try {
        this._panel.showPopover();
        this._syncPopoverPosition();
      } catch {
        // Fallback absoluto si el entorno no soporta popover
      }
    }
    if (document.documentElement?.dataset?.dxMode !== 'preview') {
      void this._loadPublishers();
    }
    requestAnimationFrame(() => {
      this._syncPopoverPosition();
      const first = this._panel.querySelector('button.item:not(:disabled)');
      first?.focus();
    });
  }

  close() {
    if (!this._open) {
      this._detachOpenListeners();
      return;
    }
    this._open = false;
    this._detachOpenListeners();
    this._triggerBtn.setAttribute('aria-expanded', 'false');
    if (typeof this._panel.hidePopover === 'function') {
      try {
        this._panel.hidePopover();
      } catch {
        // noop
      }
    }
    this._panel.hidden = true;
  }

  _flashSuccess(shortText = 'Listo') {
    if (!this._triggerBtn) return;
    this._triggerBtn.dataset.ok = 'true';
    if (this.hasAttribute('icon-only')) {
      clearNode(this._iconSlot);
      this._iconSlot.appendChild(createUiIcon('check', 14));
    } else if (this._triggerLabel) {
      this._triggerLabel.textContent = shortText;
    }
    if (this._flashTimer) clearTimeout(this._flashTimer);
    this._flashTimer = setTimeout(() => {
      delete this._triggerBtn.dataset.ok;
      if (this.hasAttribute('icon-only')) {
        clearNode(this._iconSlot);
        this._iconSlot.appendChild(createUiIcon('share', 14));
      } else if (this._triggerLabel) {
        this._triggerLabel.textContent = 'Compartir';
      }
    }, 1700);
  }

  _handleMenuKeyNav(e) {
    const items = Array.from(this._panel.querySelectorAll('button.item:not(:disabled)'));
    if (!items.length) return;
    const idx = items.indexOf(this.shadowRoot.activeElement);
    if (e.key === 'ArrowDown') {
      e.preventDefault();
      items[(idx + 1) % items.length].focus();
    } else if (e.key === 'ArrowUp') {
      e.preventDefault();
      items[(idx - 1 + items.length) % items.length].focus();
    } else if (e.key === 'Home') {
      e.preventDefault();
      items[0].focus();
    } else if (e.key === 'End') {
      e.preventDefault();
      items[items.length - 1].focus();
    }
  }

  async _loadPublishers() {
    if (this._loadingPubs) return;
    this._loadingPubs = true;
    try {
      const resp = await fetch('/api/publishers', {
        cache: 'no-store',
        headers: { Accept: 'application/json' }
      });
      if (resp.ok) {
        const data = await resp.json();
        this._destinations = Array.isArray(data.destinations) ? data.destinations : [];
      } else {
        this._destinations = [];
      }
    } catch {
      this._destinations = [];
    } finally {
      this._loadingPubs = false;
      if (this._open) {
        this._renderMenu();
        this._syncPopoverPosition();
      }
    }
  }

  _makeItem({ icon, title, sub, tag, onClick }) {
    const btn = el(
      'button',
      { type: 'button', className: 'item', role: 'menuitem' },
      el('span', { className: 'item-icon' }, createUiIcon(icon, 15)),
      el(
        'span',
        { className: 'item-body' },
        el('span', { className: 'item-title' }, title),
        sub ? el('span', { className: 'item-sub' }, sub) : null
      ),
      tag ? el('span', { className: 'dest-tag' }, tag) : null
    );
    btn.addEventListener('click', (e) => {
      e.stopPropagation();
      onClick(btn);
    });
    return btn;
  }

  _resolveDiagramExporter() {
    const exp = this._ctx.diagramExporter;
    if (typeof exp === 'function') return exp();
    return exp || null;
  }

  _buildReportExportUrl(format) {
    const { id, blockPath } = this._ctx;
    const blockQuery = blockPath ? `&block=${encodeURIComponent(blockPath)}` : '';
    return `/api/reports/${encodeURIComponent(id)}/export?format=${encodeURIComponent(format)}${blockQuery}`;
  }

  _renderMenu() {
    clearNode(this._panel);
    const isPreview = document.documentElement?.dataset?.dxMode === 'preview';
    const { targetType, scopeKind, id, project, title, blockPath, onPrint, standaloneHtmlGetter } = this._ctx;
    const hasServerResource = !isPreview && Boolean(id) && id !== 'welcome' && id !== 'r_local';
    const diagExp = this._resolveDiagramExporter();
    const fileBase = safeFileSlug(title || id || scopeKind);

    const headerLabel =
      scopeKind === 'diagram'
        ? 'Compartir este diagrama'
        : scopeKind === 'section'
        ? 'Solo contenido de sección'
        : scopeKind === 'free-canvas'
        ? 'Compartir este lienzo'
        : scopeKind === 'board'
        ? 'Compartir esta lámina / pantalla'
        : 'Formatos Universales';

    this._panel.appendChild(el('div', { className: 'sec-label' }, headerLabel));

    if (targetType === 'report') {
      // 1. Si es un diagrama (o sección con diagrama único), ofrecer captura directa PNG 2x y SVG vectorial
      if (diagExp) {
        this._panel.appendChild(this._makeItem({
          icon: 'image',
          title: 'Copiar imagen PNG 2× al portapapeles',
          sub: 'Pegar directo en Confluence, Docs, Slides o Chat',
          onClick: (btn) => void this._copyDiagramPng(btn, diagExp, title)
        }));

        if (scopeKind === 'diagram') {
          this._panel.appendChild(this._makeItem({
            icon: 'image',
            title: 'Descargar imagen PNG (2× HD)',
            sub: 'Imagen nítida lista para presentaciones',
            onClick: (btn) => void this._downloadDiagramPng(btn, diagExp, `${fileBase}.png`, title)
          }));

          this._panel.appendChild(this._makeItem({
            icon: 'code',
            title: 'Descargar SVG vectorial',
            sub: 'Escalable infinito con paleta Dioptra embebida',
            onClick: () => this._downloadDiagramSvg(diagExp, `${fileBase}.svg`, title)
          }));
        }
      }

      // 2. Copiar rico para Confluence / Google Docs (en reporte completo o contenido de sección)
      if (hasServerResource && (scopeKind === 'full' || scopeKind === 'section')) {
        this._panel.appendChild(this._makeItem({
          icon: 'copy',
          title: scopeKind === 'section' ? 'Copiar contenido para Confluence / Docs' : 'Copiar para Confluence / Docs',
          sub: scopeKind === 'section'
            ? 'Solo el contenido interno (HTML rico + Markdown)'
            : 'HTML semántico rico + Markdown en portapapeles',
          onClick: (btn) => void this._copyRichReport(btn, title)
        }));
      }

      // 3. Presentación .pptx (completa o recortada solo al bloque/sección)
      if (hasServerResource && (scopeKind === 'full' || Boolean(blockPath))) {
        const pptxTitle =
          scopeKind === 'diagram'
            ? 'Descargar .pptx (solo este diagrama)'
            : scopeKind === 'section'
            ? 'Descargar .pptx (solo este contenido)'
            : scopeKind === 'free-canvas'
            ? 'Descargar .pptx (solo este lienzo)'
            : 'Descargar .pptx (Slides / Confluence)';
        this._panel.appendChild(this._makeItem({
          icon: 'slides',
          title: pptxTitle,
          sub: scopeKind === 'full'
            ? 'Tablas editables DrawingML y .mp4 embebidos'
            : 'Lámina(s) individuales listas para Google Slides / PowerPoint',
          onClick: () => {
            this.close();
            triggerBrowserDownload(this._buildReportExportUrl('pptx'));
            this._flashSuccess('Descargando');
            notifyApp('Descargando presentación .pptx:', title || id);
          }
        }));
      }

      // 4. HTML autónomo offline (completo o recortado al diagrama/lienzo/sección)
      if ((hasServerResource && (scopeKind === 'full' || Boolean(blockPath))) || standaloneHtmlGetter) {
        const htmlTitle =
          scopeKind === 'full'
            ? 'Descargar Bundle Offline (.html)'
            : 'Descargar .html autónomo';
        const htmlSub =
          scopeKind === 'section'
            ? 'Archivo único interactivo solo con este contenido'
            : 'Visor interactivo autónomo sin servidor';
        this._panel.appendChild(this._makeItem({
          icon: 'package',
          title: htmlTitle,
          sub: htmlSub,
          onClick: () => {
            this.close();
            if (hasServerResource && (scopeKind === 'full' || Boolean(blockPath))) {
              triggerBrowserDownload(this._buildReportExportUrl('html'));
            } else if (standaloneHtmlGetter) {
              const rawHtml = standaloneHtmlGetter();
              if (rawHtml) {
                const href = 'data:text/html;charset=utf-8,' + encodeURIComponent(rawHtml);
                triggerBrowserDownload(href, `${fileBase}.html`);
              }
            }
            this._flashSuccess('Descargando');
            notifyApp('Descargando .html autónomo:', title || id);
          }
        }));
      }

      // 5. Imprimir / Guardar PDF (completo o aislado solo al bloque/sección)
      this._panel.appendChild(this._makeItem({
        icon: 'printer',
        title: scopeKind === 'full' ? 'Imprimir / Guardar PDF' : 'Imprimir / Guardar PDF (solo esto)',
        sub: scopeKind === 'full'
          ? 'PDF editorial vectorial · expande secciones'
          : 'Imprime únicamente este contenido sin el resto del reporte',
        onClick: () => {
          this.close();
          if (onPrint) onPrint();
          else window.print();
        }
      }));
    } else {
      // targetType === 'canvas'
      const boardFile = this._ctx.boardFile || '';
      const boardQuery = boardFile ? `&board=${encodeURIComponent(boardFile)}` : '';
      if (hasServerResource && project) {
        if (boardFile) {
          this._panel.appendChild(this._makeItem({
            icon: 'package',
            title: 'Descargar .html autónomo (solo esta lámina)',
            sub: 'Archivo único de esta pantalla / diagrama del lienzo',
            onClick: () => {
              this.close();
              triggerBrowserDownload(`/api/canvases/${encodeURIComponent(project)}/${encodeURIComponent(id)}/export?format=html${boardQuery}`);
              this._flashSuccess('Descargando');
              notifyApp('Descargando .html de la lámina:', title || boardFile);
            }
          }));
        }

        this._panel.appendChild(this._makeItem({
          icon: 'slides',
          title: boardFile ? 'Descargar .pptx (solo esta lámina)' : 'Descargar .pptx (Slides / Confluence)',
          sub: boardFile ? 'Lámina 16:9 individual + video .mp4 si existe' : 'Pantallas del lienzo + videos .mp4 embebidos',
          onClick: () => {
            this.close();
            triggerBrowserDownload(`/api/canvases/${encodeURIComponent(project)}/${encodeURIComponent(id)}/export?format=pptx${boardQuery}`);
            this._flashSuccess('Descargando');
            notifyApp('Descargando deck .pptx:', title || id);
          }
        }));

        this._panel.appendChild(this._makeItem({
          icon: 'package',
          title: 'Descargar Bundle Offline (.zip)',
          sub: 'Visor Lienzo + Prototipo + pantallas + .mp4',
          onClick: () => {
            this.close();
            triggerBrowserDownload(`/api/canvases/${encodeURIComponent(project)}/${encodeURIComponent(id)}/export?format=zip`);
            this._flashSuccess('Descargando');
            notifyApp('Descargando bundle .zip del lienzo:', title || id);
          }
        }));
      }

      this._panel.appendChild(this._makeItem({
        icon: 'printer',
        title: 'Imprimir / Guardar PDF',
        sub: 'Imprimir vista actual en el navegador',
        onClick: () => {
          this.close();
          if (onPrint) onPrint();
          else window.print();
        }
      }));
    }

    if (!hasServerResource) return;
    if (targetType === 'report' && scopeKind !== 'full' && !blockPath) return;

    this._panel.appendChild(el('div', { className: 'sep' }));
    this._panel.appendChild(el('div', { className: 'sec-label' }, 'Destinos (publishers.json)'));

    if (Array.isArray(this._destinations) && this._destinations.length > 0) {
      for (const dest of this._destinations) {
        const effFmt = targetType === 'canvas' && (dest.defaultFormat === 'html' || dest.defaultFormat === 'md')
          ? 'zip'
          : (dest.defaultFormat || 'pptx');
        this._panel.appendChild(this._makeItem({
          icon: 'share',
          title: dest.label || dest.id,
          sub: `Enviar ${scopeKind === 'full' ? '' : 'selección '}vía ${dest.kind} (.${effFmt})`,
          tag: dest.kind,
          onClick: (btn) => void this._sendToDestination(btn, dest, effFmt)
        }));
      }
    } else {
      this._panel.appendChild(this._makeItem({
        icon: 'copy',
        title: 'Configurar Drive / Confluence…',
        sub: 'Copiar comando: dioptra publishers init',
        onClick: async () => {
          try { await navigator.clipboard?.writeText('dioptra publishers init'); } catch { /* noop */ }
          this.close();
          this._flashSuccess('Copiado');
          notifyApp('Comando copiado al portapapeles:', 'dioptra publishers init');
        }
      }));
    }
  }

  async _copyDiagramPng(btn, diagExp, title) {
    btn.disabled = true;
    try {
      const rendered = await diagExp.renderPng(2);
      if (typeof ClipboardItem === 'function' && navigator.clipboard?.write && rendered?.blob) {
        await navigator.clipboard.write([new ClipboardItem({ 'image/png': rendered.blob })]);
      } else if (rendered?.dataUrl) {
        triggerBrowserDownload(rendered.dataUrl, `${safeFileSlug(title || 'diagrama')}.png`);
      }
      this.close();
      this._flashSuccess('Copiado');
      notifyApp('Diagrama PNG 2× copiado al portapapeles:', title || 'Diagrama');
    } catch (err) {
      btn.disabled = false;
      notifyApp('No se pudo copiar imagen PNG:', String(err?.message || err));
    }
  }

  async _downloadDiagramPng(btn, diagExp, filename, title) {
    btn.disabled = true;
    try {
      const rendered = await diagExp.renderPng(2);
      if (!rendered?.dataUrl) throw new Error('SVG aún no disponible');
      triggerBrowserDownload(rendered.dataUrl, filename);
      this.close();
      this._flashSuccess('Descargando');
      notifyApp('Descargando diagrama PNG 2×:', title || filename);
    } catch (err) {
      btn.disabled = false;
      notifyApp('Error al exportar PNG:', String(err?.message || err));
    }
  }

  _downloadDiagramSvg(diagExp, filename, title) {
    try {
      const svgStr = diagExp.getSvgString();
      if (!svgStr) throw new Error('SVG vacío');
      const href = 'data:image/svg+xml;charset=utf-8,' + encodeURIComponent(svgStr);
      triggerBrowserDownload(href, filename);
      this.close();
      this._flashSuccess('Descargando');
      notifyApp('Descargando diagrama SVG:', title || filename);
    } catch (err) {
      notifyApp('Error al exportar SVG:', String(err?.message || err));
    }
  }

  async _copyRichReport(btn, title) {
    btn.disabled = true;
    try {
      const resp = await fetch(this._buildReportExportUrl('clipboard'), {
        cache: 'no-store',
        headers: { Accept: 'application/json' }
      });
      if (!resp.ok) throw new Error(`HTTP ${resp.status}`);
      const payload = await resp.json();
      const htmlStr = String(payload.html || '');
      const mdStr = String(payload.markdown || '');

      if (typeof ClipboardItem === 'function' && navigator.clipboard?.write) {
        const item = new ClipboardItem({
          'text/html': new Blob([htmlStr], { type: 'text/html' }),
          'text/plain': new Blob([mdStr], { type: 'text/plain' })
        });
        await navigator.clipboard.write([item]);
      } else if (navigator.clipboard?.writeText) {
        await navigator.clipboard.writeText(mdStr);
      }
      this.close();
      this._flashSuccess('Copiado');
      notifyApp('Copiado para Confluence / Docs:', title || this._ctx.id);
    } catch (err) {
      btn.disabled = false;
      notifyApp('No se pudo copiar contenido:', String(err?.message || err));
    }
  }

  async _sendToDestination(btn, dest, format) {
    btn.disabled = true;
    const titleEl = btn.querySelector('.item-title');
    const prevText = titleEl ? titleEl.textContent : '';
    if (titleEl) titleEl.textContent = 'Enviando…';

    try {
      const resp = await dxFetchWrite(`/api/publishers/${encodeURIComponent(dest.id)}/send`, {
        method: 'POST',
        body: JSON.stringify({
          targetType: this._ctx.targetType,
          id: this._ctx.id,
          project: this._ctx.project,
          format,
          blockPath: this._ctx.blockPath || '',
          boardFile: this._ctx.boardFile || ''
        })
      });
      const data = await resp.json().catch(() => ({}));
      if (!resp.ok || !data.ok) {
        throw new Error(data.error || `HTTP ${resp.status}`);
      }
      const refLink = data.url || data.savedPath || dest.label;
      if (data.url || data.savedPath) {
        try { await navigator.clipboard?.writeText(String(data.url || data.savedPath)); } catch { /* noop */ }
      }
      this.close();
      this._flashSuccess('Enviado');
      notifyApp(`Publicado en ${dest.label || dest.id}:`, String(refLink));
    } catch (err) {
      btn.disabled = false;
      if (titleEl) titleEl.textContent = prevText;
      notifyApp(`Error enviando a ${dest.label || dest.id}:`, String(err?.message || err));
    }
  }
}

if (!customElements.get('dx-share-menu')) {
  customElements.define('dx-share-menu', DxShareMenu);
}
