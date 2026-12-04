// ==========================================================================
// DioptraEngine Viewer — ui/components/dx-report.js
// <dx-report> (§2.1 Shell — Renderizador recursivo de los 9 bloques dx-*)
// ==========================================================================

import {
  clearNode,
  createSeverityIcon,
  createUiIcon,
  el,
  normalizeReportEnvelope,
  SEV_RANK,
  SEV_SET,
  svgEl
} from './shared.js';
import './dx-share-menu.js';
import './dx-edit-eye.js';

// Texto legible del sello de severidad máxima (claves = SEV_SET de shared.js).
const SEAL_LABELS = Object.freeze({
  error: 'Crítico',
  warning: 'Advertencia',
  info: 'Informativo',
  success: 'Correcto'
});

function createPlateGem() {
  return svgEl(
    'svg',
    {
      class: 'dx-plate-gem',
      viewBox: '0 0 10 10',
      width: '10',
      height: '10',
      'aria-hidden': 'true',
      focusable: 'false'
    },
    svgEl('polygon', { points: '5,0 10,5 5,10 0,5', fill: 'currentColor' })
  );
}

const TAG_BY_BLOCK_TYPE = Object.freeze({
  kpi: 'dx-kpi-grid',
  callout: 'dx-severity-callout',
  table: 'dx-data-table',
  section: 'dx-collapsible-section',
  code: 'dx-code-view',
  diagram: 'dx-diagram-block',
  checklist: 'dx-action-checklist',
  prose: 'dx-prose-block',
  canvas: 'dx-free-canvas'
});

function formatFullTimestamp(isoStr) {
  const d = new Date(isoStr);
  if (Number.isNaN(d.getTime())) return String(isoStr ?? '');
  return d.toLocaleString('es-MX', {
    year: 'numeric',
    month: 'short',
    day: '2-digit',
    hour: '2-digit',
    minute: '2-digit',
    second: '2-digit',
    hour12: false
  });
}

function formatTimeHHMMSS(isoStr) {
  const d = new Date(isoStr);
  if (Number.isNaN(d.getTime())) return String(isoStr ?? '');
  return d.toLocaleTimeString('es-MX', {
    hour: '2-digit',
    minute: '2-digit',
    second: '2-digit',
    hour12: false
  });
}

// Clave de contenido de un bloque normalizado: dos bloques con la misma clave son
// visualmente idénticos y el nodo existente puede reutilizarse.
function blockKey(blockSpec) {
  // El linaje (bid/edits/editedRev) forma parte de la clave: un bloque reutilizado conserva su ojo.
  const l = blockSpec.lineage;
  const lin = l ? `|${l.bid}:${l.edits}:${l.editedRev}` : '';
  try {
    return `${blockSpec.t}:${JSON.stringify(blockSpec.data)}${lin}`;
  } catch {
    return `${blockSpec.t}:${Math.random()}`;
  }
}

// ---------------------------------------------------------------------------
// Ojo de actualización por bloque (S3/S4 de odd/tasks/ojo-actualizacion.md).
// El servidor anota cada bloque con `lineage {bid, edits, editedRev}` (solo en revisión > 1).
// Cada bloque con linaje se envuelve en `.dx-block-wrap` junto a un <dx-edit-eye>.
// ---------------------------------------------------------------------------
const EYE_SEEN_PREFIX = 'dx:edit-eye:seen:';
const EYE_DWELL_MS = 5000;
const memorySeen = new Map();
const groupLineages = new WeakMap();

// El bundle autónomo exportado (data-dx-mode="preview") no lleva ojos (S5).
function eyesEnabled() {
  return document.documentElement.dataset.dxMode !== 'preview';
}

function seenKey(reportId, bid) {
  return `${EYE_SEEN_PREFIX}${reportId}:${bid}`;
}

function readSeenRev(reportId, bid) {
  const key = seenKey(reportId, bid);
  let stored = 0;
  try {
    const n = Number.parseInt(window.localStorage.getItem(key) ?? '', 10);
    if (Number.isFinite(n)) stored = n;
  } catch { /* sin localStorage: solo memoria de sesión */ }
  return Math.max(stored, memorySeen.get(key) || 0);
}

function writeSeenRev(reportId, bid, rev) {
  const key = seenKey(reportId, bid);
  const next = Math.max(Number(rev) || 0, memorySeen.get(key) || 0);
  memorySeen.set(key, next);
  try { window.localStorage.setItem(key, String(next)); } catch { /* solo memoria */ }
}

function ownLineage(spec) {
  const l = spec?.lineage;
  return l && l.bid && l.edits >= 1 && l.editedRev > 0 ? l : null;
}

