import './dx-sessions.js';
// ==========================================================================
// DioptraEngine Viewer — ui/components/dx-timeline.js
// <dx-timeline> (§2.1 Shell — Historial cronológico estilo mensajería)
// v1.3.2: Vista por defecto «Hoy» (sin borrar historial), menú «⋯» en cada
// carpeta y subcarpeta (ordenar por fecha + descartar/restaurar) y tarjetas
// brillantes para reportes nuevos o actualizados aún sin revisar.
// Cumple MainCSP (style-src 'self'): cero atributos style="" en línea.
// ==========================================================================

import { clearNode, createSheet, createUiIcon, el, renderHighlightedText, SEV_SET } from './shared.js';
import './dioptra-sigil.js';

const RAIL_MAX = 10;
const ROMAN = ['I', 'II', 'III', 'IV', 'V', 'VI', 'VII', 'VIII', 'IX', 'X'];

const STORAGE_CLOSED_KEY = 'dx-closed-workspaces';
const STORAGE_DISMISSED_KEY = 'dx-dismissed-folders';
const STORAGE_FOLDER_PREFS_KEY = 'dx-folder-prefs';
const STORAGE_REVIEWED_KEY = 'dx-reviewed-revisions';

// Singletons Intl.DateTimeFormat para evitar recrear formateadores por cada ítem (~10x más rápido).
const TIME_FMT_HHMM = new Intl.DateTimeFormat('es-MX', {
  hour: '2-digit',
  minute: '2-digit',
  hour12: false
});
const DATE_FMT_SHORT = new Intl.DateTimeFormat('es-MX', {
  day: '2-digit',
  month: 'short',
  year: 'numeric'
});
const DATETIME_FMT_FULL = new Intl.DateTimeFormat('es-MX', {
  dateStyle: 'medium',
  timeStyle: 'short'
});

// Llamada protegida al sigilo: tolera ausencia del elemento o de la API.
function callSigil(s, method, ...args) {
  if (s && typeof s[method] === 'function') s[method](...args);
}

function parseTimestampMs(isoStr) {
  const ms = Date.parse(isoStr || '');
  return Number.isNaN(ms) ? NaN : ms;
}

function formatTimeHHMM(isoStr) {
  const ms = parseTimestampMs(isoStr);
  if (Number.isNaN(ms)) return '--:--';
  return TIME_FMT_HHMM.format(ms);
}

function formatDateTimeFull(isoStr) {
  const ms = parseTimestampMs(isoStr);
  if (Number.isNaN(ms)) return String(isoStr || '');
  return DATETIME_FMT_FULL.format(ms);
}

function getDayKey(dateObj) {
  return `${dateObj.getFullYear()}-${String(dateObj.getMonth() + 1).padStart(2, '0')}-${String(dateObj.getDate()).padStart(2, '0')}`;
}

function computeGroupLabel(isoStr, referenceDate) {
  const ms = parseTimestampMs(isoStr);
  if (Number.isNaN(ms)) return 'Sin fecha';
  const d = new Date(ms);

  const todayKey = getDayKey(referenceDate);
  const yesterday = new Date(referenceDate);
  yesterday.setDate(yesterday.getDate() - 1);
  const yesterdayKey = getDayKey(yesterday);
  const itemKey = getDayKey(d);

  if (itemKey === todayKey) return 'Hoy';
  if (itemKey === yesterdayKey) return 'Ayer';

  return DATE_FMT_SHORT.format(d);
}

function itemEffectiveIso(item) {
  return item?.updatedAt || item?.ts || '';
}

function itemEffectiveMs(item) {
  const ms = parseTimestampMs(itemEffectiveIso(item));
  return Number.isNaN(ms) ? 0 : ms;
}

export class DxTimeline extends HTMLElement {
  constructor() {
    super();
    this._items = [];
    this._activeId = '';
    this._query = '';
    this._filters = { project: '', tool: '', model: '' };
    this._aliasMap = new Map();
    this._parentMap = new Map();
    this._subLabelMap = new Map();
    this._displayMap = new Map();
    this._canvasProjects = new Set();
    this._sessionsEl = null;
    this._filterBarEl = null;
    this._dateBarEl = null;
    this._listEl = null;
    this._dismissedBarEl = null;
    this._dismissedDrawerOpen = false;
    this._badgeEl = null;
    this._facetsEl = null;
    this._railListEl = null;
    this._collapseBtn = null;
    this._sigilFull = null;
    this._collapsed = false;
    this._built = false;
    this._railWakeBtn = null;
    this._searchInput = null;
    this._focusIntent = false;
    this._focusRaf = 0;
    this._state = 'ready';
    this._stateOpts = {};

    // En bundles offline standalone (preview) mostramos todo; en la app viva arrancamos en «Hoy».
    const isPreview = typeof document !== 'undefined' && document.documentElement?.dataset?.dxMode === 'preview';
    this._dateScope = isPreview ? 'all' : 'today';

    this._closedGroups = DxTimeline.loadClosedGroups();
    this._dismissedFolders = DxTimeline.loadDismissedFolders();
    this._folderPrefs = DxTimeline.loadFolderPrefs();
    this._reviewedRevs = DxTimeline.loadReviewedMap();

    // Menú contextual «⋯» de carpetas/subcarpetas (CSP-safe con CSSStyleSheet adoptada).
    this._menuEl = null;
    this._menuSheet = createSheet('');
    this._openMenuTargetKey = '';
    this._onDocPointerDown = (e) => {
      if (!this._menuEl || this._menuEl.hidden) return;
      const path = typeof e.composedPath === 'function' ? e.composedPath() : [];
      if (path.includes(this._menuEl) || (this._menuAnchorBtn && path.includes(this._menuAnchorBtn))) return;
      this._closeFolderMenu();
    };
    this._onDocKeyDown = (e) => {
      if (e.key === 'Escape' && this._menuEl && !this._menuEl.hidden) {
        e.stopPropagation();
        const btn = this._menuAnchorBtn;
        this._closeFolderMenu();
        btn?.focus?.();
      }
    };
    this._onMenuViewportChange = () => {
      if (this._menuEl && !this._menuEl.hidden) this._repositionFolderMenu();
    };
  }

  connectedCallback() {
    if (!this.id) this.id = 'dx-sidebar';
    if (document.adoptedStyleSheets && !document.adoptedStyleSheets.includes(this._menuSheet)) {
      document.adoptedStyleSheets = [...document.adoptedStyleSheets, this._menuSheet];
    }
    if (!this._built) {
      this._buildShell();
      this._built = true;
    }
    this._renderList();
    if (!this._onSigilBlink) {
      this._onSigilBlink = (e) => callSigil(this._sigilFull, 'blink', e.detail?.flash !== false);
    }
    document.addEventListener('dx-sigil-blink', this._onSigilBlink);
  }

  disconnectedCallback() {
    if (this._onSigilBlink) document.removeEventListener('dx-sigil-blink', this._onSigilBlink);
    this._closeFolderMenu();
    if (this._focusRaf) {
      cancelAnimationFrame(this._focusRaf);
      this._focusRaf = 0;
    }
  }

  get items() {
    return this._items;
  }

  set items(val) {
    this._items = Array.isArray(val) ? [...val] : [];
    this._items.sort((a, b) => itemEffectiveMs(b) - itemEffectiveMs(a));
    if (!this._activeId && this._items.length > 0) {
      this._activeId = this._items[0].id;
    }
    this._scheduleRender();
  }

  get activeId() {
    return this._activeId;
  }

  set activeId(id) {
    const next = String(id ?? '');
    if (next === this._activeId) return;
    this._activeId = next;
    // Fast-path O(1): si ya hay opciones renderizadas y no hay un re-render pendiente,
    // actualizamos selección en sitio sin reconstruir todo el DOM lateral.
    if (this._built && !this._renderQueued && this._listEl && this._listEl.querySelector('[role="option"]')) {
      this._syncActiveSelectionDOM();
      return;
    }
    this._scheduleRender();
  }

