// <dx-edit-eye> — ojo de actualización por bloque (S3 de odd/tasks/ojo-actualizacion.md).
// Anatomía reducida del miniEye del sigilo (esclera, iris, párpados cobre, contorno de tinta) con la
// pupila reemplazada por el texto ×N. Shadow DOM + CSSStyleSheet adoptada (sin style="" ni <style>),
// transformaciones dinámicas con setAttribute('transform') sobre nodos SVG, como dioptra-sigil.js.
// Seguimiento del cursor: UN listener global compartido (conteo de referencias) + un único rAF.
import { adoptSheets, createSheet } from './shared.js';

const NS = 'http://www.w3.org/2000/svg';
const POINTER_OPTS = Object.freeze({ passive: true });
const random = (min, max) => min + Math.random() * (max - min);
const fx = n => +n.toFixed(2);
const clamp = v => Math.max(-1, Math.min(1, v));
// Cabeza inclinada como en el sigilo (_aim usa el vector rotado por el ángulo de la cabeza).
const TILT = -6;
const COS_T = Math.cos(-TILT * Math.PI / 180);
const SIN_T = Math.sin(-TILT * Math.PI / 180);
const EYE_CX = 32;
const EYE_CY = 20;
const ALMOND = 'M3,20 C14,0 50,0 61,20 C50,40 14,40 3,20 Z';
const LID_TOP = 'M3,20 C14,0 50,0 61,20 C50,3 14,3 3,20 Z';
const LID_BOT = 'M3,20 C14,40 50,40 61,20 C50,37 14,37 3,20 Z';
const MAX_BADGE = 99;
// Ornamentos de la cabeza del sigilo (dioptra-sigil.js: DOME_D/CUP_D, dome-hi/spark, cup-hi, zig, veil, groove),
// reescalados al viewBox 64x40 y recortados al almendrado.
const DOME_HI = 'M8,13.5 C16,4.2 48,4.2 56,13.5';
const CUP_HI = 'M9,26.5 C18,36.4 46,36.4 55,26.5';
const ZIG = 'M16,32.6 L19,34 L22,33 L26,34.5 L30,33.6 L34,34.8 L38,33.6 L42,34.5 L46,33 L49,34 L52,32.6';
const VEIL = 'M3,2 L61,2 L61,12 C50,8 14,8 3,13 Z';
const GROOVE_L = 'M8,15 C6.6,18 6.6,22 8,25';
const GROOVE_R = 'M56,15 C57.4,18 57.4,22 56,25';