function descendantLineages(spec, out = []) {
  const kids = spec?.data?.blocks;
  if (spec?.t !== 'section' || !Array.isArray(kids)) return out;
  for (const child of kids) {
    const l = ownLineage(child);
    if (l) out.push(l);
    descendantLineages(child, out);
  }
  return out;
}

export function unwrapBlockEl(node) {
  return node?.classList?.contains('dx-block-wrap') ? node.firstElementChild : node;
}

function refreshGroupEye(wrap, ctx) {
  const lineages = groupLineages.get(wrap);
  if (!lineages) return;
  const section = wrap.firstElementChild;
  const fresh = lineages.filter((l) => l.editedRev > ctx.seenRev(l.bid));
  const open = section?.hasAttribute?.('open');
  // Brillo del encabezado: sección colapsada con hijos sin ver (se apaga al abrir o al quedar todo visto).
  section?.toggleAttribute?.('data-unseen', fresh.length > 0 && !open);
  const eye = wrap.querySelector(':scope > dx-edit-eye[data-kind="group"]');
  if (!eye) return;
  eye.hidden = fresh.length === 0 || Boolean(open);
  if (fresh.length === 0) return;
  eye.setAttribute('edits', String(fresh.reduce((sum, l) => sum + l.edits, 0)));
  eye.setAttribute('rev', String(Math.max(...fresh.map((l) => l.editedRev))));
  eye.setAttribute('state', 'fresh');
  const label = `Contiene ${fresh.length} ${fresh.length === 1 ? 'bloque' : 'bloques'} con cambios sin ver`;
  const action = `${label}. Activar para marcarlos como vistos`;
  eye.setAttribute('aria-label', action);
  eye.setAttribute('title', action);
}

function wrapWithEye(element, blockSpec, ctx) {
  const own = ownLineage(blockSpec);
  const below = blockSpec.t === 'section' ? descendantLineages(blockSpec) : [];
  if (!own && below.length === 0) return element;

  const wrap = document.createElement('div');
  wrap.className = 'dx-block-wrap';
  const eye = document.createElement('dx-edit-eye');
  eye.className = 'dx-block-eye';
  if (own) {
    // El ojo propio es interactivo (clic = visto); el de grupo también (clic = marcar todos sus hijos).
    eye.setAttribute('interactive', '');
    wrap.dataset.bid = own.bid;
    eye.dataset.kind = 'own';
    eye.setAttribute('edits', String(own.edits));
    eye.setAttribute('rev', String(own.editedRev));
    if (ctx.note) eye.setAttribute('note', ctx.note);
    const isFresh = own.editedRev > ctx.seenRev(own.bid);
    eye.setAttribute('state', isFresh ? 'fresh' : 'seen');
    // Ya visto: el ojo no se queda como ruido; el sombreado del texto solo vive mientras esté sin ver.
    eye.hidden = !isFresh;
    wrap.toggleAttribute('data-fresh', isFresh);
  } else {
    eye.dataset.kind = 'group';
    eye.setAttribute('interactive', '');
    eye.setAttribute('actionable', '');
    eye.setAttribute('edits', '1');
  }
  // También las secciones con ojo propio registran sus descendientes (solo para el brillo del encabezado).
  if (below.length > 0) groupLineages.set(wrap, below);
  wrap.append(element, eye);
  if (below.length > 0) refreshGroupEye(wrap, ctx);
  return wrap;
}

/**
 * Crea el nodo de un bloque (y sus hijos si es sección). Con `eyeCtx` devuelve, cuando el bloque o
 * algún descendiente tiene linaje, un `.dx-block-wrap` que contiene el bloque y su <dx-edit-eye>.
 */
export function instantiateBlockTree(blockSpec, eyeCtx = null) {
  const tagName = TAG_BY_BLOCK_TYPE[blockSpec.t];
  if (!tagName) return null;

  const element = document.createElement(tagName);
  if (blockSpec.t === 'section' && Array.isArray(blockSpec.data?.blocks)) {
    for (const childSpec of blockSpec.data.blocks) {
      const childEl = instantiateBlockTree(childSpec, eyeCtx);
      if (childEl) element.appendChild(childEl);
    }
  }
  element.data = blockSpec.data;
  return eyeCtx ? wrapWithEye(element, blockSpec, eyeCtx) : element;
}