  _syncActiveSelectionDOM() {
    if (!this._listEl) return;
    const prev = this._listEl.querySelectorAll('.dx-timeline-item[aria-selected="true"]');
    prev.forEach((n) => {
      n.setAttribute('aria-selected', 'false');
      n.setAttribute('tabindex', '-1');
    });
    if (this._activeId) {
      const cur = this._listEl.querySelector(`.dx-timeline-item[data-report-id="${CSS.escape(this._activeId)}"]`);
      if (cur) {
        cur.setAttribute('aria-selected', 'true');
        cur.setAttribute('tabindex', '0');
      }
    }
    this._listEl.querySelectorAll('.dx-ws').forEach((wsEl) => {
      const hasAct = Boolean(this._activeId && wsEl.querySelector(`.dx-timeline-item[data-report-id="${CSS.escape(this._activeId)}"]`));
      const head = wsEl.querySelector(':scope > .dx-ws-head-row > .dx-ws-head, :scope > .dx-ws-head');
      if (head) head.dataset.active = hasAct ? 'true' : 'false';
    });
    this._listEl.querySelectorAll('.dx-subws').forEach((subEl) => {
      const hasAct = Boolean(this._activeId && subEl.querySelector(`.dx-timeline-item[data-report-id="${CSS.escape(this._activeId)}"]`));
      const head = subEl.querySelector(':scope > .dx-subws-head-row > .dx-subws-head, :scope > .dx-subws-head');
      if (head) head.dataset.active = hasAct ? 'true' : 'false';
    });
    if (this._railListEl) {
      this._railListEl.querySelectorAll('.dx-rail-item').forEach((btn) => {
        if (btn.dataset.reportId === this._activeId) btn.setAttribute('aria-current', 'true');
        else btn.removeAttribute('aria-current');
      });
    }
  }

  // Agrupa en un solo pintado los cambios hechos en el mismo ciclo (items + activeId).
  _scheduleRender() {
    if (!this._built || this._renderQueued) return;
    this._renderQueued = true;
    queueMicrotask(() => {
      this._renderQueued = false;
      this._renderList();
    });
  }

  // --- Estado de lectura / revisión (tarjetas brillantes) --------------------

  static loadReviewedMap() {
    try {
      const raw = localStorage.getItem(STORAGE_REVIEWED_KEY);
      if (!raw) return null; // null indica primera ejecución sin línea base aún
      const parsed = JSON.parse(raw);
      if (!parsed || typeof parsed !== 'object') return new Map();
      const map = new Map();
      for (const [k, v] of Object.entries(parsed)) {
        const n = Number(v);
        if (k && Number.isFinite(n)) map.set(k, n);
      }
      return map;
    } catch {
      return new Map();
    }
  }

  _persistReviewedMap() {
    if (!this._reviewedRevs) return;
    try {
      const obj = {};
      // Acotar a las últimas 800 entradas para mantener localStorage ligero
      const entries = [...this._reviewedRevs.entries()];
      const start = Math.max(0, entries.length - 800);
      for (let i = start; i < entries.length; i++) {
        obj[entries[i][0]] = entries[i][1];
      }
      localStorage.setItem(STORAGE_REVIEWED_KEY, JSON.stringify(obj));
    } catch {
      // Ignorado si localStorage no está disponible
    }
  }

  // Siembra la línea base solo la primera vez que se estrena la función, para que
  // reportes antiguos no aparezcan todos brillando; en recargas posteriores respeta
  // cualquier reporte nuevo que haya quedado pendiente de revisar.
  seedReviewedBaseline(items) {
    const list = Array.isArray(items) ? items : [];
    if (this._reviewedRevs === null) {
      this._reviewedRevs = new Map();
      for (const it of list) {
        if (it?.id) {
          this._reviewedRevs.set(it.id, Math.max(1, Number(it.revision) || 1));
        }
      }
      this._persistReviewedMap();
      return;
    }
    // Si ya había mapa persistido, los reportes históricos previos al mapa sin entrada explícita
    // que NO sean de hoy se marcan revisados para no contaminar el historial antiguo.
    const todayKey = getDayKey(new Date());
    let mutated = false;
    for (const it of list) {
      if (!it?.id || this._reviewedRevs.has(it.id)) continue;
      const ms = itemEffectiveMs(it);
      const isToday = ms > 0 && getDayKey(new Date(ms)) === todayKey;
      if (!isToday) {
        this._reviewedRevs.set(it.id, Math.max(1, Number(it.revision) || 1));
        mutated = true;
      }
    }
    if (mutated) this._persistReviewedMap();
  }

  _ensureReviewedMap() {
    if (!this._reviewedRevs) this._reviewedRevs = new Map();
    return this._reviewedRevs;
  }

  isItemUnread(item) {
    if (!item?.id) return false;
    if (document.documentElement?.dataset?.dxMode === 'preview') return false;
    const map = this._ensureReviewedMap();
    const curRev = Math.max(1, Number(item.revision) || 1);
    if (!map.has(item.id)) return true;
    return map.get(item.id) < curRev;
  }

  markReportUnread(id, revision = 1) {
    if (!id) return;
    const map = this._ensureReviewedMap();
    const targetRev = Math.max(0, (Number(revision) || 1) - 1);
    map.set(id, targetRev);
    this._persistReviewedMap();
    this._scheduleRender();
  }

  markReportReviewed(id, revision = 1) {
    if (!id) return;
    const map = this._ensureReviewedMap();
    const summaryItem = this._items.find((it) => it.id === id);
    const rev = Math.max(1, Number(revision) || Number(summaryItem?.revision) || 1);
    const prev = map.get(id);
    if (prev !== undefined && prev >= rev) return;
    map.set(id, rev);
    this._persistReviewedMap();
    this._scheduleRender();
  }

  // Llamado desde el botón «Abrir →» del Toast: revela su carpeta/alcance si estaba oculta y abre el reporte.
  revealAndSelectReport(id) {
    if (!id) return;
    const item = this._items.find((it) => it.id === id);
    if (item) {
      const ck = this._canonicalKey(item.project || 'dioptra');
      const pk = this._parentMap.get(ck) || '';
      let prefsChanged = false;
      if (this._dismissedFolders.delete(ck)) prefsChanged = true;
      if (pk && this._dismissedFolders.delete(pk)) prefsChanged = true;
      if (prefsChanged) this._saveDismissedFolders();

      let closedChanged = false;
      if (this._closedGroups.delete(ck)) closedChanged = true;
      if (pk && this._closedGroups.delete(pk)) closedChanged = true;
      if (closedChanged) this._saveClosedGroups();

      const todayKey = getDayKey(new Date());
      if (!this._isItemVisibleByDate(item, pk || ck, todayKey)) {
        this._dateScope = 'all';
      }
      if (this._filters.project && this._filters.project !== ck && this._filters.project !== pk) {
        this._filters.project = '';
      }
    }
    this._activeId = id;
    this.markReportReviewed(id, item?.revision || 1);
    this._renderList();
    requestAnimationFrame(() => {
      const opt = this._listEl?.querySelector(`[data-report-id="${CSS.escape(id)}"]`);
      opt?.scrollIntoView?.({ block: 'nearest', behavior: 'smooth' });
    });
    this.dispatchEvent(new CustomEvent('dx-select-report', {
      bubbles: true,
      composed: true,
      detail: { id }
    }));
  }

  // --- Persistencia de carpetas cerradas, descartadas y orden por fecha ------

  static loadClosedGroups() {
    try {
      const raw = localStorage.getItem(STORAGE_CLOSED_KEY);
      const arr = raw ? JSON.parse(raw) : [];
      return new Set(Array.isArray(arr) ? arr : []);
    } catch {
      return new Set();
    }
  }

  _saveClosedGroups() {
    try {
      localStorage.setItem(STORAGE_CLOSED_KEY, JSON.stringify([...this._closedGroups]));
    } catch {
      // Ignorado
    }
  }