const sheet = createSheet(`
  :host {
    display: inline-block;
    box-sizing: border-box;
    height: var(--dx-edit-eye-size, 36px);
    aspect-ratio: 64 / 40;
    vertical-align: middle;
    pointer-events: none;
  }
  :host([hidden]) { display: none; }
  :host([interactive]) { pointer-events: auto; cursor: pointer; }
  :host([actionable]:focus-visible) { outline: 2px solid var(--color-accent-fg); outline-offset: 2px; border-radius: 4px; }
  svg { display: block; width: 100%; height: 100%; overflow: visible; }
  .acc { fill: none; stroke: var(--color-accent-fg); stroke-width: 5; stroke-linejoin: round; opacity: 0; }
  [data-state="fresh"] .acc { opacity: 1; }
  .sclera { fill: var(--sigil-sclera, #EFE6CF); }
  .ink { fill: none; stroke: var(--sigil-ink, #0E1116); stroke-width: 2.4; stroke-linejoin: round; }
  .rim-top { fill: url(#ee-sup); stroke: var(--sigil-ink, #0E1116); stroke-width: 1.8; stroke-linejoin: round; }
  .rim-bot { fill: url(#ee-inf); stroke: var(--sigil-ink, #0E1116); stroke-width: 1.8; stroke-linejoin: round; }
  .iris-ring { fill: url(#ee-iris); stroke: var(--sigil-ink, #0E1116); stroke-width: 1.6; }
  .c-a { stop-color: var(--sigil-iris-a, #FFF16B); }
  .c-b { stop-color: var(--sigil-iris-b, #F8C622); }
  .c-c { stop-color: var(--sigil-iris-c, #DF9614); }
  .c-d { stop-color: var(--sigil-iris-d, #A86408); }
  .c-ca { stop-color: var(--sigil-core-a, #FFF587); }
  .c-cb { stop-color: var(--sigil-core-b, #FFD12A); }
  .c-cc { stop-color: var(--sigil-core-c, #E39E14); }
  .c-sa { stop-color: var(--sigil-sup-a, #F08B33); }
  .c-sb { stop-color: var(--sigil-sup-b, #DA6820); }
  .c-sc { stop-color: var(--sigil-sup-c, #AE4614); }
  .c-sd { stop-color: var(--sigil-sup-d, #87310C); }
  .c-ia { stop-color: var(--sigil-inf-a, #DF6E24); }
  .c-ib { stop-color: var(--sigil-inf-b, #BA4F18); }
  .c-ic { stop-color: var(--sigil-inf-c, #7D2E0B); }
  .groove { fill: none; stroke: var(--sigil-groove, #314961); stroke-width: 1; stroke-linecap: round; opacity: .7; }
  .limbo { fill: none; stroke: var(--sigil-iris-ring, #EAA219); stroke-width: 1; opacity: .65; }
  .core { fill: url(#ee-core); stroke: var(--sigil-ink, #0E1116); stroke-width: 1.2; }
  .glint { fill: var(--sigil-glint, #FFF9CF); opacity: .85; }
  .veil { fill: var(--sigil-veil, #070A0F); opacity: .34; }
  .dome-hi { fill: none; stroke: var(--sigil-dome-hi, #F79B39); stroke-width: 1.1; stroke-linecap: round; opacity: .9; }
  .dome-spark { fill: var(--sigil-dome-spark, #FFC663); }
  .cup-hi { fill: none; stroke: var(--sigil-cup-hi, #F28F38); stroke-width: .9; stroke-linecap: round; opacity: .8; }
  .zig { fill: none; stroke: var(--sigil-zig, #3B1406); stroke-width: .7; stroke-linejoin: round; opacity: .85; }
  .count {
    fill: var(--sigil-pupil, #090B0E);
    font-family: var(--font-mono);
    font-weight: 700;
    font-variant-numeric: tabular-nums;
    font-variant-ligatures: none;
    text-anchor: middle;
  }
  .lid-t { fill: var(--sigil-sup-b, #DA6820); transform: translateY(-20px); }
  .lid-b { fill: var(--sigil-inf-b, #BA4F18); transform: translateY(20px); }
  .sway { transform-box: fill-box; transform-origin: center; }
  [data-state="fresh"] { filter: drop-shadow(0 0 3px var(--color-accent-ring)); }
  [data-state="fresh"]:not([data-reduced]):not([data-paused]) {
    animation: ee-pulse calc(var(--motion-duration-deliberate) * 4) var(--motion-easing-emphasized) infinite alternate;
  }
  [data-enter]:not([data-reduced]) .sway {
    animation: ee-sway calc(var(--motion-duration-slow) * 2) var(--motion-easing-emphasized) 1;
  }
  [data-blink]:not([data-reduced]) .lid-t { animation: ee-blink-t calc(var(--motion-duration-normal) * 1.5) var(--motion-easing-emphasized) 1; }
  [data-blink]:not([data-reduced]) .lid-b { animation: ee-blink-b calc(var(--motion-duration-normal) * 1.5) var(--motion-easing-emphasized) 1; }
  [data-paused] * { animation-play-state: paused; }
  [data-reduced], [data-reduced] * { animation: none !important; }
  @keyframes ee-pulse {
    from { filter: drop-shadow(0 0 2px var(--color-accent-ring)); }
    to { filter: drop-shadow(0 0 7px var(--color-accent-fg)); }
  }
  @keyframes ee-sway {
    0% { transform: rotate(0deg); }
    30% { transform: rotate(-7deg); }
    65% { transform: rotate(5deg); }
    100% { transform: rotate(0deg); }
  }
  @keyframes ee-blink-t { 0%, 100% { transform: translateY(-20px); } 45% { transform: translateY(0); } }
  @keyframes ee-blink-b { 0%, 100% { transform: translateY(20px); } 45% { transform: translateY(0); } }
  @media (prefers-reduced-motion: reduce) { svg, svg * { animation: none !important; } }
  @media (forced-colors: active) {
    .sclera { fill: Canvas; }
    .ink, .rim-top, .rim-bot, .iris-ring, .core { stroke: CanvasText; }
    .rim-top, .rim-bot, .core { fill: Canvas; }
    .veil, .glint, .dome-hi, .dome-spark, .cup-hi, .zig, .groove, .limbo { display: none; }
    .count { fill: CanvasText; }
    .acc { stroke: Highlight; }
  }
`);