function applyBlockShareContext(element, blockSpec, reportMeta, fallbackIndex, parentTitle = '') {
  if (!element || !blockSpec) return;
  const blockPath = typeof blockSpec.rawPath === 'string' && blockSpec.rawPath !== ''
    ? blockSpec.rawPath
    : String(fallbackIndex);
  const ownTitle = typeof blockSpec.data?.title === 'string' && blockSpec.data.title.trim()
    ? blockSpec.data.title.trim()
    : parentTitle || reportMeta.reportTitle || '';

  if ('shareContext' in element) {
    element.shareContext = {
      reportId: reportMeta.reportId,
      project: reportMeta.project,
      reportTitle: reportMeta.reportTitle,
      title: ownTitle,
      blockPath,
      onIsolatedPrint: reportMeta.onIsolatedPrint
    };
  }

  if (blockSpec.t === 'section' && Array.isArray(blockSpec.data?.blocks)) {
    // Los hijos con ojo viven dentro de un `.dx-block-wrap`: se desenvuelven para conservar los índices.
    const childElements = Array.from(element.children).map(unwrapBlockEl);
    blockSpec.data.blocks.forEach((childSpec, idx) => {
      const childEl = childElements[idx];
      if (childEl) {
        applyBlockShareContext(childEl, childSpec, reportMeta, `${blockPath}.${idx}`, ownTitle);
      }
    });
  }
}

export class DxReport extends HTMLElement {
  constructor() {
    super();
    this._envelope = null;
    this._theme = 'dark';
    this._themeBtn = null;
    this._canvasBtn = null;
    this._hasCanvas = false;
    this._canvasProject = '';
    this._lastResult = null;
    this._checkState = new Map();
    this._progressEl = null;
    this._progressLabelEl = null;
    // Los checklists emiten `dx-check` (bubbles+composed) al marcar una casilla;
    // se actualiza solo la barra de progreso, sin re-crear la cabecera.
    this.addEventListener('dx-check', (e) => {
      const id = e.detail?.id;
      if (typeof id !== 'string' || !this._checkState.has(id)) return;
      this._checkState.set(id, Boolean(e.detail?.done));
      this._updateProgress();
    });
  }

  _updateProgress() {
    if (!this._progressEl || !this._progressLabelEl) return;
    const total = this._checkState.size;
    let done = 0;
    for (const v of this._checkState.values()) if (v) done += 1;
    this._progressEl.max = total;
    this._progressEl.value = done;
    this._progressLabelEl.textContent = `${done}/${total}`;
  }

  get envelope() {
    return this._envelope;
  }

  set envelope(val) {
    this._envelope = val;
    this.render();
  }

  setThemeIndicator(theme) {
    this._theme = theme === 'light' ? 'light' : 'dark';
    if (this._themeBtn) {
      clearNode(this._themeBtn);
      const isDark = this._theme === 'dark';
      this._themeBtn.appendChild(createUiIcon(isDark ? 'sun' : 'moon', 15));
      this._themeBtn.title = isDark ? 'Tema claro' : 'Tema oscuro';
      this._themeBtn.setAttribute(
        'aria-label',
        isDark ? 'Cambiar a tema claro' : 'Cambiar a tema oscuro'
      );
    }
  }

  setCanvasAvailability(hasCanvas, project = '') {
    this._hasCanvas = Boolean(hasCanvas);
    this._canvasProject = String(project || '');
    if (this._canvasBtn) {
      this._canvasBtn.hidden = !this._hasCanvas;
    }
  }

  get warnings() {
    return this._lastResult?.warnings || [];
  }

  _printReport() {
    const sections = Array.from(this.querySelectorAll('dx-collapsible-section'));
    for (const sec of sections) {
      sec.expandForPrint?.();
    }
    try {
      window.print();
    } finally {
      for (const sec of sections) {
        sec.restoreAfterPrint?.();
      }
    }
  }

  _printIsolatedElement(targetEl) {
    if (!targetEl || !this.contains(targetEl)) {
      this._printReport();
      return;
    }
    const expandedSections = [];
    const markedAncestors = [];
    this.dataset.dxPrintIsolated = 'true';
    targetEl.dataset.dxPrintTarget = 'true';

    // Expandir la propia sección objetivo y sus sub-secciones si las hubiera
    if (targetEl.tagName === 'DX-COLLAPSIBLE-SECTION') {
      targetEl.expandForPrint?.();
      expandedSections.push(targetEl);
    }
    for (const innerSec of targetEl.querySelectorAll('dx-collapsible-section')) {
      innerSec.expandForPrint?.();
      expandedSections.push(innerSec);
    }

    // Marcar y abrir ancestros hasta llegar a .dx-report-body
    let cur = targetEl.parentElement;
    while (cur && cur !== this && !cur.classList.contains('dx-report-body')) {
      cur.dataset.dxPrintAncestor = 'true';
      markedAncestors.push(cur);
      if (cur.tagName === 'DX-COLLAPSIBLE-SECTION') {
        cur.expandForPrint?.();
        expandedSections.push(cur);
      }
      cur = cur.parentElement;
    }

    try {
      window.print();
    } finally {
      delete this.dataset.dxPrintIsolated;
      delete targetEl.dataset.dxPrintTarget;
      for (const anc of markedAncestors) {
        delete anc.dataset.dxPrintAncestor;
      }
      for (const sec of expandedSections) {
        sec.restoreAfterPrint?.();
      }
    }
  }

