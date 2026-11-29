// ==========================================================================
// DioptraEngine Viewer — ui/app.js
// Punto de entrada productivo: conecta <dx-app> a la API Go, SSE (/api/events)
// y persistencia bidireccional de casillas (PATCH /api/reports/{id}/check).
// v1.3.2: Cero robo de foco al llegar reportes nuevos/actualizados por SSE;
// muestra Toast interactivo con acción directa y marca las tarjetas sin revisar.
// ==========================================================================

import './components/index.js';
import { dxFetchWrite } from './components/dx-fetch.js';

const EMPTY_WELCOME_ENVELOPE = {
  v: 1,
  report: {
    id: 'welcome',
    project: 'dioptra',
    title: 'DioptraEngine listo y esperando reportes',
    ts: new Date().toISOString(),
    blocks: [
      {
        t: 'prose',
        title: 'Servidor Local Activo',
        md: [
          'El almacén local está inicializado y conectado en vivo por **Server-Sent Events (`SSE`)**. Puedes publicar tu primer reporte técnico de cualquiera de estas dos formas:',
          '- Ejecutando `dioptra open ruta/al/reporte.md` desde tu terminal.',
          '- Invocando la herramienta MCP `publish_report` desde cualquier agente de consola conectado a `/mcp` o `dioptra mcp`.'
        ].join('\n')
      },
      {
        t: 'callout',
        sev: 'info',
        title: 'Notificaciones sin pérdida de foco',
        body: 'Cuando llegue un nuevo reporte aparecerá un aviso con acceso directo y su tarjeta brillará en la barra lateral hasta que decidas abrirlo.'
      }
    ]
  }
};

const app = document.getElementById('app');
const knownReportIds = new Set();
const knownRevisions = new Map();
const inFlightPublishIds = new Set();
const bootStartedAt = Date.now();
let lastTimelineSignature = '';
let displayRequestSeq = 0;
let syncInFlight = null;
// Estado del SSE propio o de la pestaña líder (compartido por BroadcastChannel)
let sseHealthy = false;
let leaderSseHealthy = false;
let lastSyncAt = 0;
let lastFocusSyncAt = 0;
const liveChannel = typeof BroadcastChannel === 'function' ? new BroadcastChannel('dioptra-live') : null;

function isAnySseHealthy() {
  return sseHealthy || leaderSseHealthy;
}

function getRequestedReportId() {
  try {
    return new URLSearchParams(window.location.search).get('report') || '';
  } catch {
    return '';
  }
}

function syncUrlReportParam(id) {
  if (!id || id === 'welcome') return;
  try {
    const url = new URL(window.location.href);
    if (url.searchParams.get('report') !== id) {
      url.searchParams.set('report', id);
      window.history.replaceState(null, '', url.toString());
    }
  } catch {
    // Ignorado en entornos sin History API
  }
}

function extractItemsArray(payload) {
  if (Array.isArray(payload?.items)) return payload.items;
  return Array.isArray(payload) ? payload : [];
}

function revisionKey(it) {
  return `${it?.revision || 1}|${it?.updatedAt || ''}|${it?.lastChange || ''}`;
}

function computeItemsSignature(items) {
  return items
    .map((it) => `${it?.id || ''}|${it?.ts || ''}|${it?.updatedAt || ''}|${it?.revision || 1}|${it?.lastChange || ''}|${it?.title || ''}|${it?.maxSev || ''}|${it?.warningsCount ?? 0}`)
    .join('\n');
}

async function fetchJSONNoStore(url) {
  const resp = await fetch(url, {
    cache: 'no-store',
    headers: { Accept: 'application/json' }
  });
  if (!resp.ok) {
    throw new Error(`HTTP ${resp.status} en ${url}`);
  }
  return resp.json();
}

async function fetchReportAndDisplay(id, { preserveScroll = false } = {}) {
  if (!id) return;
  const seq = ++displayRequestSeq;
  const envelope = await fetchJSONNoStore(`/api/reports/${encodeURIComponent(id)}`);
  if (seq !== displayRequestSeq) return;
  app.displayEnvelope(id, envelope, { preserveScroll });
  app.markReportReviewed?.(id, Number(envelope?.report?.revision) || 1);
  syncUrlReportParam(id);
}