  static loadDismissedFolders() {
    try {
      const raw = localStorage.getItem(STORAGE_DISMISSED_KEY);
      const arr = raw ? JSON.parse(raw) : [];
      return new Set(Array.isArray(arr) ? arr : []);
    } catch {
      return new Set();
    }
  }

  _saveDismissedFolders() {
    try {
      localStorage.setItem(STORAGE_DISMISSED_KEY, JSON.stringify([...this._dismissedFolders]));
    } catch {
      // Ignorado
    }
  }

  static loadFolderPrefs() {
    try {
      const raw = localStorage.getItem(STORAGE_FOLDER_PREFS_KEY);
      const parsed = raw ? JSON.parse(raw) : {};
      const map = new Map();
      if (parsed && typeof parsed === 'object') {
        for (const [k, v] of Object.entries(parsed)) {
          if (k && v && typeof v === 'object') {
            map.set(k, {
              sortDir: v.sortDir === 'asc' ? 'asc' : 'desc',
              dateMode: v.dateMode === 'all' || v.dateMode === 'today' ? v.dateMode : 'inherit'
            });
          }
        }
      }
      return map;
    } catch {
      return new Map();
    }
  }

  _saveFolderPrefs() {
    try {
      const obj = {};
      for (const [k, v] of this._folderPrefs.entries()) {
        if (v.sortDir !== 'desc' || v.dateMode !== 'inherit') {
          obj[k] = v;
        }
      }
      localStorage.setItem(STORAGE_FOLDER_PREFS_KEY, JSON.stringify(obj));
    } catch {
      // Ignorado
    }
  }

  _getFolderPref(key) {
    return this._folderPrefs.get(key) || { sortDir: 'desc', dateMode: 'inherit' };
  }

  _setFolderPref(key, patch) {
    const cur = this._getFolderPref(key);
    const next = { ...cur, ...patch };
    this._folderPrefs.set(key, next);
    this._saveFolderPrefs();
    this._renderList();
  }

  _dismissFolder(key, label) {
    if (!key) return;
    this._dismissedFolders.add(key);
    this._saveDismissedFolders();
    this._closeFolderMenu();
    this._renderList();
    window.dispatchEvent(new CustomEvent('dx-notify', {
      detail: {
        prefix: 'Carpeta descartada (guardada en disco):',
        accent: label || key
      }
    }));
  }

  _restoreFolder(key) {
    if (!key) return;
    this._dismissedFolders.delete(key);
    if (this._dismissedFolders.size === 0) this._dismissedDrawerOpen = false;
    this._saveDismissedFolders();
    this._renderList();
  }

  _restoreAllFolders() {
    this._dismissedFolders.clear();
    this._dismissedDrawerOpen = false;
    this._saveDismissedFolders();
    this._renderList();
  }

  _markFolderReviewed(items) {
    const map = this._ensureReviewedMap();
    for (const it of items) {
      if (it?.id) map.set(it.id, Math.max(1, Number(it.revision) || 1));
    }
    this._persistReviewedMap();
    this._closeFolderMenu();
    this._renderList();
  }

  // --- Menú emergente «⋯» en carpetas y subcarpetas --------------------------

  _ensureFolderMenu() {
    if (this._menuEl?.isConnected) return this._menuEl;
    const menu = el('div', {
      className: 'dx-folder-menu',
      role: 'menu',
      hidden: true
    });
    document.body.appendChild(menu);
    this._menuEl = menu;
    return menu;
  }

  _repositionFolderMenu() {
    if (!this._menuEl || this._menuEl.hidden || !this._menuAnchorBtn?.isConnected) {
      this._closeFolderMenu();
      return;
    }
    const r = this._menuAnchorBtn.getBoundingClientRect();
    const menuRect = this._menuEl.getBoundingClientRect();
    const mw = menuRect.width || 228;
    const mh = menuRect.height || 240;
    const vw = window.innerWidth || 1280;
    const vh = window.innerHeight || 800;

    let left = Math.round(r.right - mw);
    if (left < 8) left = Math.round(r.left);
    if (left + mw > vw - 8) left = Math.max(8, vw - mw - 8);

    let top = Math.round(r.bottom + 4);
    if (top + mh > vh - 8 && r.top - mh - 4 >= 8) {
      top = Math.round(r.top - mh - 4);
    }
    this._menuSheet.replaceSync(
      `.dx-folder-menu { --dx-fmenu-left: ${left}px; --dx-fmenu-top: ${top}px; }`
    );
  }

  _closeFolderMenu() {
    if (this._menuAnchorBtn) {
      this._menuAnchorBtn.setAttribute('aria-expanded', 'false');
      this._menuAnchorBtn = null;
    }
    this._openMenuTargetKey = '';
    if (this._menuEl) {
      this._menuEl.hidden = true;
      clearNode(this._menuEl);
    }
    document.removeEventListener('pointerdown', this._onDocPointerDown, true);
    document.removeEventListener('keydown', this._onDocKeyDown, true);
    window.removeEventListener('resize', this._onMenuViewportChange);
    this._listEl?.removeEventListener('scroll', this._onMenuViewportChange);
  }

  _openFolderMenu(anchorBtn, { key, name, isSub = false, items = [] }) {
    if (this._openMenuTargetKey === key && this._menuEl && !this._menuEl.hidden) {
      this._closeFolderMenu();
      return;
    }
    this._closeFolderMenu();

    const menu = this._ensureFolderMenu();
    this._menuAnchorBtn = anchorBtn;
    this._openMenuTargetKey = key;
    anchorBtn.setAttribute('aria-expanded', 'true');

    const pref = this._getFolderPref(key);
    const unreadItems = items.filter((it) => this.isItemUnread(it));

    const makeMenuItem = (label, checked, onSelect, extraClass = '', iconName = '') => {
      const btn = el(
        'button',
        {
          type: 'button',
          className: `dx-fmenu-item ${extraClass}`.trim(),
          role: 'menuitemradio',
          'aria-checked': checked ? 'true' : 'false'
        },
        iconName
          ? createUiIcon(iconName, 13)
          : el('span', { className: 'dx-fmenu-check', 'aria-hidden': 'true' }, checked ? '✓' : ''),
        el('span', { className: 'dx-fmenu-label' }, label)
      );
      btn.addEventListener('click', (ev) => {
        ev.stopPropagation();
        onSelect();
      });
      return btn;
    };

    menu.appendChild(el('div', { className: 'dx-fmenu-head' }, name));

    menu.appendChild(el('div', { className: 'dx-fmenu-sec' }, 'Ordenar por fechas'));
    menu.appendChild(
      makeMenuItem('↓ Más recientes primero', pref.sortDir === 'desc', () => {
        this._setFolderPref(key, { sortDir: 'desc' });
        this._closeFolderMenu();
      })
    );
    menu.appendChild(
      makeMenuItem('↑ Más antiguos primero', pref.sortDir === 'asc', () => {
        this._setFolderPref(key, { sortDir: 'asc' });
        this._closeFolderMenu();
      })
    );

    menu.appendChild(el('div', { className: 'dx-fmenu-sep', role: 'separator' }));
    menu.appendChild(el('div', { className: 'dx-fmenu-sec' }, 'Fechas visibles aquí'));
    const globalLabel = this._dateScope === 'today' ? 'Hoy' : 'Historial';
    menu.appendChild(
      makeMenuItem(`Según vista global (${globalLabel})`, pref.dateMode === 'inherit', () => {
        this._setFolderPref(key, { dateMode: 'inherit' });
        this._closeFolderMenu();
      })
    );
    menu.appendChild(
      makeMenuItem('Mostrar todas las fechas', pref.dateMode === 'all', () => {
        this._setFolderPref(key, { dateMode: 'all' });
        this._closeFolderMenu();
      })
    );
    menu.appendChild(
      makeMenuItem('Solo trabajados hoy', pref.dateMode === 'today', () => {
        this._setFolderPref(key, { dateMode: 'today' });
        this._closeFolderMenu();
      })
    );

    menu.appendChild(el('div', { className: 'dx-fmenu-sep', role: 'separator' }));
    if (unreadItems.length > 0) {
      const markReadBtn = el(
        'button',
        { type: 'button', className: 'dx-fmenu-item', role: 'menuitem' },
        createUiIcon('check', 13),
        el('span', { className: 'dx-fmenu-label' }, `Marcar revisada (${unreadItems.length})`)
      );
      markReadBtn.addEventListener('click', (ev) => {
        ev.stopPropagation();
        this._markFolderReviewed(unreadItems);
      });
      menu.appendChild(markReadBtn);
    }

    const dismissBtn = el(
      'button',
      {
        type: 'button',
        className: 'dx-fmenu-item dx-fmenu-danger',
        role: 'menuitem',
        title: 'Oculta esta carpeta del panel lateral sin borrar sus archivos .md ni registros'
      },
      createUiIcon('eye-off', 13),
      el('span', { className: 'dx-fmenu-label' }, isSub ? 'Descartar subcarpeta' : 'Descartar carpeta')
    );
    dismissBtn.addEventListener('click', (ev) => {
      ev.stopPropagation();
      this._dismissFolder(key, name);
    });
    menu.appendChild(dismissBtn);

    menu.hidden = false;
    this._repositionFolderMenu();

    document.addEventListener('pointerdown', this._onDocPointerDown, true);
    document.addEventListener('keydown', this._onDocKeyDown, true);
    window.addEventListener('resize', this._onMenuViewportChange, { passive: true });
    this._listEl?.addEventListener('scroll', this._onMenuViewportChange, { passive: true });
  }