function svg(tag, attrs = {}) {
  const node = document.createElementNS(NS, tag);
  for (const [name, value] of Object.entries(attrs)) node.setAttribute(name, String(value));
  return node;
}

// ---------- Hub compartido: un listener global, un rAF, un IntersectionObserver ----------
const hub = {
  items: new Set(),
  point: null,
  dirty: false,
  raf: 0,
  io: null,
  media: null,
  reduced: false,
  onPointer(event) {
    hub.point = { x: event.clientX, y: event.clientY };
    hub.dirty = true;
    hub.request();
  },
  onLeave(event) {
    if (event.relatedTarget) return;
    hub.point = null;
    hub.dirty = true;
    hub.request();
  },
  onVisibility() { for (const item of hub.items) item._sync(); },
  onMotion(event) {
    hub.reduced = event.matches;
    for (const item of hub.items) item._sync();
  },
  onIntersect(entries) {
    for (const entry of entries) {
      entry.target._visible = entry.isIntersecting;
      entry.target._sync();
    }
  },
  request() {
    if (!hub.raf) hub.raf = requestAnimationFrame(hub.frame);
  },
  frame() {
    hub.raf = 0;
    let busy = false;
    for (const item of hub.items) {
      if (!item._active()) continue;
      if (hub.dirty) item._aim(hub.point);
      if (item._step()) busy = true;
    }
    hub.dirty = false;
    if (busy) hub.request();
  },
  add(item) {
    if (hub.items.has(item)) return;
    if (!hub.items.size) {
      hub.media = window.matchMedia('(prefers-reduced-motion: reduce)');
      hub.reduced = hub.media.matches;
      hub.media.addEventListener('change', hub.onMotion);
      document.addEventListener('pointermove', hub.onPointer, POINTER_OPTS);
      document.addEventListener('pointerout', hub.onLeave);
      document.addEventListener('visibilitychange', hub.onVisibility);
      if (typeof IntersectionObserver === 'function') hub.io = new IntersectionObserver(hub.onIntersect);
    }
    hub.items.add(item);
    item._visible = !hub.io;
    hub.io?.observe(item);
  },
  remove(item) {
    if (!hub.items.delete(item)) return;
    hub.io?.unobserve(item);
    if (hub.items.size) return;
    hub.media?.removeEventListener('change', hub.onMotion);
    document.removeEventListener('pointermove', hub.onPointer, POINTER_OPTS);
    document.removeEventListener('pointerout', hub.onLeave);
    document.removeEventListener('visibilitychange', hub.onVisibility);
    hub.io?.disconnect();
    hub.io = null;
    hub.media = null;
    cancelAnimationFrame(hub.raf);
    hub.raf = 0;
    hub.point = null;
    hub.dirty = false;
  }
};