function hasFocusedUserReport() {
  const cur = app?.activeReportId || '';
  return Boolean(cur && cur !== 'welcome');
}

async function handlePublishedSummary(summary) {
  if (!summary?.id || inFlightPublishIds.has(summary.id)) return;
  const isFresh = !knownReportIds.has(summary.id) || app.activeReportId !== summary.id;
  knownReportIds.add(summary.id);
  knownRevisions.set(summary.id, revisionKey(summary));

  // Si el usuario aún está en la pantalla vacía de bienvenida, sí mostramos el primer reporte;
  // en cualquier otro caso NO le robamos el foco: marcamos la card sin revisar y lanzamos Toast con botón.
  if (!hasFocusedUserReport()) {
    app.upsertTimelineSummary(summary, true);
    lastTimelineSignature = '';
    inFlightPublishIds.add(summary.id);
    try {
      await fetchReportAndDisplay(summary.id);
    } finally {
      inFlightPublishIds.delete(summary.id);
    }
    return;
  }

  app.upsertTimelineSummary(summary, false);
  app.markReportUnread?.(summary.id, Number(summary.revision) || 1);
  lastTimelineSignature = '';
  if (!isFresh) return;

  const projTag = summary.project ? `[${summary.project}] ` : '';
  app.notifyActionToast?.({
    prefix: 'Nuevo reporte:',
    accent: `${projTag}${summary.title || summary.id}`,
    actionLabel: 'Abrir →',
    reportId: summary.id
  });
  document.querySelector('dx-timeline')?.celebrate?.();
}

async function handleUpdatedSummary(summary, source) {
  if (!summary?.id) return;
  const isPublishUpdate = source === 'publish';
  const nextRevKey = revisionKey(summary);
  const changed = knownRevisions.get(summary.id) !== nextRevKey;

  knownReportIds.add(summary.id);
  knownRevisions.set(summary.id, nextRevKey);
  app.upsertTimelineSummary(summary, false);
  lastTimelineSignature = '';

  if (source === 'check') return;
  const sameReport = app.activeReportId === summary.id;

  if (sameReport) {
    // El usuario ya está leyendo este mismo reporte: refrescar en sitio conservando scroll
    await fetchReportAndDisplay(summary.id, { preserveScroll: true });
    if (isPublishUpdate && changed) {
      const revTag = Number(summary.revision) > 1 ? ` (rev ${summary.revision})` : '';
      app.notifyToast(`Reporte actualizado${revTag}:`, summary.lastChange || summary.title || summary.id);
    }
    return;
  }

  // El usuario está enfocado en otro documento: NO cambiar de reporte; iluminar la card y mostrar Toast con botón
  if (isPublishUpdate && changed) {
    app.markReportUnread?.(summary.id, Number(summary.revision) || 1);
    const revTag = Number(summary.revision) > 1 ? ` (rev ${summary.revision})` : '';
    const projTag = summary.project ? `[${summary.project}] ` : '';
    app.notifyActionToast?.({
      prefix: `Actualizado${revTag}:`,
      accent: `${projTag}${summary.lastChange || summary.title || summary.id}`,
      actionLabel: 'Ver cambios →',
      reportId: summary.id
    });
  }
}