  _buildShell() {
    clearNode(this);

    this._sigilFull = el('dx-sigil', { className: 'dx-codex-sigil', size: 'full' });
    this._badgeEl = el('span', { className: 'dx-brand-badge' }, '0');
    this._brandMetaEl = el('span', { className: 'dx-brand-meta' });
    const codexHead = el(
      'div',
      { className: 'dx-codex-head' },
      this._sigilFull,
      el(
        'div',
        { className: 'dx-codex-text' },
        el('span', { className: 'dx-codex-title' }, 'DIOPTRA'),
        el('span', { className: 'dx-codex-sub' }, this._badgeEl, this._brandMetaEl)
      )
    );

    this._collapseBtn = el('button', {
      type: 'button',
      className: 'dx-collapse-btn',
      'aria-controls': 'dx-sidebar',
      'aria-expanded': this._collapsed ? 'false' : 'true',
      'aria-label': this._collapsed ? 'Expandir panel' : 'Contraer panel'
    }, createUiIcon('chevron', 16));
    this._collapseBtn.addEventListener('click', () => this._emitToggle());

    const header = el(
      'header',
      { className: 'dx-sidebar-brand' },
      codexHead,
      this._collapseBtn
    );

    const railWake = el(
      'button',
      { type: 'button', className: 'dx-rail-wake', 'aria-label': 'Expandir panel' },
      el('dx-sigil', { size: 'mark', state: 'asleep', decorative: true })
    );
    railWake.addEventListener('click', () => this._emitToggle());
    this._railWakeBtn = railWake;
    this._railListEl = el('nav', { className: 'dx-rail-list', 'aria-label': 'Reportes recientes' });
    const rail = el('div', { className: 'dx-rail' }, railWake, this._railListEl);

    const searchIcon = createUiIcon('search', 15);
    searchIcon.setAttribute('class', 'dx-search-icon');
    const searchInput = el('input', {
      type: 'search',
      className: 'dx-search-input',
      placeholder: 'Buscar por título o proyecto…',
      'aria-label': 'Buscar reportes por título o proyecto'
    });
    this._searchInput = searchInput;
    searchInput.addEventListener('input', () => {
      clearTimeout(this._searchTimer);
      this._searchTimer = setTimeout(() => {
        this._query = searchInput.value.trim();
        this._renderList();
        this._searchServer(this._query);
      }, 120);
    });

    const searchBar = el(
      'div',
      { className: 'dx-sidebar-search' },
      el('div', { className: 'dx-search-wrap' }, searchIcon, searchInput)
    );

    // Conmutador principal «Hoy» (por defecto) vs «Historial» (todo sigue guardado).
    this._dateBarEl = el('div', {
      className: 'dx-date-scope-bar',
      role: 'group',
      'aria-label': 'Alcance temporal de reportes'
    });

    this._facetsEl = el('div', { className: 'dx-facets', role: 'group', 'aria-label': 'Filtrar por herramienta y modelo' });
    this._filtersSummaryEl = el('span', { className: 'dx-filters-active' });
    this._filtersEl = el(
      'details',
      { className: 'dx-filters' },
      el('summary', { className: 'dx-filters-summary' }, createUiIcon('chevron', 12), 'Filtros', this._filtersSummaryEl),
      this._facetsEl
    );

    this._listEl = el('div', {
      className: 'dx-timeline-list',
      role: 'listbox',
      'aria-label': 'Historial cronológico de reportes'
    });

    this._listEl.addEventListener('keydown', (e) => this._handleKeyDown(e));
    this._listEl.addEventListener('mouseleave', () => callSigil(this._sigilFull, 'release'));

    this._dismissedBarEl = el('div', { className: 'dx-dismissed-bar', hidden: true });

    this.appendChild(header);
    this.appendChild(rail);
    this.appendChild(searchBar);
    this.appendChild(this._dateBarEl);
    this.appendChild(this._filtersEl);
    this._sessionsEl = document.createElement('dx-sessions');
    this.appendChild(this._sessionsEl);
    this._filterBarEl = el('div', { className: 'dx-session-filter-bar', hidden: true });
    this.appendChild(this._filterBarEl);
    this.appendChild(this._listEl);
    this.appendChild(this._dismissedBarEl);

    this.addEventListener('dx-focus-workspace', (e) => {
      const targetRaw = e.detail?.project || '';
      const key = this._canonicalKey(targetRaw);
      if (!key) return;
      const parent = e.detail?.parentWorkspace
        ? this._canonicalKey(e.detail.parentWorkspace)
        : (this._parentMap.get(key) || '');
      if (this._filters.project === key) {
        this._filters.project = '';
      } else {
        this._filters.project = key;
        this._closedGroups.delete(key);
        this._dismissedFolders.delete(key);
        if (parent) {
          this._closedGroups.delete(parent);
          this._dismissedFolders.delete(parent);
        }
        this._saveClosedGroups();
        this._saveDismissedFolders();
      }
      this._sessionsEl?.setActiveProject?.(this._filters.project);
      this._renderList();
      this.dispatchEvent(new CustomEvent('dx-filter-change', {
        bubbles: true,
        composed: true,
        detail: { ...this._filters }
      }));
    });
  }

  _emitToggle() {
    this._focusIntent = true;
    this.dispatchEvent(new CustomEvent('dx-toggle-sidebar', { bubbles: true, composed: true, detail: {} }));
    this._focusIntent = false;
  }

  setCollapsed(collapsed) {
    const next = Boolean(collapsed);
    const changed = next !== this._collapsed;
    const active = document.activeElement;
    const focusInside = Boolean(active && active !== document.body && this.contains(active));
    const shouldMoveFocus = changed && (focusInside || this._focusIntent);
    this._focusIntent = false;

    this._collapsed = next;
    if (this._collapsed) this._closeFolderMenu();
    if (this._collapseBtn) {
      this._collapseBtn.setAttribute('aria-expanded', this._collapsed ? 'false' : 'true');
      this._collapseBtn.setAttribute('aria-label', this._collapsed ? 'Expandir panel' : 'Contraer panel');
    }
    callSigil(this._sigilFull, this._collapsed ? 'sleep' : 'wake');

    if (shouldMoveFocus) {
      if (this._focusRaf) cancelAnimationFrame(this._focusRaf);
      this._focusRaf = requestAnimationFrame(() => {
        this._focusRaf = 0;
        const target = this._collapsed ? this._railWakeBtn : this._collapseBtn;
        if (target && target.isConnected && typeof target.focus === 'function') target.focus();
      });
    }
  }