  // ----- Ojos de actualización por bloque -----
  _disconnectEyeObserver() {
    this._eyeObserver?.disconnect();
    this._eyeObserver = null;
    for (const t of this._eyeTimers?.values() || []) clearTimeout(t);
    this._eyeTimers = new Map();
  }

  disconnectedCallback() {
    this._disconnectEyeObserver();
  }

  _ownEyes() {
    return Array.from(this.querySelectorAll('dx-edit-eye[data-kind="own"]'));
  }

  _freshEyes() {
    return this._ownEyes().filter((e) => e.getAttribute('state') === 'fresh');
  }

  // Pasa el ojo a `seen`. `markSeen()` emite `dx-edit-eye-seen` y el listener de `_setupEyes`
  // llama a `_persistEyeSeen`; así el clic directo y el temporizador comparten una sola ruta.
  _markEyeSeen(eye) {
    if (!eye || eye.getAttribute('state') === 'seen') return;
    if (typeof eye.markSeen !== 'function') customElements.upgrade?.(eye);
    if (typeof eye.markSeen === 'function') {
      eye.markSeen();
      return;
    }
    // Respaldo si el custom element aún no está definido: marcar y persistir directamente.
    eye.setAttribute('state', 'seen');
    this._persistEyeSeen(eye);
  }

  _persistEyeSeen(eye) {
    const bid = eye.closest('.dx-block-wrap')?.dataset.bid;
    const rev = Number(eye.getAttribute('rev')) || 0;
    if (bid) writeSeenRev(this._eyeReportId, bid, rev);
    this._refreshEyeUi();
  }

  // Clic en el ojo de grupo: marca como vistos todos los linajes fresh de sus descendientes.
  _markGroupSeen(groupEye) {
    const wrap = groupEye.closest('.dx-block-wrap');
    const lineages = wrap ? groupLineages.get(wrap) : null;
    const ctx = this._eyeCtx;
    if (!lineages || !ctx) return;
    const bids = new Set();
    for (const l of lineages) {
      bids.add(l.bid);
      if (l.editedRev > ctx.seenRev(l.bid)) writeSeenRev(this._eyeReportId, l.bid, l.editedRev);
    }
    for (const eye of wrap.querySelectorAll('dx-edit-eye[data-kind="own"]')) {
      const bid = eye.closest('.dx-block-wrap')?.dataset.bid;
      if (bid && bids.has(bid) && eye.getAttribute('state') !== 'seen') eye.setAttribute('state', 'seen');
    }
    this._refreshEyeUi();
  }

  _refreshEyeUi() {
    const ctx = this._eyeCtx;
    if (!ctx) return;
    for (const wrap of this.querySelectorAll('.dx-block-wrap')) {
      if (groupLineages.has(wrap)) refreshGroupEye(wrap, ctx);
    }
    for (const e of this._ownEyes()) {
      const isFresh = e.getAttribute('state') === 'fresh';
      const w = e.closest('.dx-block-wrap');
      w?.toggleAttribute('data-fresh', isFresh);
      if (!isFresh && !e.hidden) {
        // Tras marcar como visto, el ojo se desvanece y luego sale del flujo.
        e.classList.add('dx-block-eye--leaving');
        setTimeout(() => { e.hidden = true; e.classList.remove('dx-block-eye--leaving'); }, 400);
      }
    }
    const fresh = this._freshEyes().length;
    if (this._eyeCountEl) {
      this._eyeCountEl.textContent = fresh > 0
        ? `${fresh} ${fresh === 1 ? 'cambio sin ver' : 'cambios sin ver'}`
        : 'Todo visto';
    }
    for (const b of this._eyeNavButtons || []) b.disabled = fresh === 0;
    if (this._eyeLive && this._eyeLastAnnounced !== fresh) {
      this._eyeLastAnnounced = fresh;
      this._eyeLive.textContent = fresh > 0 ? `${fresh} ${fresh === 1 ? 'cambio sin ver' : 'cambios sin ver'}` : '';
    }
  }