const toInt = (value, min) => {
  const n = Number.parseInt(value, 10);
  return Number.isFinite(n) && n >= min ? n : null;
};

export class DxEditEye extends HTMLElement {
  static get observedAttributes() { return ['edits', 'rev', 'state', 'note', 'label-new', 'actionable']; }

  constructor() {
    super();
    adoptSheets(this.attachShadow({ mode: 'open' }), sheet);
    this._connected = false;
    this._visible = true;
    this._entered = false;
    this._timers = new Map();
    this._current = { x: 0, y: 0 };
    this._target = { x: 0, y: 0 };
    this._onClick = () => this.markSeen();
    this._onKey = (ev) => {
      if (!this.hasAttribute('actionable') || (ev.key !== 'Enter' && ev.key !== ' ' && ev.key !== 'Spacebar')) return;
      ev.preventDefault();
      this.markSeen();
    };
    this._render();
  }

  // ----- API pública: propiedades -----
  get edits() { return toInt(this.getAttribute('edits'), 1) ?? 1; }
  set edits(value) { this.setAttribute('edits', String(value)); }
  get rev() { return toInt(this.getAttribute('rev'), 0); }
  set rev(value) { value == null ? this.removeAttribute('rev') : this.setAttribute('rev', String(value)); }
  get state() { return this.getAttribute('state') === 'seen' ? 'seen' : 'fresh'; }
  set state(value) { this.setAttribute('state', value === 'seen' ? 'seen' : 'fresh'); }
  get note() { return this.getAttribute('note') || ''; }
  set note(value) { value ? this.setAttribute('note', String(value)) : this.removeAttribute('note'); }
  get labelNew() { return this.hasAttribute('label-new'); }
  set labelNew(value) { this.toggleAttribute('label-new', Boolean(value)); }
  get interactive() { return this.hasAttribute('interactive'); }
  set interactive(value) { this.toggleAttribute('interactive', Boolean(value)); }

  /** Pasa a `seen` y emite `dx-edit-eye-seen` (bubbles+composed, detail:{rev}). Idempotente. */
  markSeen() {
    if (this.state === 'seen') return;
    this.setAttribute('state', 'seen');
    this.dispatchEvent(new CustomEvent('dx-edit-eye-seen', { bubbles: true, composed: true, detail: { rev: this.rev } }));
  }

  connectedCallback() {
    if (this._connected) return;
    this._connected = true;
    this._syncRole();
    this.addEventListener('click', this._onClick);
    this.addEventListener('keydown', this._onKey);
    hub.add(this);
    this._refresh();
    this._sync();
    if (!this._entered && this.state === 'fresh' && !hub.reduced) {
      this._entered = true;
      this._svg.setAttribute('data-enter', '');
      this._later('enter', 900, () => this._svg.removeAttribute('data-enter'), true);
    }
  }

  disconnectedCallback() {
    this._connected = false;
    this._stop();
    this._svg.setAttribute('data-paused', '');
    this._svg.removeAttribute('data-enter');
    this._svg.removeAttribute('data-blink');
    this.removeEventListener('click', this._onClick);
    this.removeEventListener('keydown', this._onKey);
    hub.remove(this);
  }

  attributeChangedCallback(name, oldValue, newValue) {
    if (oldValue === newValue) return;
    this._refresh();
    if (name === 'actionable' && this._connected) this._syncRole();
    if (name === 'state') this._sync();
  }

  /** role=button + foco por teclado solo con [actionable] (ojo de grupo); el ojo propio conserva role=img. */
  _syncRole() {
    if (this.hasAttribute('actionable')) {
      this.setAttribute('role', 'button');
      this.setAttribute('tabindex', '0');
    } else {
      this.setAttribute('role', 'img');
      this.removeAttribute('tabindex');
    }
  }