  setState(kind, { message, onRetry } = {}) {
    const safe = kind === 'loading' || kind === 'error' ? kind : 'ready';
    this._state = safe;
    this._stateOpts = {
      message: typeof message === 'string' && message.trim() ? message.trim() : '',
      onRetry: typeof onRetry === 'function' ? onRetry : null
    };
    if (this._built) this._renderList();
  }

  get state() {
    return this._state;
  }

  _clearFilters() {
    this._query = '';
    if (this._searchInput) this._searchInput.value = '';
    this._filters = { project: '', tool: '', model: '' };
    this._renderList();
    this.dispatchEvent(new CustomEvent('dx-filter-change', {
      bubbles: true,
      composed: true,
      detail: { ...this._filters }
    }));
    if (this._searchInput && typeof this._searchInput.focus === 'function') this._searchInput.focus();
  }

  _setListSemantics(isListbox) {
    if (!this._listEl) return;
    if (isListbox) {
      this._listEl.setAttribute('role', 'listbox');
      this._listEl.setAttribute('aria-label', 'Historial cronológico de reportes');
    } else {
      this._listEl.removeAttribute('role');
      this._listEl.removeAttribute('aria-label');
    }
  }

  _renderStateView(kind) {
    if (kind === 'loading') {
      const skels = [];
      for (let i = 0; i < 5; i++) skels.push(el('div', { className: 'dx-skel', 'aria-hidden': 'true' }));
      return el(
        'div',
        { className: 'dx-timeline-state', 'data-kind': 'loading', 'aria-busy': 'true' },
        el('span', { className: 'sr-only', role: 'status' }, 'Cargando reportes…'),
        skels
      );
    }
    if (kind === 'error') {
      const retry = el('button', { type: 'button', className: 'dx-timeline-retry' }, 'Reintentar');
      const onRetry = this._stateOpts.onRetry;
      if (onRetry) {
        retry.addEventListener('click', () => onRetry());
      } else {
        retry.disabled = true;
      }
      return el(
        'div',
        { className: 'dx-timeline-state', 'data-kind': 'error', role: 'alert' },
        el('p', { className: 'dx-timeline-state-msg' }, this._stateOpts.message || 'No se pudieron cargar los reportes.'),
        retry
      );
    }
    return null;
  }

  _renderEmptyView({ nonDismissedTotal = 0 } = {}) {
    if (this._items.length === 0) {
      return el(
        'div',
        { className: 'dx-timeline-state', 'data-kind': 'empty' },
        el('p', { className: 'dx-timeline-state-msg' }, 'Aún no hay reportes')
      );
    }
    if (this._dateScope === 'today' && !this._query && nonDismissedTotal > 0) {
      const showHistoryBtn = el(
        'button',
        { type: 'button', className: 'dx-timeline-clear' },
        `Ver historial guardado (${nonDismissedTotal})`
      );
      showHistoryBtn.addEventListener('click', () => {
        this._dateScope = 'all';
        this._renderList();
      });
      return el(
        'div',
        { className: 'dx-timeline-state', 'data-kind': 'empty-today' },
        el('p', { className: 'dx-timeline-state-msg' }, 'Sin actividad registrada hoy'),
        el('p', { className: 'dx-timeline-state-sub' }, `Todo sigue guardado (${nonDismissedTotal} reportes en historial).`),
        showHistoryBtn
      );
    }
    if (nonDismissedTotal === 0 && this._dismissedFolders.size > 0) {
      const restoreBtn = el(
        'button',
        { type: 'button', className: 'dx-timeline-clear' },
        `Restaurar carpetas (${this._dismissedFolders.size})`
      );
      restoreBtn.addEventListener('click', () => this._restoreAllFolders());
      return el(
        'div',
        { className: 'dx-timeline-state', 'data-kind': 'empty' },
        el('p', { className: 'dx-timeline-state-msg' }, 'Todas las carpetas con reportes están descartadas'),
        restoreBtn
      );
    }
    const clearBtn = el('button', { type: 'button', className: 'dx-timeline-clear' }, 'Limpiar filtros');
    clearBtn.addEventListener('click', () => this._clearFilters());
    return el(
      'div',
      { className: 'dx-timeline-state', 'data-kind': 'empty' },
      el('p', { className: 'dx-timeline-state-msg' }, 'Sin coincidencias'),
      clearBtn
    );
  }

  celebrate() {
    callSigil(this._sigilFull, 'celebrate');
  }

  _attendTo(node) {
    const r = node?.getBoundingClientRect?.();
    if (!r) return;
    callSigil(this._sigilFull, 'attend', r.left + r.width / 2, r.top + r.height / 2);
  }

  _activateFromClick(id, { fromRail = false } = {}) {
    callSigil(this._sigilFull, 'blink', false);
    this._selectId(id, !fromRail);
    if (fromRail) {
      this._railListEl?.querySelector('[data-report-id="' + CSS.escape(id) + '"]')?.focus();
    }
  }

  _renderRail(filtered) {
    if (!this._railListEl) return;
    clearNode(this._railListEl);
    filtered.slice(0, RAIL_MAX).forEach((item, i) => {
      const unread = this.isItemUnread(item);
      const btn = el('button', {
        type: 'button',
        className: 'dx-rail-item',
        'aria-label': item.title || item.id,
        'aria-current': item.id === this._activeId ? 'true' : null,
        dataset: { reportId: item.id, unread: unread ? 'true' : 'false' }
      }, ROMAN[i]);
      btn.addEventListener('click', () => this._activateFromClick(item.id, { fromRail: true }));
      this._railListEl.appendChild(btn);
    });
  }

  static projectKey(name) {
    return String(name ?? '')
      .toLowerCase()
      .normalize('NFD')
      .replace(/[\u0300-\u036f]/g, '')
      .replace(/[^a-z0-9]+/g, '-')
      .replace(/^-+|-+$/g, '');
  }

  setWorkspaceMeta(projects) {
    this._aliasMap.clear();
    this._parentMap.clear();
    this._subLabelMap.clear();
    this._displayMap.clear();
    this._canvasProjects.clear();
    for (const p of Array.isArray(projects) ? projects : []) {
      if (!p || !p.key) continue;
      const canon = DxTimeline.projectKey(p.key);
      if (!canon) continue;
      if (p.name) this._displayMap.set(canon, p.name);
      if (Array.isArray(p.aliases)) {
        for (const a of p.aliases) {
          const ak = DxTimeline.projectKey(a);
          if (ak) this._aliasMap.set(ak, canon);
        }
      }
      if (p.parentKey) {
        const pk = DxTimeline.projectKey(p.parentKey);
        if (pk && pk !== canon) {
          this._parentMap.set(canon, pk);
          this._subLabelMap.set(canon, p.subLabel || canon.replace(new RegExp(`^${pk}-`), '') || p.name || canon);
        }
      }
      if (p.hasCanvas) this._canvasProjects.add(canon);
    }
    this._scheduleRender();
  }

  _canonicalKey(name) {
    const raw = DxTimeline.projectKey(name || 'dioptra');
    return this._aliasMap.get(raw) || raw;
  }

  _isFolderDismissedForItem(it) {
    if (this._filters.project) return false;
    const ck = this._canonicalKey(it.project || 'dioptra');
    if (this._dismissedFolders.has(ck)) return true;
    const pk = this._parentMap.get(ck) || '';
    if (pk && this._dismissedFolders.has(pk)) return true;
    return false;
  }