  _openAncestors(node) {
    let cur = node.parentElement;
    while (cur && cur !== this) {
      if (cur.tagName === 'DX-COLLAPSIBLE-SECTION' && !cur.hasAttribute('open')) cur.setAttribute('open', '');
      cur = cur.parentElement;
    }
  }

  _gotoFresh(direction) {
    const fresh = this._freshEyes();
    if (fresh.length === 0) return;
    const scroller = this;
    const mid = scroller.getBoundingClientRect().top + scroller.clientHeight / 2;
    let idx;
    if (direction === 0) {
      idx = 0;
    } else {
      const positions = fresh.map((e) => e.getBoundingClientRect().top);
      idx = direction > 0 ? positions.findIndex((p) => p > mid + 8) : positions.length - 1 - [...positions].reverse().findIndex((p) => p < mid - 8);
      if (direction > 0 && idx < 0) idx = 0;
      if (direction < 0 && (idx >= positions.length || idx < 0)) idx = positions.length - 1;
    }
    const eye = fresh[idx];
    const wrap = eye.closest('.dx-block-wrap');
    if (!wrap) return;
    this._openAncestors(wrap);
    const reduced = window.matchMedia?.('(prefers-reduced-motion: reduce)').matches;
    requestAnimationFrame(() => {
      wrap.scrollIntoView({ block: 'center', behavior: reduced ? 'auto' : 'smooth' });
      wrap.classList.remove('dx-block-wrap--flash');
      void wrap.offsetWidth;
      if (!reduced) {
        wrap.classList.add('dx-block-wrap--flash');
        wrap.addEventListener('animationend', () => wrap.classList.remove('dx-block-wrap--flash'), { once: true });
      }
    });
  }

  _setupEyes(body) {
    this._eyeNavButtons = [];
    this._eyeCountEl = null;
    this._eyeLive = null;
    this._eyeLastAnnounced = undefined;
    const eyes = this._ownEyes();
    const bar = body.querySelector('.dx-update-bar');
    if (!this._eyeCtx || (eyes.length === 0 && body.querySelectorAll('dx-edit-eye').length === 0)) return;

    if (bar) {
      const mkBtn = (text, label, dir, cls) => {
        const b = el('button', { type: 'button', className: `dx-update-nav ${cls}`, 'aria-label': label, title: label }, text);
        b.addEventListener('click', () => this._gotoFresh(dir));
        this._eyeNavButtons.push(b);
        return b;
      };
      this._eyeCountEl = el('span', { className: 'dx-update-count' }, '');
      this._eyeLive = el('span', { className: 'sr-only', 'aria-live': 'polite' }, '');
      bar.append(
        el('span', { className: 'dx-update-sep', 'aria-hidden': 'true' }, '·'),
        el(
          'div',
          { className: 'dx-update-nav-group', role: 'group', 'aria-label': 'Cambios de esta revisión' },
          mkBtn('‹', 'Cambio anterior', -1, 'dx-update-nav-prev'),
          mkBtn('Ir a lo nuevo', 'Ir al primer cambio sin ver', 0, 'dx-update-nav-main'),
          mkBtn('›', 'Cambio siguiente', 1, 'dx-update-nav-next'),
          this._eyeCountEl
        ),
        this._eyeLive
      );
    }

    // Clic en el ojo = visto. Visible >=50% durante 1200 ms = visto.
    body.addEventListener('dx-edit-eye-seen', (ev) => {
      const t = ev.target;
      if (t?.dataset?.kind === 'own') this._persistEyeSeen(t);
      else if (t?.dataset?.kind === 'group') this._markGroupSeen(t);
      else this._refreshEyeUi();
    });
    // El ojo agregado de una sección se oculta al abrirla y reaparece al cerrarla.
    body.addEventListener('dx-toggle', () => this._refreshEyeUi());
    if (typeof IntersectionObserver === 'function') {
      this._eyeObserver = new IntersectionObserver((entries) => {
        for (const entry of entries) {
          const wrap = entry.target;
          const eye = wrap.querySelector(':scope > dx-edit-eye[data-kind="own"]');
          if (!eye) continue;
          const timers = this._eyeTimers;
          if (entry.isIntersecting && entry.intersectionRatio >= 0.5) {
            if (!timers.has(wrap) && eye.getAttribute('state') === 'fresh') {
              timers.set(wrap, setTimeout(() => {
                timers.delete(wrap);
                this._markEyeSeen(eye);
              }, EYE_DWELL_MS));
            }
          } else if (timers.has(wrap)) {
            clearTimeout(timers.get(wrap));
            timers.delete(wrap);
          }
        }
      }, { root: null, threshold: [0, 0.5, 1] });
      for (const eye of eyes) {
        const wrap = eye.closest('.dx-block-wrap');
        if (wrap && eye.getAttribute('state') === 'fresh') this._eyeObserver.observe(wrap);
      }
    }
    this._refreshEyeUi();
  }