  _render() {
    const defs = svg('defs');
    const grad = svg('radialGradient', { id: 'ee-iris', cx: '48%', cy: '46%', r: '54%' });
    for (const [offset, cls] of [[0, 'c-a'], [55, 'c-b'], [85, 'c-c'], [100, 'c-d']]) {
      grad.append(svg('stop', { offset: `${offset}%`, class: cls }));
    }
    const clip = svg('clipPath', { id: 'ee-clip' });
    clip.append(svg('path', { d: ALMOND }));
    const mkGrad = (id, tag, attrs, stops) => {
      const g = svg(tag, { id, ...attrs });
      for (const [offset, cls] of stops) g.append(svg('stop', { offset: offset + '%', class: cls }));
      return g;
    };
    defs.append(
      grad,
      mkGrad('ee-core', 'radialGradient', { cx: '50%', cy: '45%', r: '55%' }, [[0, 'c-ca'], [65, 'c-cb'], [100, 'c-cc']]),
      mkGrad('ee-sup', 'linearGradient', { x1: '25%', y1: '5%', x2: '72%', y2: '98%' }, [[0, 'c-sa'], [52, 'c-sb'], [88, 'c-sc'], [100, 'c-sd']]),
      mkGrad('ee-inf', 'linearGradient', { x1: '20%', y1: '0%', x2: '80%', y2: '100%' }, [[0, 'c-ia'], [58, 'c-ib'], [100, 'c-ic']]),
      clip
    );

    this._count = svg('text', { class: 'count', x: EYE_CX, y: EYE_CY, dy: '.35em' });
    this._iris = svg('g', { transform: 'translate(0 0)' });
    this._iris.append(
      svg('circle', { class: 'iris-ring', cx: EYE_CX, cy: EYE_CY, r: 17 }),
      svg('circle', { class: 'limbo', cx: EYE_CX, cy: EYE_CY, r: 14.6 }),
      svg('circle', { class: 'core', cx: EYE_CX, cy: EYE_CY, r: 11.2 }),
      svg('circle', { class: 'glint', cx: 38.6, cy: 13.4, r: 1.5 }),
      this._count
    );
    this._head = svg('g', { transform: `rotate(${TILT} ${EYE_CX} ${EYE_CY})` });
    const clipped = svg('g', { 'clip-path': 'url(#ee-clip)' });
    clipped.append(
      svg('path', { class: 'sclera', d: ALMOND }),
      svg('path', { class: 'groove', d: GROOVE_L }),
      svg('path', { class: 'groove', d: GROOVE_R }),
      this._iris,
      svg('path', { class: 'veil', d: VEIL }),
      svg('rect', { class: 'lid-t', x: 0, y: 0, width: 64, height: 20 }),
      svg('rect', { class: 'lid-b', x: 0, y: 20, width: 64, height: 20 })
    );
    const deco = svg('g', { 'clip-path': 'url(#ee-clip)' });
    deco.append(
      svg('path', { class: 'dome-hi', d: DOME_HI }),
      svg('ellipse', { class: 'dome-spark', cx: 33, cy: 5.7, rx: 2.2, ry: .8 }),
      svg('path', { class: 'cup-hi', d: CUP_HI }),
      svg('path', { class: 'zig', d: ZIG })
    );
    this._head.append(
      svg('path', { class: 'acc', d: ALMOND }),
      clipped,
      svg('path', { class: 'rim-top', d: LID_TOP }),
      svg('path', { class: 'rim-bot', d: LID_BOT }),
      deco,
      svg('path', { class: 'ink', d: ALMOND })
    );
    const sway = svg('g', { class: 'sway' });
    sway.append(this._head);
    this._svg = svg('svg', { viewBox: '0 0 64 40', 'aria-hidden': 'true', focusable: 'false', 'data-paused': '' });
    this._svg.append(defs, sway);
    this.shadowRoot.replaceChildren(this._svg);
    this._paint();
  }

