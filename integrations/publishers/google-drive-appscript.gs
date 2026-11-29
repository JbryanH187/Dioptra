/**
 * Dioptra Share Hub — Receptor opcional Google Apps Script (0 SDKs en DioptraEngine).
 *
 * Despliegue:
 * 1. Crea un proyecto en https://script.google.com y pega este archivo.
 * 2. En Propiedades del script define:
 *    - FOLDER_ID: ID de la carpeta de Google Drive destino.
 * 3. Implementa como Aplicación Web y pega la URL /exec en ~/.dioptra/publishers.json (kind: "webhook").
 *    Los archivos .pptx subidos por Dioptra abren nativamente en Google Slides con sus .mp4 embebidos.
 */
function doPost(e) {
  try {
    if (!e || !e.postData) {
      return jsonOut({ ok: false, error: 'missing_body' });
    }
    var props = PropertiesService.getScriptProperties();
    var folderId = props.getProperty('FOLDER_ID');
    var folder = folderId ? DriveApp.getFolderById(folderId) : DriveApp.getRootFolder();

    var meta = {};
    if (e.parameter && e.parameter.metadata) {
      meta = JSON.parse(e.parameter.metadata);
    }

    var filename = meta.filename || ('dioptra-' + new Date().toISOString().slice(0, 10) + '.pptx');
    var contentType = meta.contentType || 'application/vnd.openxmlformats-officedocument.presentationml.presentation';
    var blob = e.parameters && e.parameters.file
      ? Utilities.newBlob(e.parameters.file, contentType, filename)
      : Utilities.newBlob(e.postData.contents, contentType, filename);

    var created = folder.createFile(blob);
    if (meta.title) {
      created.setDescription('Publicado desde DioptraEngine · ' + (meta.project || '') + ' · ' + meta.title);
    }

    return jsonOut({
      ok: true,
      id: created.getId(),
      url: created.getUrl()
    });
  } catch (err) {
    return jsonOut({ ok: false, error: String(err && err.message ? err.message : err) });
  }
}

function jsonOut(obj) {
  return ContentService
    .createTextOutput(JSON.stringify(obj))
    .setMimeType(ContentService.MimeType.JSON);
}
