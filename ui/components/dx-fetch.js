// ==========================================================================
// DioptraEngine Viewer — ui/components/dx-fetch.js
// dxFetchWrite: helper común de TODAS las escrituras de la UI (S1 v1.4.0).
// El demonio entrega su token local en <meta name="dioptra-token"> (sin script
// inline, compatible con script-src 'self'); toda escritura (POST/PUT/PATCH/
// DELETE) lo envía en X-Dioptra-Token. Lo importan app.js, dx-share-menu.js y
// dx-design-canvas.js; se embebe con components/*.js.
// ==========================================================================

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