async function syncReportsFromServer() {
  if (!app) return;
  if (syncInFlight) return syncInFlight;

  syncInFlight = (async () => {
    try {
      const payload = await fetchJSONNoStore('/api/reports?limit=200');
      const items = extractItemsArray(payload);
      if (items.length === 0) return;

      const newItems = items.filter((it) => it?.id && !knownReportIds.has(it.id) && !inFlightPublishIds.has(it.id));
      const updatedItems = items.filter((it) => {
        if (!it?.id || !knownReportIds.has(it.id) || inFlightPublishIds.has(it.id)) return false;
        const prev = knownRevisions.get(it.id);
        return Boolean(prev) && prev !== revisionKey(it) && Number(it.revision) > 1;
      });
      const sig = computeItemsSignature(items);

      for (const it of items) {
        if (it?.id) {
          knownReportIds.add(it.id);
          knownRevisions.set(it.id, revisionKey(it));
        }
      }

      if (newItems.length > 0 || updatedItems.length > 0) {
        for (const ni of newItems) {
          if (ni.id !== app.activeReportId) app.markReportUnread?.(ni.id, Number(ni.revision) || 1);
        }
        for (const ui of updatedItems) {
          if (ui.id !== app.activeReportId) app.markReportUnread?.(ui.id, Number(ui.revision) || 1);
        }
        const candidates = [...newItems, ...updatedItems].sort(
          (a, b) => new Date(b.updatedAt || b.ts).getTime() - new Date(a.updatedAt || a.ts).getTime()
        );
        const latest = candidates[0];
        if (latest && latest.id === app.activeReportId) {
          await fetchReportAndDisplay(latest.id, { preserveScroll: true });
        } else if (latest && hasFocusedUserReport()) {
          const isNew = newItems.some((x) => x.id === latest.id);
          const projTag = latest.project ? `[${latest.project}] ` : '';
          app.notifyActionToast?.({
            prefix: isNew ? 'Nuevo reporte:' : `Actualizado (rev ${latest.revision || 1}):`,
            accent: `${projTag}${latest.title || latest.id}`,
            actionLabel: 'Abrir →',
            reportId: latest.id
          });
          if (isNew) document.querySelector('dx-timeline')?.celebrate?.();
        }
      }

      if (sig !== lastTimelineSignature) {
        const keepId = app.activeReportId && items.some((it) => it.id === app.activeReportId)
          ? app.activeReportId
          : items[0].id;
        app.setTimelineSummaries(items, keepId);
        lastTimelineSignature = sig;
        if (!hasFocusedUserReport()) {
          await fetchReportAndDisplay(keepId);
        }
      }
    } catch (err) {
      console.warn('Dioptra: error sincronizando reportes:', err);
    } finally {
      syncInFlight = null;
    }
  })();

  return syncInFlight;
}

async function loadWorkspaceMeta() {
  if (!app) return;
  try {
    const payload = await fetchJSONNoStore('/api/projects');
    const projects = extractItemsArray(payload);
    app.setWorkspaceMeta?.(projects);
  } catch {
    // Sin servidor o en offline: el timeline sigue funcionando por nombre crudo.
  }
}

async function loadReports() {
  let listReady = false;
  try {
    app.setTimelineState?.('loading');
    const [payload] = await Promise.all([
      fetchJSONNoStore('/api/reports'),
      loadWorkspaceMeta()
    ]);
    const items = extractItemsArray(payload);
    app.setTimelineState?.('ready');
    listReady = true;

    if (items.length === 0) {
      app.setTimelineSummaries([], '');
      app.displayEnvelope('', EMPTY_WELCOME_ENVELOPE);
    } else {
      for (const it of items) {
        if (it?.id) {
          knownReportIds.add(it.id);
          knownRevisions.set(it.id, revisionKey(it));
        }
      }
      app.seedReviewedBaseline?.(items);
      const requested = getRequestedReportId();
      const initialId = requested && items.some((it) => it.id === requested)
        ? requested
        : items[0].id;
      app.setTimelineSummaries(items, initialId);
      lastTimelineSignature = computeItemsSignature(items);
      await fetchReportAndDisplay(initialId);
    }
  } catch (err) {
    app.notifyToast('Error de conexión con servidor local:', String(err.message || err));
    if (!listReady) app.setTimelineState?.('error', { onRetry: () => loadReports() });
  }
}

function getRequestedCanvasParams() {
  try {
    const sp = new URLSearchParams(window.location.search);
    const canvas = sp.get('canvas') || '';
    const project = sp.get('project') || '';
    return canvas ? { project, canvas } : null;
  } catch {
    return null;
  }
}