  _isItemVisibleByDate(it, folderKey, todayKey) {
    // Al buscar texto explícito, se busca sobre todo el historial para hallar al instante cualquier reporte guardado.
    if (this._query) return true;
    // Un reporte sin revisar recién llegado siempre permanece visible para no perder su brillo.
    if (this.isItemUnread(it)) return true;
    const ck = this._canonicalKey(it.project || 'dioptra');
    const subPref = this._folderPrefs.get(ck);
    const rootPref = folderKey && folderKey !== ck ? this._folderPrefs.get(folderKey) : null;
    const effMode =
      subPref && subPref.dateMode !== 'inherit'
        ? subPref.dateMode
        : rootPref && rootPref.dateMode !== 'inherit'
          ? rootPref.dateMode
          : this._dateScope;
    if (effMode === 'all') return true;
    const ms = itemEffectiveMs(it);
    if (!ms) return false;
    return getDayKey(new Date(ms)) === todayKey;
  }

  _matches(it, skip = '') {
    const f = this._filters;
    if (skip !== 'project' && f.project) {
      const ck = this._canonicalKey(it.project || 'dioptra');
      const pk = this._parentMap.get(ck) || '';
      if (ck !== f.project && pk !== f.project) return false;
    }
    if (skip !== 'tool' && f.tool && String(it.tool ?? '').toLowerCase() !== f.tool.toLowerCase()) return false;
    if (skip !== 'model' && f.model && String(it.model ?? '').toLowerCase() !== f.model.toLowerCase()) return false;
    return true;
  }

  _getBaseItemsAfterDismiss() {
    const base = this._items.filter((it) => this._matches(it) && !this._isFolderDismissedForItem(it));
    if (!this._query) return base;
    const q = this._query.toLowerCase();
    const hits = this._serverQuery === this._query ? this._serverHits : null;
    const local = base.filter((it) => {
      const hay = [it.title, it.project, it.tool, it.model]
        .map((v) => String(v ?? '').toLowerCase());
      return hay.some((s) => s.includes(q)) || Boolean(hits && hits.has(it.id));
    });
    if (hits) {
      const known = new Set(this._items.map((it) => it.id));
      for (const it of this._serverItems || []) {
        if (!known.has(it.id) && this._matches(it) && !this._isFolderDismissedForItem(it)) local.push(it);
      }
    }
    return local;
  }

  async _searchServer(query) {
    const seq = (this._searchSeq = (this._searchSeq || 0) + 1);
    if (!query || query.length < 2) {
      this._serverQuery = '';
      this._serverHits = null;
      this._serverItems = [];
      return;
    }
    try {
      const resp = await fetch(`/api/reports?q=${encodeURIComponent(query)}&limit=50`, { headers: { Accept: 'application/json' } });
      if (!resp.ok || seq !== this._searchSeq) return;
      const data = await resp.json();
      const items = Array.isArray(data) ? data : (data.reports || data.items || []);
      this._serverQuery = query;
      this._serverHits = new Set(items.map((it) => it.id));
      this._serverItems = items;
      this._renderList();
    } catch {
      // Sin servidor: se queda solo el filtro local.
    }
  }

  _setFilter(name, value) {
    this._filters[name] = this._filters[name] === value ? '' : value;
    this._renderList();
    this.dispatchEvent(new CustomEvent('dx-filter-change', {
      bubbles: true,
      composed: true,
      detail: { ...this._filters }
    }));
  }

  _chipButton(label, pressed, onClick, extraClass = '', count = null) {
    const btn = el(
      'button',
      {
        type: 'button',
        className: `dx-chip ${extraClass}`.trim(),
        'aria-pressed': pressed ? 'true' : 'false'
      },
      label,
      count === null ? '' : el('span', { className: 'dx-chip-count' }, String(count))
    );
    btn.addEventListener('click', onClick);
    return btn;
  }

  _renderDateScopeBar(todayCount, totalCount, unreadTotal) {
    if (!this._dateBarEl) return;
    clearNode(this._dateBarEl);

    const todayBtn = el(
      'button',
      {
        type: 'button',
        className: 'dx-date-seg-btn',
        'aria-pressed': this._dateScope === 'today' && !this._query ? 'true' : 'false',
        title: 'Mostrar solo lo trabajado hoy (el historial completo sigue guardado)'
      },
      createUiIcon('calendar', 12),
      el('span', null, 'Hoy'),
      el('span', { className: 'dx-date-seg-count' }, String(todayCount))
    );
    todayBtn.addEventListener('click', () => {
      if (this._dateScope !== 'today') {
        this._dateScope = 'today';
        this._renderList();
      }
    });

    const allBtn = el(
      'button',
      {
        type: 'button',
        className: 'dx-date-seg-btn',
        'aria-pressed': this._dateScope === 'all' || Boolean(this._query) ? 'true' : 'false',
        title: 'Mostrar todos los reportes guardados de fechas anteriores'
      },
      el('span', null, 'Historial'),
      el('span', { className: 'dx-date-seg-count' }, String(totalCount))
    );
    allBtn.addEventListener('click', () => {
      if (this._dateScope !== 'all') {
        this._dateScope = 'all';
        this._renderList();
      }
    });

    this._dateBarEl.appendChild(todayBtn);
    this._dateBarEl.appendChild(allBtn);

    if (unreadTotal > 0) {
      const unreadBtn = el(
        'button',
        {
          type: 'button',
          className: 'dx-unread-summary-pill',
          title: 'Marcar todos los reportes pendientes como revisados'
        },
        el('span', { className: 'dx-unread-dot', 'aria-hidden': 'true' }),
        `${unreadTotal} sin revisar`
      );
      unreadBtn.addEventListener('click', () => {
        const unreadItems = this._items.filter((it) => this.isItemUnread(it));
        this._markFolderReviewed(unreadItems);
      });
      this._dateBarEl.appendChild(unreadBtn);
    }
  }

  _renderDismissedBar() {
    if (!this._dismissedBarEl) return;
    clearNode(this._dismissedBarEl);
    const keys = [...this._dismissedFolders];
    if (keys.length === 0) {
      this._dismissedBarEl.hidden = true;
      return;
    }
    this._dismissedBarEl.hidden = false;

    const headRow = el('div', { className: 'dx-dismissed-head' });
    const toggleBtn = el(
      'button',
      {
        type: 'button',
        className: 'dx-dismissed-toggle',
        'aria-expanded': this._dismissedDrawerOpen ? 'true' : 'false'
      },
      createUiIcon('eye-off', 12),
      el('span', null, `${keys.length} ${keys.length === 1 ? 'carpeta descartada' : 'carpetas descartadas'}`)
    );
    toggleBtn.addEventListener('click', () => {
      this._dismissedDrawerOpen = !this._dismissedDrawerOpen;
      this._renderDismissedBar();
    });

    const restoreAllBtn = el(
      'button',
      { type: 'button', className: 'dx-dismissed-restore-all' },
      'Restaurar todas'
    );
    restoreAllBtn.addEventListener('click', () => this._restoreAllFolders());

    headRow.appendChild(toggleBtn);
    headRow.appendChild(restoreAllBtn);
    this._dismissedBarEl.appendChild(headRow);

    if (this._dismissedDrawerOpen) {
      const chipsWrap = el('div', { className: 'dx-dismissed-chips' });
      for (const k of keys) {
        const label = this._subLabelMap.get(k) || this._displayMap.get(k) || k;
        const chip = el(
          'button',
          {
            type: 'button',
            className: 'dx-dismissed-chip',
            title: `Restaurar ${label}`
          },
          `↺ ${label}`
        );
        chip.addEventListener('click', () => this._restoreFolder(k));
        chipsWrap.appendChild(chip);
      }
      this._dismissedBarEl.appendChild(chipsWrap);
    }
  }