  render() {
    // Render con claves: si se vuelve a pintar el MISMO reporte (SSE, revisión
    // nueva), los bloques cuyo contenido no cambió se reutilizan tal cual, y así
    // conservan su estado (sección abierta, orden/filtro de tabla, zoom del
    // diagrama). También se conserva la posición de lectura.
    const prevId = this._renderedId;
    const prevScroll = this.scrollTop;
    const reusable = new Map();
    for (const { key, node } of this._renderedBlocks || []) {
      if (!reusable.has(key)) reusable.set(key, []);
      reusable.get(key).push(node);
    }

    clearNode(this);
    this._renderedBlocks = [];
    if (!this._envelope) return;

    const normalized = normalizeReportEnvelope(this._envelope);
    this._lastResult = normalized;

    if (!normalized.ok) {
      this.appendChild(el('div', { className: 'dx-report-error', role: 'alert' }, normalized.error));
      return;
    }

    const { report, warnings } = normalized;
    this._theme = document.documentElement.dataset.theme === 'light' ? 'light' : 'dark';

    this._themeBtn = el('button', { type: 'button', className: 'dx-theme-btn' });
    this.setThemeIndicator(this._theme);
    this._themeBtn.addEventListener('click', () => {
      this.dispatchEvent(new CustomEvent('dx-request-theme-toggle', {
        bubbles: true,
        composed: true
      }));
    });

    const actions = el('div', { className: 'dx-report-actions' });
    if (warnings.length > 0) {
      const summaryLines = warnings
        .map((w) => `[${w.action}] ${w.path}: ${w.reason}`)
        .join('\n');
      actions.appendChild(
        el(
          'span',
          { className: 'dx-warnings-pill', title: summaryLines },
          createSeverityIcon('warning', 15),
          `${warnings.length} ${warnings.length === 1 ? 'aviso' : 'avisos'}`
        )
      );
    }
    this._canvasBtn = el('button', {
      type: 'button',
      className: 'dx-ws-canvas-btn',
      hidden: !this._hasCanvas,
      title: 'Abrir lienzo interactivo del proyecto'
    }, createUiIcon('layers', 14), el('span', null, 'Lienzo'));
    this._canvasBtn.addEventListener('click', () => {
      this.dispatchEvent(new CustomEvent('dx-open-canvas', {
        bubbles: true,
        composed: true,
        detail: { project: this._canvasProject || report.project }
      }));
    });
    actions.appendChild(this._canvasBtn);

    const shareMenu = document.createElement('dx-share-menu');
    shareMenu.context = {
      targetType: 'report',
      id: report.id || '',
      project: report.project || '',
      title: report.title || '',
      onPrint: () => this._printReport()
    };
    actions.appendChild(shareMenu);
    actions.appendChild(this._themeBtn);

    const isUpdated = Number(report.revision) > 1 && Boolean(report.updatedAt);

    // normalizeReportEnvelope no propaga `maxSev` ni `model`: se leen del sobre crudo
    // y se validan; nunca se inventan.
    const rawReport = this._envelope?.report || {};
    const rawModel = typeof rawReport.model === 'string' ? rawReport.model.trim() : '';
    // Severidad sobre bloques crudos: sin `sev` explícito → null → sin sello.
    const maxSev = SEV_SET.has(rawReport.maxSev)
      ? rawReport.maxSev
      : computeMaxSeverity(rawReport.blocks);

    // Ruta de contexto: workspace › fecha · rev · modelo. Una línea ligera sobre
    // el título; el workspace es lo que agrupa los reportes en la barra lateral.
    const sep = () => el('span', { className: 'dx-crumb-sep', 'aria-hidden': 'true' }, '·');
    const plate = el(
      'div',
      { className: 'dx-report-plate dx-report-crumbs' },
      createPlateGem(),
      el('span', { className: 'dx-plate-project', title: 'Workspace' }, report.project),
      el('span', { className: 'dx-crumb-arrow', 'aria-hidden': 'true' }, '›'),
      el('time', { className: 'dx-plate-date', datetime: report.ts }, formatFullTimestamp(report.ts)),
      isUpdated ? sep() : null,
      isUpdated
        ? el('span', { className: 'dx-report-rev-inline dx-plate-rev', title: `Actualizado ${formatFullTimestamp(report.updatedAt)}` }, `rev ${report.revision}`)
        : null,
      rawModel ? sep() : null,
      rawModel ? el('span', { className: 'dx-plate-model', title: 'Modelo' }, rawModel) : null
    );

    const seal = maxSev && Object.prototype.hasOwnProperty.call(SEAL_LABELS, maxSev)
      ? el(
        'div',
        {
          className: 'dx-report-seal',
          dataset: { sev: maxSev },
          role: 'img',
          'aria-label': `Severidad máxima: ${SEAL_LABELS[maxSev]}`
        },
        createSeverityIcon(maxSev, 16),
        el('span', { className: 'dx-report-seal-label' }, SEAL_LABELS[maxSev])
      )
      : null;

    const progress = collectChecklistProgress(report.blocks);
    this._checkState = new Map();
    this._progressEl = null;
    this._progressLabelEl = null;
    let progressWrap = null;
    if (progress.total > 0) {
      progress.items.forEach((it, idx) => {
        this._checkState.set(it.id || `__chk_${idx}`, it.done);
      });
      this._progressEl = el('progress', {
        className: 'dx-progress',
        max: String(progress.total),
        value: String(progress.done),
        'aria-label': 'Progreso del checklist'
      });
      this._progressLabelEl = el('span', { className: 'dx-progress-label' }, `${progress.done}/${progress.total}`);
      progressWrap = el('div', { className: 'dx-report-progress' }, this._progressEl, this._progressLabelEl);
      this._updateProgress();
    }

    const status = el('div', { className: 'dx-report-status' }, seal, progressWrap);
    if (status.childNodes.length) actions.prepend(status);
    const header = el(
      'header',
      { className: 'dx-report-header' },
      el(
        'div',
        { className: 'dx-report-meta-group' },
        plate,
        el('h1', { className: 'dx-report-title dx-display', title: report.title }, report.title)
      ),
      actions
    );

    const body = el('main', { className: 'dx-report-body' });
    if (isUpdated) {
      const updateBarChildren = [
        el('span', { className: 'dx-update-icon' }, createUiIcon('history', 14)),
        el('span', { className: 'dx-update-label' }, 'Última actualización'),
        el('time', {
          className: 'dx-update-time',
          datetime: report.updatedAt,
          title: formatFullTimestamp(report.updatedAt)
        }, formatTimeHHMMSS(report.updatedAt)),
        el('span', { className: 'dx-update-rev' }, `rev ${report.revision}`)
      ];
      if (report.lastChange) {
        updateBarChildren.push(
          el('span', { className: 'dx-update-sep', 'aria-hidden': 'true' }, '—'),
          el('span', { className: 'dx-update-note', title: report.lastChange }, report.lastChange)
        );
      }
      body.appendChild(el('aside', {
        className: 'dx-update-bar',
        role: 'status',
        'aria-label': 'Última actualización del reporte'
      }, ...updateBarChildren));
    }

    const shareMeta = {
      reportId: report.id || '',
      project: report.project || '',
      reportTitle: report.title || '',
      onIsolatedPrint: (targetEl) => this._printIsolatedElement(targetEl)
    };
    const sameReport = prevId !== undefined && prevId === report.id;
    this._disconnectEyeObserver();
    const reportId = report.id || '';
    const eyeCtx = eyesEnabled() && Number(report.revision) > 1
      ? { note: report.lastChange || '', seenRev: (bid) => readSeenRev(reportId, bid) }
      : null;
    report.blocks.forEach((blockSpec, idx) => {
      const key = blockKey(blockSpec);
      const pool = sameReport ? reusable.get(key) : null;
      const node = pool && pool.length ? pool.shift() : instantiateBlockTree(blockSpec, eyeCtx);
      if (node) {
        applyBlockShareContext(unwrapBlockEl(node), blockSpec, shareMeta, idx);
        body.appendChild(node);
        this._renderedBlocks.push({ key, node });
      }
    });
    this._eyeReportId = reportId;
    this._eyeCtx = eyeCtx;

    // Índice del reporte: con 3+ secciones de primer nivel, una fila de enlaces
    // que abre la sección elegida y la lleva a la vista.
    const sections = this._renderedBlocks
      .map(({ node }) => unwrapBlockEl(node))
      .filter((n) => n.tagName === 'DX-COLLAPSIBLE-SECTION' && n.data?.title);
    if (sections.length >= 3) {
      const toc = el('nav', { className: 'dx-report-toc', 'aria-label': 'Índice del reporte' });
      toc.appendChild(el('span', { className: 'dx-report-toc-label' }, 'Índice'));
      const list = el('ol', { className: 'dx-report-toc-list' });
      sections.forEach((sec, i) => {
        const btn = el('button', { type: 'button', className: 'dx-report-toc-link' },
          el('span', { className: 'dx-report-toc-num' }, String(i + 1)),
          String(sec.data.title));
        btn.addEventListener('click', () => {
          sec.setAttribute('open', '');
          sec.scrollIntoView({ block: 'start' });
        });
        list.appendChild(el('li', null, btn));
      });
      toc.appendChild(list);
      const firstBlock = this._renderedBlocks[0]?.node;
      body.insertBefore(toc, firstBlock && firstBlock.parentNode === body ? firstBlock : null);
    }

    this.appendChild(header);
    this.appendChild(body);
    // Los ojos se enlazan con el cuerpo ya conectado (el contador y el observador leen el DOM vivo).
    this._setupEyes(body);
    this._renderedId = report.id;
    if (sameReport) {
      // Dos pasadas: inmediata y tras el layout (los SVG de diagramas cambian el alto).
      this.scrollTop = prevScroll;
      requestAnimationFrame(() => { this.scrollTop = prevScroll; });
    } else {
      this.scrollTop = 0;
    }
  }
}