  /** Texto visible, aria-label y title a partir de los atributos. */
  _refresh() {
    const n = this.edits;
    const badge = n > MAX_BADGE ? `${MAX_BADGE}+` : String(n);
    const text = `×${badge}`;
    this._count.textContent = text;
    this._count.setAttribute('font-size', text.length <= 2 ? 21 : text.length === 3 ? 17 : 13.5);
    const rev = this.rev;
    let label;
    if (this.labelNew) label = rev == null ? 'Nuevo' : `Nuevo en rev ${rev}`;
    else label = `Editado ${n} ${n === 1 ? 'vez' : 'veces'}${rev == null ? '' : `, última en rev ${rev}`}`;
    this.setAttribute('aria-label', label);
    const note = this.note;
    this.setAttribute('title', note ? `${label} — ${note}` : label);
    this._svg.setAttribute('data-state', this.state);
  }

  _active() {
    return this._connected && !document.hidden && this._visible && !hub.reduced;
  }

  _later(name, delay, callback, always = false) {
    clearTimeout(this._timers.get(name));
    this._timers.set(name, setTimeout(() => {
      this._timers.delete(name);
      if (always || this._active()) callback();
    }, delay));
  }

  _stop() {
    for (const timer of this._timers.values()) clearTimeout(timer);
    this._timers.clear();
  }

  _sync() {
    this._stop();
    const active = this._active();
    const reduced = hub.reduced;
    this._svg.toggleAttribute('data-reduced', reduced);
    this._svg.toggleAttribute('data-paused', !this._connected || document.hidden || !this._visible);
    this._svg.removeAttribute('data-blink');
    if (reduced || !active) {
      this._current = { x: 0, y: 0 };
      this._target = { x: 0, y: 0 };
      this._paint();
    }
    if (active) {
      if (hub.point) { this._aim(hub.point); hub.request(); }
      this._scheduleBlink();
    }
  }

  _scheduleBlink() {
    const [min, max] = this.state === 'fresh' ? [2400, 6000] : [9000, 20000];
    this._later('blink', random(min, max), () => {
      this._svg.setAttribute('data-blink', '');
      this._later('blink-end', 600, () => this._svg.removeAttribute('data-blink'), true);
      this._scheduleBlink();
    });
  }

  /** Puntero (clientX/Y) -> mirada normalizada en el marco de la cabeza (vector rotado). */
  _aim(point) {
    if (!point) { this._target = { x: 0, y: 0 }; return; }
    const r = this.getBoundingClientRect();
    if (!(r.width > 0) || !(r.height > 0)) return;
    const dx = point.x - (r.left + r.width * (EYE_CX / 64));
    const dy = point.y - (r.top + r.height * (EYE_CY / 40));
    if (!Number.isFinite(dx) || !Number.isFinite(dy)) return;
    const reach = Math.max(180, r.width * 4);
    this._target = {
      x: clamp((dx * COS_T - dy * SIN_T) / reach),
      y: clamp((dx * SIN_T + dy * COS_T) / reach)
    };
  }

  /** Un paso de lerp; true mientras no converge. */
  _step() {
    const dx = this._target.x - this._current.x;
    const dy = this._target.y - this._current.y;
    if (Math.abs(dx) < .002 && Math.abs(dy) < .002) {
      this._current = { ...this._target };
      this._paint();
      return false;
    }
    this._current.x += dx * .16;
    this._current.y += dy * .16;
    this._paint();
    return true;
  }

  _paint() {
    const gx = hub.reduced ? 0 : this._current.x;
    const gy = hub.reduced ? 0 : this._current.y;
    this._head.setAttribute('transform', `rotate(${fx(TILT + gx * 2.6)} ${EYE_CX} ${EYE_CY})`);
    this._iris.setAttribute('transform', `translate(${fx(gx * 9)} ${fx(gy * 3)})`);
  }
}

if (!customElements.get('dx-edit-eye')) customElements.define('dx-edit-eye', DxEditEye);