async function bootstrap() {
  if (!app) return;

  await loadReports();
  const reqCanvas = getRequestedCanvasParams();
  if (reqCanvas && reqCanvas.project) {
    app.openDesignCanvas?.(reqCanvas.project, reqCanvas.canvas);
  }

  app.addEventListener('dx-select-report', async (e) => {
    const id = e.detail?.id;
    if (!id) return;
    if (e.detail && typeof e.detail === 'object') e.detail.handled = true;
    try {
      await fetchReportAndDisplay(id);
    } catch (err) {
      app.notifyToast('Error al cargar reporte:', String(err.message || err));
    }
  });

  app.addEventListener('dx-check', async (e) => {
    const activeId = app.activeReportId;
    const checkId = e.detail?.id;
    const done = Boolean(e.detail?.done);
    if (!activeId || !checkId) return;

    try {
      const resp = await dxFetchWrite(`/api/reports/${encodeURIComponent(activeId)}/check`, {
        method: 'PATCH',
        body: JSON.stringify({ id: checkId, done })
      });
      if (!resp.ok) {
        throw new Error(`HTTP ${resp.status}`);
      }
    } catch (err) {
      app.notifyToast('No se pudo guardar la casilla:', String(err.message || err));
    }
  });

  connectLiveUpdates();
}

function startLocalSSEStream() {
  if (typeof EventSource !== 'function') return () => {};

  let es = null;
  let closed = false;
  let hasOpenedOnce = false;
  let retryDelayMs = 1500;
  let reconnectTimer = null;

  const scheduleReconnect = () => {
    if (closed || reconnectTimer) return;
    const delay = retryDelayMs;
    retryDelayMs = Math.min(retryDelayMs * 2, 10000);
    reconnectTimer = setTimeout(() => {
      reconnectTimer = null;
      openStream();
    }, delay);
  };

  const openStream = () => {
    if (closed) return;
    if (es) {
      try { es.close(); } catch { /* noop */ }
    }
    const stream = new EventSource('/api/events');
    es = stream;

    stream.addEventListener('open', () => {
      sseHealthy = true;
      liveChannel?.postMessage({ type: 'sse_status', healthy: true });
      retryDelayMs = 1500;
      if (hasOpenedOnce || Date.now() - bootStartedAt > 1500) {
        liveChannel?.postMessage({ type: 'sse_reconnected' });
        void syncReportsFromServer();
      }
      hasOpenedOnce = true;
    });

    stream.addEventListener('report_published', async (ev) => {
      try {
        const data = JSON.parse(ev.data);
        const summary = data?.summary || data;
        if (!summary?.id) return;
        liveChannel?.postMessage({ type: 'report_published', summary });
        await handlePublishedSummary(summary);
      } catch (err) {
        console.warn('Dioptra: error procesando report_published:', err);
        void syncReportsFromServer();
      }
    });

    stream.addEventListener('report_updated', async (ev) => {
      try {
        const data = JSON.parse(ev.data);
        const summary = data?.summary || data;
        if (!summary?.id) return;
        liveChannel?.postMessage({ type: 'report_updated', summary, source: data.source });
        await handleUpdatedSummary(summary, data.source);
      } catch (err) {
        console.warn('Dioptra: error procesando report_updated:', err);
      }
    });

    stream.addEventListener('workspaces_updated', async (ev) => {
      try {
        const data = JSON.parse(ev.data || '{}');
        liveChannel?.postMessage({ type: 'workspaces_updated', summary: data?.summary || '' });
        await loadWorkspaceMeta();
        if (data?.summary) app.notifyToast('Workspaces actualizados:', data.summary);
      } catch {
        void loadWorkspaceMeta();
      }
    });

    stream.addEventListener('canvas_updated', (ev) => {
      try {
        const data = JSON.parse(ev.data || '{}');
        liveChannel?.postMessage({ type: 'canvas_updated', detail: data });
        app.notifyCanvasSSE?.('canvas_updated', data);
      } catch {
        // noop
      }
    });

    stream.addEventListener('canvas_annotations_updated', (ev) => {
      try {
        const data = JSON.parse(ev.data || '{}');
        liveChannel?.postMessage({ type: 'canvas_annotations_updated', detail: data });
        app.notifyCanvasSSE?.('canvas_annotations_updated', data);
      } catch {
        // noop
      }
    });

    stream.addEventListener('canvas_handoff_updated', (ev) => {
      try {
        const data = JSON.parse(ev.data || '{}');
        liveChannel?.postMessage({ type: 'canvas_handoff_updated', detail: data });
        app.notifyCanvasSSE?.('canvas_handoff_updated', data);
      } catch {
        // noop
      }
    });

    stream.addEventListener('error', () => {
      sseHealthy = false;
      liveChannel?.postMessage({ type: 'sse_status', healthy: false });
      if (closed) return;
      if (stream.readyState === EventSource.CLOSED) {
        try { stream.close(); } catch { /* noop */ }
        if (es === stream) es = null;
        scheduleReconnect();
      }
    });
  };

  openStream();

  return () => {
    closed = true;
    sseHealthy = false;
    liveChannel?.postMessage({ type: 'sse_status', healthy: false });
    if (reconnectTimer) {
      clearTimeout(reconnectTimer);
      reconnectTimer = null;
    }
    if (es) {
      try { es.close(); } catch { /* noop */ }
      es = null;
    }
  };
}