if (!customElements.get('dx-report')) {
  customElements.define('dx-report', DxReport);
}

/**
 * Función pura: recorre recursivamente los bloques (forma normalizada `{ t, data }`
 * y forma cruda `{ t, items, blocks }`) y devuelve los ítems de checklist
 * con su estado `done`, incluyendo los anidados en `section`.
 * @param {Array} blocks
 * @returns {{done:number,total:number,items:Array<{id:string,done:boolean}>}}
 */
export function collectChecklistProgress(blocks) {
  let done = 0;
  let total = 0;
  const items = [];
  const seenIds = new Set();
  const walk = (list) => {
    if (!Array.isArray(list)) return;
    for (const b of list) {
      if (!b || typeof b !== 'object') continue;
      for (const payload of blockPayloads(b)) {
        if (b.t === 'checklist' && Array.isArray(payload.items)) {
          for (const it of payload.items) {
            if (!it || typeof it !== 'object') continue;
            const id = typeof it.id === 'string' && it.id ? it.id : '';
            // Deduplica solo si hay id; sin id cuenta por posición.
            if (id) {
              if (seenIds.has(id)) continue;
              seenIds.add(id);
            }
            const isDone = it.done === true;
            total += 1;
            if (isDone) done += 1;
            items.push({ id, done: isDone });
          }
        }
        for (const child of childLists(payload)) walk(child);
      }
    }
  };
  walk(blocks);
  return { done, total, items };
}