  _renderSpaces() {
    const spaces = new Set(this._items.map((it) => {
      const ck = this._canonicalKey(it.project || 'dioptra');
      return this._parentMap.get(ck) || ck;
    }));
    if (this._brandMetaEl) {
      this._brandMetaEl.textContent = `visibles · ${spaces.size} ${spaces.size === 1 ? 'workspace' : 'workspaces'}`;
    }
    if (this._filtersSummaryEl) {
      const active = [this._filters.tool, this._filters.model].filter(Boolean);
      this._filtersSummaryEl.textContent = active.length ? active.join(' · ') : '';
    }
    this._sessionsEl?.setActiveProject?.(this._filters.project);
    if (this._filterBarEl) {
      clearNode(this._filterBarEl);
      if (!this._filters.project) {
        this._filterBarEl.hidden = true;
      } else {
        this._filterBarEl.hidden = false;
        const label = this._displayMap.get(this._filters.project) || this._filters.project;
        const clearBtn = el('button', {
          type: 'button',
          className: 'dx-session-filter-clear',
          'aria-label': `Quitar filtro ${label}`,
          title: 'Mostrar todos los workspaces'
        }, createUiIcon('close', 12));
        clearBtn.addEventListener('click', () => {
          this._filters.project = '';
          this._sessionsEl?.setActiveProject?.('');
          this._renderList();
        });
        this._filterBarEl.appendChild(el('span', { className: 'dx-session-filter-text' }, `Workspace: ${label}`));
        this._filterBarEl.appendChild(clearBtn);
      }
    }
  }

  _toggleGroup(key) {
    if (this._closedGroups.has(key)) this._closedGroups.delete(key);
    else this._closedGroups.add(key);
    this._saveClosedGroups();
    this._renderList();
  }

  _renderFacets() {
    if (!this._facetsEl) return;
    clearNode(this._facetsEl);
    const collect = (field, skip) => {
      const counts = new Map();
      for (const it of this._items) {
        if (!this._matches(it, skip) || this._isFolderDismissedForItem(it)) continue;
        const v = String(it[field] ?? '').trim();
        if (v) counts.set(v, (counts.get(v) || 0) + 1);
      }
      return [...counts.entries()].sort((a, b) => b[1] - a[1]);
    };
    for (const [field, label] of [['tool', 'Herramienta'], ['model', 'Modelo']]) {
      const entries = collect(field, field);
      if (entries.length === 0) continue;
      const row = el('div', { className: 'dx-facet-row' }, el('span', { className: 'dx-facet-label' }, label));
      for (const [value, n] of entries) {
        row.appendChild(this._chipButton(value, this._filters[field].toLowerCase() === value.toLowerCase(), () => this._setFilter(field, value), `dx-chip-${field}`, n));
      }
      this._facetsEl.appendChild(row);
    }
  }

  _selectId(id, focusOption = false) {
    if (!id) return;
    this._activeId = id;
    const item = this._items.find((it) => it.id === id);
    this.markReportReviewed(id, item?.revision || 1);
    this._renderList();
    if (focusOption && this._listEl) {
      const opt = this._listEl.querySelector(`[data-report-id="${CSS.escape(id)}"]`);
      if (opt) opt.focus();
    }
    this.dispatchEvent(new CustomEvent('dx-select-report', {
      bubbles: true,
      composed: true,
      detail: { id }
    }));
  }

  _handleKeyDown(e) {
    const options = Array.from(this._listEl.querySelectorAll('[role="option"]')).filter((o) => !o.closest('[hidden]'));
    if (options.length === 0) return;

    const currentIndex = options.findIndex((o) => o.dataset.reportId === this._activeId);
    let nextIndex = currentIndex;

    if (e.key === 'ArrowDown') {
      e.preventDefault();
      nextIndex = currentIndex < options.length - 1 ? currentIndex + 1 : 0;
      this._selectId(options[nextIndex].dataset.reportId, true);
    } else if (e.key === 'ArrowUp') {
      e.preventDefault();
      nextIndex = currentIndex > 0 ? currentIndex - 1 : options.length - 1;
      this._selectId(options[nextIndex].dataset.reportId, true);
    } else if (e.key === 'Home') {
      e.preventDefault();
      this._selectId(options[0].dataset.reportId, true);
    } else if (e.key === 'End') {
      e.preventDefault();
      this._selectId(options[options.length - 1].dataset.reportId, true);
    } else if (e.key === 'Enter' || e.key === ' ') {
      e.preventDefault();
      const focused = document.activeElement;
      if (focused?.dataset?.reportId) {
        this._selectId(focused.dataset.reportId, true);
      }
    }
  }

  _sortItemsForFolder(items, folderKey) {
    const pref = this._getFolderPref(folderKey);
    const dir = pref.sortDir === 'asc' ? 1 : -1;
    return [...items].sort((a, b) => (itemEffectiveMs(a) - itemEffectiveMs(b)) * dir);
  }