function syncOnFocusThrottled() {
  const now = Date.now();
  if (now - lastFocusSyncAt < 1500) return;
  lastFocusSyncAt = now;
  void syncReportsFromServer();
}

function connectLiveUpdates() {
  if (liveChannel) {
    liveChannel.addEventListener('message', async (ev) => {
      const msg = ev.data;
      if (!msg || typeof msg !== 'object') return;
      try {
        if (msg.type === 'sse_status') {
          leaderSseHealthy = Boolean(msg.healthy);
        } else if (msg.type === 'sse_ping' && sseHealthy) {
          liveChannel.postMessage({ type: 'sse_status', healthy: true });
        } else if (msg.type === 'report_published' && msg.summary?.id) {
          await handlePublishedSummary(msg.summary);
        } else if (msg.type === 'report_updated' && msg.summary?.id) {
          await handleUpdatedSummary(msg.summary, msg.source);
        } else if (msg.type === 'sse_reconnected') {
          await Promise.all([loadWorkspaceMeta(), syncReportsFromServer()]);
        } else if (msg.type === 'workspaces_updated') {
          await loadWorkspaceMeta();
        } else if (msg.type === 'canvas_updated') {
          app.notifyCanvasSSE?.('canvas_updated', msg.detail);
        } else if (msg.type === 'canvas_annotations_updated') {
          app.notifyCanvasSSE?.('canvas_annotations_updated', msg.detail);
        } else if (msg.type === 'canvas_handoff_updated') {
          app.notifyCanvasSSE?.('canvas_handoff_updated', msg.detail);
        }
      } catch (err) {
        console.warn('Dioptra: error procesando mensaje multi-pestaña:', err);
        void syncReportsFromServer();
      }
    });
    liveChannel.postMessage({ type: 'sse_ping' });
  }

  let stopLeaderSSE = null;
  let releaseLeaderLock = null;
  if (navigator?.locks?.request && liveChannel) {
    navigator.locks.request('dioptra-sse-leader', () => new Promise((resolve) => {
      releaseLeaderLock = resolve;
      stopLeaderSSE = startLocalSSEStream();
    })).catch(() => {
      stopLeaderSSE = startLocalSSEStream();
    });
  } else {
    stopLeaderSSE = startLocalSSEStream();
  }

  const cleanup = () => {
    if (stopLeaderSSE) {
      stopLeaderSSE();
      stopLeaderSSE = null;
    }
    if (releaseLeaderLock) {
      releaseLeaderLock();
      releaseLeaderLock = null;
    }
  };
  window.addEventListener('pagehide', cleanup);
  window.addEventListener('beforeunload', cleanup);

  document.addEventListener('visibilitychange', () => {
    if (document.visibilityState === 'visible') {
      syncOnFocusThrottled();
    }
  });
  window.addEventListener('focus', () => {
    syncOnFocusThrottled();
  });
  window.addEventListener('pageshow', (e) => {
    if (e.persisted) {
      syncOnFocusThrottled();
    }
  });

  setInterval(() => {
    if (document.visibilityState !== 'visible') return;
    if (isAnySseHealthy() && Date.now() - lastSyncAt < 60000) return;
    lastSyncAt = Date.now();
    void syncReportsFromServer();
  }, 5000);
}

bootstrap();