/**
 * Payloads de un bloque: normalizado (`b.data`, ver shared.js normalizeBlock
 * → section `{ t, data: { blocks } }`) y crudo (`b` mismo). Si ambos existen
 * se recorren los dos (sin duplicar objeto).
 */
function blockPayloads(b) {
  const out = [];
  if (b.data && typeof b.data === 'object' && !Array.isArray(b.data)) out.push(b.data);
  out.push(b);
  return out;
}

function childLists(payload) {
  const out = [];
  if (Array.isArray(payload.blocks)) out.push(payload.blocks);
  if (Array.isArray(payload.children)) out.push(payload.children);
  return out;
}

/**
 * Severidad máxima derivada de los bloques (fallback cuando `report.maxSev`
 * no viene en el sobre). Considera `sev` de bloques/sections/callouts y de
 * ítems (kpi/checklist), validado contra SEV_SET y ordenado por SEV_RANK.
 * @param {Array} blocks
 * Debe recibir bloques CRUDOS (antes de normalizar): `sev` ausente = sin
 * severidad, así el default de normalización no fabrica un "Informativo".
 * Helper único compartido con dx-app.js (timeline).
 * @returns {string|null} sev o null si ningún bloque/ítem trae sev explícito
 */
export function computeMaxSeverity(blocks) {
  let best = null;
  const consider = (sev) => {
    if (typeof sev !== 'string' || !SEV_SET.has(sev)) return;
    if (!best || (SEV_RANK[sev] || 0) > (SEV_RANK[best] || 0)) best = sev;
  };
  const walk = (list) => {
    if (!Array.isArray(list)) return;
    for (const b of list) {
      if (!b || typeof b !== 'object') continue;
      for (const payload of blockPayloads(b)) {
        consider(payload.sev);
        if (Array.isArray(payload.items)) {
          for (const it of payload.items) {
            if (it && typeof it === 'object') consider(it.sev);
          }
        }
        for (const child of childLists(payload)) walk(child);
      }
    }
  };
  walk(blocks);
  return best;
}
