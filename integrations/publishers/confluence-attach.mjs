#!/usr/bin/env node
// ==========================================================================
// Dioptra Share Hub — Script CLI opcional para adjuntar .pptx/.zip a Confluence
// Invocado por ~/.dioptra/publishers.json (kind: "command", sin shell).
//
// Variables de entorno requeridas:
//   CONFLUENCE_BASE_URL   ej. https://tu-dominio.atlassian.net/wiki
//   CONFLUENCE_PAGE_ID    ID numérico de la página destino
//   CONFLUENCE_USER_EMAIL correo Atlassian (Cloud) o vacío para PAT Data Center
//   CONFLUENCE_API_TOKEN  API Token o Personal Access Token
// ==========================================================================

import { readFileSync } from 'node:fs';
import { basename } from 'node:path';

function readArg(flag) {
  const idx = process.argv.indexOf(flag);
  return idx >= 0 && idx + 1 < process.argv.length ? process.argv[idx + 1] : '';
}

const filePath = readArg('--file');
const title = readArg('--title') || 'Artefacto Dioptra';
const baseUrl = (process.env.CONFLUENCE_BASE_URL || '').replace(/\/+$/, '');
const pageId = (process.env.CONFLUENCE_PAGE_ID || '').trim();
const email = (process.env.CONFLUENCE_USER_EMAIL || '').trim();
const token = (process.env.CONFLUENCE_API_TOKEN || '').trim();

if (!filePath || !baseUrl || !pageId || !token) {
  console.error('Faltan CONFLUENCE_BASE_URL, CONFLUENCE_PAGE_ID, CONFLUENCE_API_TOKEN o --file');
  process.exit(2);
}

const authHeader = email
  ? `Basic ${Buffer.from(`${email}:${token}`).toString('base64')}`
  : `Bearer ${token}`;

const fileBytes = readFileSync(filePath);
const fileName = basename(filePath);
const form = new FormData();
form.append('file', new Blob([fileBytes]), fileName);
form.append('comment', `Actualizado desde Dioptra Share Hub: ${title}`);

const endpoint = `${baseUrl}/rest/api/content/${encodeURIComponent(pageId)}/child/attachment`;
const resp = await fetch(endpoint, {
  method: 'PUT',
  headers: {
    Authorization: authHeader,
    'X-Atlassian-Token': 'nocheck',
    Accept: 'application/json'
  },
  body: form
});

if (!resp.ok) {
  const errText = await resp.text();
  console.error(`Confluence HTTP ${resp.status}: ${errText.slice(0, 300)}`);
  process.exit(1);
}

const payload = await resp.json();
const webui = payload?.results?.[0]?._links?.webui || `/pages/viewpage.action?pageId=${pageId}`;
console.log(`${baseUrl}${webui}`);