  _renderList() {
    if (!this._listEl) return;
    this._closeFolderMenu();
    clearNode(this._listEl);
    this._renderSpaces();
    this._renderFacets();
    this._renderDismissedBar();

    const nowDate = new Date();
    const todayKey = getDayKey(nowDate);
    const baseCandidates = this._getBaseItemsAfterDismiss();

    let todayCount = 0;
    let unreadTotal = 0;
    for (const it of baseCandidates) {
      const ms = itemEffectiveMs(it);
      if (ms > 0 && getDayKey(new Date(ms)) === todayKey) todayCount += 1;
      if (this.isItemUnread(it)) unreadTotal += 1;
    }
    this._renderDateScopeBar(todayCount, baseCandidates.length, unreadTotal);

    const filtered = baseCandidates.filter((it) => {
      const ck = this._canonicalKey(it.project || 'dioptra');
      const pk = this._parentMap.get(ck) || ck;
      return this._isItemVisibleByDate(it, pk, todayKey);
    });

    if (this._badgeEl) {
      this._badgeEl.textContent = String(filtered.length);
    }
    this._renderRail(filtered);

    if (this._state !== 'ready') {
      this._setListSemantics(false);
      this._listEl.appendChild(this._renderStateView(this._state));
      return;
    }

    if (filtered.length === 0) {
      this._setListSemantics(false);
      this._listEl.appendChild(this._renderEmptyView({ nonDismissedTotal: baseCandidates.length }));
      return;
    }
    this._setListSemantics(true);

    const roots = new Map();
    const ensureRoot = (rootKey, fallbackName) => {
      let r = roots.get(rootKey);
      if (!r) {
        r = {
          key: rootKey,
          name: this._displayMap.get(rootKey) || fallbackName || rootKey,
          items: [],
          allItems: [],
          subteams: new Map(),
          total: 0,
          unread: 0
        };
        roots.set(rootKey, r);
      }
      return r;
    };

    for (const item of filtered) {
      const ck = this._canonicalKey(item.project || 'dioptra');
      const parentKey = this._parentMap.get(ck) || '';
      const unread = this.isItemUnread(item);
      if (parentKey) {
        const root = ensureRoot(parentKey, parentKey);
        let sub = root.subteams.get(ck);
        if (!sub) {
          sub = {
            key: ck,
            label: this._subLabelMap.get(ck) || item.project || ck,
            name: this._displayMap.get(ck) || item.project || ck,
            items: [],
            unread: 0
          };
          root.subteams.set(ck, sub);
        }
        sub.items.push(item);
        if (unread) {
          sub.unread += 1;
          root.unread += 1;
        }
        root.allItems.push(item);
        root.total += 1;
      } else {
        const root = ensureRoot(ck, item.project || 'dioptra');
        root.items.push(item);
        root.allItems.push(item);
        if (unread) root.unread += 1;
        root.total += 1;
      }
    }

    const searching = Boolean(this._query) || Boolean(this._filters.project);
    for (const g of roots.values()) {
      const hasActive = g.allItems.some((it) => it.id === this._activeId);
      const open = searching || !this._closedGroups.has(g.key);
      const rootPref = this._getFolderPref(g.key);
      const bodyId = `dx-ws-${g.key.replace(/[^a-z0-9_-]/gi, '-')}`;

      const sortHint = rootPref.sortDir === 'asc' ? '↑' : '';
      const head = el(
        'button',
        {
          type: 'button',
          className: 'dx-ws-head',
          'aria-expanded': open ? 'true' : 'false',
          'aria-controls': bodyId,
          title: g.name,
          dataset: {
            active: hasActive ? 'true' : 'false',
            hasUnread: g.unread > 0 ? 'true' : 'false'
          }
        },
        createUiIcon('chevron', 12),
        el('span', { className: 'dx-ws-name' }, renderHighlightedText(g.name, this._query, 'dx-timeline-mark')),
        sortHint ? el('span', { className: 'dx-ws-sort-ind', title: 'Ordenado de más antiguo a más reciente' }, sortHint) : null,
        g.unread > 0 ? el('span', { className: 'dx-ws-unread-badge', title: `${g.unread} sin revisar` }, String(g.unread)) : null,
        el('span', { className: 'dx-ws-count' }, String(g.total))
      );
      head.addEventListener('click', () => this._toggleGroup(g.key));

      const hasCanvas = this._canvasProjects.has(g.key) || [...g.subteams.keys()].some((sk) => this._canvasProjects.has(sk));
      let canvasBtn = null;
      if (hasCanvas) {
        canvasBtn = el('button', {
          type: 'button',
          className: 'dx-ws-canvas-btn',
          title: `Abrir lienzo de ${g.name}`,
          'aria-label': `Abrir lienzo de ${g.name}`
        }, createUiIcon('layers', 13), el('span', null, 'Lienzo'));
        canvasBtn.addEventListener('click', (e) => {
          e.stopPropagation();
          this.dispatchEvent(new CustomEvent('dx-open-canvas', {
            bubbles: true,
            composed: true,
            detail: { project: g.key, name: g.name }
          }));
        });
      }

      const moreBtn = el('button', {
        type: 'button',
        className: 'dx-ws-more-btn',
        'aria-haspopup': 'menu',
        'aria-expanded': 'false',
        'aria-label': `Opciones de carpeta ${g.name}`,
        title: `Ordenar por fechas o descartar ${g.name}`
      }, createUiIcon('dots', 14));
      moreBtn.addEventListener('click', (e) => {
        e.stopPropagation();
        this._openFolderMenu(moreBtn, {
          key: g.key,
          name: g.name,
          isSub: false,
          items: g.allItems
        });
      });

      const headRow = el('div', { className: 'dx-ws-head-row' }, head, canvasBtn, moreBtn);

      const body = el('div', { className: 'dx-ws-body', id: bodyId, role: 'group', 'aria-label': g.name });
      if (!open) body.hidden = true;
      const sortedRootItems = this._sortItemsForFolder(g.items, g.key);
      for (const item of sortedRootItems) body.appendChild(this._renderItem(item, nowDate));

      for (const sub of g.subteams.values()) {
        const subHasActive = sub.items.some((it) => it.id === this._activeId);
        const subOpen = searching || !this._closedGroups.has(sub.key);
        const subPref = this._getFolderPref(sub.key);
        const subSortHint = subPref.sortDir === 'asc' ? '↑' : '';
        const subBodyId = `dx-subws-${sub.key.replace(/[^a-z0-9_-]/gi, '-')}`;

        const subHead = el(
          'button',
          {
            type: 'button',
            className: 'dx-subws-head',
            'aria-expanded': subOpen ? 'true' : 'false',
            'aria-controls': subBodyId,
            title: sub.name,
            dataset: {
              active: subHasActive ? 'true' : 'false',
              hasUnread: sub.unread > 0 ? 'true' : 'false'
            }
          },
          createUiIcon('chevron', 11),
          el('span', { className: 'dx-subws-name' }, renderHighlightedText(sub.label, this._query, 'dx-timeline-mark')),
          subSortHint ? el('span', { className: 'dx-ws-sort-ind', title: 'Ordenado de más antiguo a más reciente' }, subSortHint) : null,
          sub.unread > 0 ? el('span', { className: 'dx-ws-unread-badge', title: `${sub.unread} sin revisar` }, String(sub.unread)) : null,
          el('span', { className: 'dx-ws-count' }, String(sub.items.length))
        );
        subHead.addEventListener('click', () => this._toggleGroup(sub.key));

        const subMoreBtn = el('button', {
          type: 'button',
          className: 'dx-ws-more-btn dx-subws-more-btn',
          'aria-haspopup': 'menu',
          'aria-expanded': 'false',
          'aria-label': `Opciones de subcarpeta ${sub.label}`,
          title: `Ordenar por fechas o descartar ${sub.label}`
        }, createUiIcon('dots', 13));
        subMoreBtn.addEventListener('click', (e) => {
          e.stopPropagation();
          this._openFolderMenu(subMoreBtn, {
            key: sub.key,
            name: sub.label,
            isSub: true,
            items: sub.items
          });
        });

        const subHeadRow = el('div', { className: 'dx-subws-head-row' }, subHead, subMoreBtn);

        const subBody = el('div', { className: 'dx-subws-body', id: subBodyId, role: 'group', 'aria-label': sub.name });
        if (!subOpen) subBody.hidden = true;
        const effSubSortKey = this._folderPrefs.has(sub.key) ? sub.key : g.key;
        const sortedSubItems = this._sortItemsForFolder(sub.items, effSubSortKey);
        for (const item of sortedSubItems) subBody.appendChild(this._renderItem(item, nowDate));

        body.appendChild(el('div', { className: 'dx-subws', dataset: { open: subOpen ? 'true' : 'false' } }, subHeadRow, subBody));
      }

      this._listEl.appendChild(el('section', { className: 'dx-ws', dataset: { open: open ? 'true' : 'false' } }, headRow, body));
    }
  }

  _renderItem(item, referenceDate) {
    const isSelected = item.id === this._activeId;
    const isUnread = this.isItemUnread(item);
    const sev = SEV_SET.has(item.maxSev) ? item.maxSev : 'info';
    const effIso = itemEffectiveIso(item);
    const day = computeGroupLabel(effIso, referenceDate);
    const when = day === 'Hoy' ? formatTimeHHMM(effIso) : day === 'Ayer' ? `Ayer ${formatTimeHHMM(effIso)}` : day;
    const revNum = Number(item.revision) || 1;

    const titleH3 = el(
      'h3',
      { className: 'dx-timeline-title', title: item.title || '' },
      el('span', { className: 'dx-sev-dot', 'data-sev': sev, 'aria-hidden': 'true' }),
      el('span', { className: 'dx-timeline-title-text' }, renderHighlightedText(item.title || '', this._query, 'dx-timeline-mark')),
      isUnread
        ? el(
            'span',
            {
              className: 'dx-unread-pill',
              title: revNum > 1 ? `Nueva revisión ${revNum} pendiente de abrir` : 'Reporte nuevo sin revisar'
            },
            revNum > 1 ? `REV ${revNum}` : 'NUEVO'
          )
        : null
    );

    const meta = el('div', { className: 'dx-timeline-meta' },
      el('time', { className: 'dx-timeline-time', datetime: effIso, title: formatDateTimeFull(effIso) }, when));
    if (item.tool) meta.appendChild(el('span', { className: 'dx-badge dx-badge-tool', title: 'Herramienta' }, item.tool));
    if (item.model) meta.appendChild(el('span', { className: 'dx-badge dx-badge-model', title: 'Modelo' }, item.model));

    const optionEl = el(
      'div',
      {
        className: 'dx-timeline-item',
        role: 'option',
        tabindex: isSelected ? '0' : '-1',
        'aria-selected': isSelected ? 'true' : 'false',
        dataset: {
          reportId: item.id,
          unread: isUnread ? 'true' : 'false'
        }
      },
      titleH3,
      meta,
      item.excerpt ? el('p', { className: 'dx-timeline-excerpt' }, item.excerpt) : ''
    );

    optionEl.addEventListener('click', () => this._activateFromClick(item.id));
    optionEl.addEventListener('mouseenter', () => this._attendTo(optionEl));
    return optionEl;
  }
}

if (!customElements.get('dx-timeline')) {
  customElements.define('dx-timeline', DxTimeline);
}
