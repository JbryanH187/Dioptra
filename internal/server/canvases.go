package server

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"mime"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strings"

	"dioptra/internal/mcpserver"
	"dioptra/internal/store"
)

const (
	// DesignCanvasCSP aísla las pantallas de un lienzo multipantalla: permite scripts
	// propios del bundle local, media local (.mp4/.webm/.mp3/.wav) y tipografías web de
	// Google Fonts (solo lectura visual), pero bloquea scripts externos, llamadas de red
	// (connect-src 'none') y montaje en orígenes ajenos (frame-ancestors 'self'). La UI
	// además monta cada pantalla en <iframe sandbox="allow-scripts"> (origen opaco null), y
	// `sandbox allow-scripts` da ese mismo origen opaco a una pantalla abierta directamente en
	// una pestaña («Abrir»): no puede enmarcar ni leer "/" (donde vive el token local).
	DesignCanvasCSP = "default-src 'self' data: blob:; script-src 'self' 'unsafe-inline'; style-src 'self' 'unsafe-inline' https://fonts.googleapis.com; img-src 'self' https: data: blob:; media-src 'self' data: blob:; font-src 'self' https://fonts.gstatic.com data:; connect-src 'none'; frame-ancestors 'self'; sandbox allow-scripts"

	designCanvasMaxFileBytes  = 8 << 20  // 8 MiB por archivo estático del lienzo
	designCanvasMaxMediaBytes = 64 << 20 // 64 MiB para videos/audio locales (.mp4/.webm/.mp3/.wav)
)

// designCanvasProbeScript se inyecta únicamente en la respuesta HTTP de pantallas .html
// del lienzo (nunca toca los archivos en disco). Permite que el modal de Dioptra consulte
// de solo lectura qué elemento HTML está debajo del punto anotado y detecte navegación en
// modo Prototipo, manteniendo sandbox="allow-scripts" (origen opaco null).
const designCanvasProbeScript = `<script>(function(){
function cssPath(el){
  if(!el||el.nodeType!==1)return "";
  if(el.id)return "#"+el.id;
  var parts=[];var cur=el;
  for(var d=0;cur&&cur.nodeType===1&&d<4;d++){
    var seg=cur.tagName.toLowerCase();
    if(cur.classList&&cur.classList.length){
      var cls=[];for(var i=0;i<cur.classList.length&&cls.length<2;i++){var c=cur.classList[i];if(c&&!/^dx-/.test(c))cls.push(c);}
      if(cls.length)seg+="."+cls.join(".");
    }
    parts.unshift(seg);
    if(cur.id)break;
    cur=cur.parentElement;
  }
  return parts.join(" > ");
}
addEventListener("message",function(e){
  if(e.source!==parent||!e.data||!e.data.dxProbePoint)return;
  var p=e.data.dxProbePoint;
  var w=window.innerWidth||document.documentElement.clientWidth||1;
  var h=window.innerHeight||document.documentElement.clientHeight||1;
  var x=Math.max(0,Math.min(w-1,Math.round((Number(p.x)||0)*w)));
  var y=Math.max(0,Math.min(h-1,Math.round((Number(p.y)||0)*h)));
  var el=document.elementFromPoint(x,y);
  var txt=(el&&el.innerText?el.innerText:(el&&el.textContent?el.textContent:"")).replace(/\s+/g," ").trim().slice(0,120);
  parent.postMessage({dxProbeHit:{reqId:p.reqId||"",selector:cssPath(el),tag:el?el.tagName.toLowerCase():"",text:txt}},"*");
});
addEventListener("DOMContentLoaded",function(){
  var file=location.pathname.split("/").pop()||"";
  try{parent.postMessage({dxCanvasNav:{file:file,title:document.title||file}},"*");}catch(_){}
});
})();</script>`

func (s *AppServer) registerCanvasRoutes() {
	s.mux.HandleFunc("GET /api/canvases", s.handleListCanvases)
	s.mux.HandleFunc("POST /api/canvases/register", s.handleRegisterCanvas)
	s.mux.HandleFunc("GET /api/canvases/{project}/{canvasId}/manifest", s.handleCanvasManifest)
	s.mux.HandleFunc("GET /api/canvases/{project}/{canvasId}/annotations", s.handleListCanvasAnnotations)
	s.mux.HandleFunc("POST /api/canvases/{project}/{canvasId}/annotations", s.handleCreateCanvasAnnotation)
	s.mux.HandleFunc("POST /api/canvases/{project}/{canvasId}/annotations/resolve", s.handleResolveCanvasAnnotations)
	s.mux.HandleFunc("PATCH /api/canvases/{project}/{canvasId}/annotations/{annId}", s.handleUpdateCanvasAnnotation)
	s.mux.HandleFunc("DELETE /api/canvases/{project}/{canvasId}/annotations/{annId}", s.handleDeleteCanvasAnnotation)
	s.mux.HandleFunc("GET /api/canvases/{project}/{canvasId}/handoffs", s.handleListCanvasHandoffs)
	s.mux.HandleFunc("PUT /api/canvases/{project}/{canvasId}/handoffs", s.handlePutCanvasHandoff)
	s.mux.HandleFunc("GET /canvases/{project}/{canvasId}/{file...}", s.handleServeCanvasAsset)
	s.mux.HandleFunc("GET /canvas-assets/{assetKey}/{file...}", s.handleServeCanvasAssetByKey)
}

// --- Implementación mcpserver.CanvasBackend ---

var (
	_ mcpserver.CanvasBackend        = (*AppServer)(nil)
	_ mcpserver.CanvasHandoffBackend = (*AppServer)(nil)
	_ mcpserver.CanvasHandoffBackend = (*mcpserver.HTTPBridgeBackend)(nil)
)

func (s *AppServer) CanvasRegister(ctx context.Context, in mcpserver.CanvasRegisterInput) (*mcpserver.CanvasRegisterOutput, error) {
	c, err := s.store.UpsertDesignCanvas(ctx, in.Project, in.CanvasID, in.Title, in.DirPath, in.EntryJSON)
	if err != nil {
		return nil, err
	}
	s.hub.Broadcast("workspaces_updated", map[string]any{
		"action":  "canvas_register",
		"summary": fmt.Sprintf("Lienzo %s registrado en %s", c.Title, c.ProjectKey),
	})
	s.hub.Broadcast("canvas_updated", map[string]any{
		"project":  c.ProjectKey,
		"canvasId": c.CanvasID,
		"title":    c.Title,
	})
	return &mcpserver.CanvasRegisterOutput{
		OK:     true,
		Canvas: *c,
		URL:    fmt.Sprintf("%s/?project=%s&canvas=%s", s.baseURL, url.QueryEscape(c.ProjectKey), url.QueryEscape(c.CanvasID)),
	}, nil
}

func (s *AppServer) CanvasList(ctx context.Context, in mcpserver.CanvasListInput) (*mcpserver.CanvasListOutput, error) {
	list, err := s.store.ListDesignCanvases(ctx, in.Project)
	if err != nil {
		return nil, err
	}
	return &mcpserver.CanvasListOutput{
		Count:    len(list),
		Canvases: list,
	}, nil
}

func (s *AppServer) CanvasGetFeedback(ctx context.Context, in mcpserver.CanvasFeedbackInput) (*mcpserver.CanvasFeedbackOutput, error) {
	status := strings.TrimSpace(in.Status)
	if status == "" {
		status = "open"
	}
	canvasID := strings.TrimSpace(in.CanvasID)
	if canvasID == "_" {
		canvasID = ""
	}
	list, err := s.store.ListCanvasAnnotationsFiltered(ctx, in.Project, canvasID, store.CanvasAnnotationFilter{
		Status:    status,
		BoardFile: in.BoardFile,
		Intent:    in.Intent,
	})
	if err != nil {
		return nil, err
	}
	return &mcpserver.CanvasFeedbackOutput{
		Project:     s.store.ResolveProjectKey(ctx, in.Project),
		CanvasID:    canvasID,
		Count:       len(list),
		Annotations: list,
		Summary:     formatAnnotationsSummary(list),
	}, nil
}

func (s *AppServer) CanvasResolveFeedback(ctx context.Context, in mcpserver.CanvasResolveInput) (*mcpserver.CanvasResolveOutput, error) {
	status := strings.TrimSpace(in.Status)
	if status == "" {
		status = "applied"
	}
	resolvedBy := strings.TrimSpace(in.ResolvedBy)
	if resolvedBy == "" {
		resolvedBy = "agente"
	}
	ids := in.AllIDs()
	updated, unknown, err := s.store.ResolveCanvasAnnotations(ctx, in.Project, in.CanvasID, ids, status, in.Note, resolvedBy)
	if err != nil {
		return nil, err
	}
	if len(updated) == 0 {
		return nil, fmt.Errorf("anotaciones no encontradas: %s: %w", strings.Join(unknown, ", "), sql.ErrNoRows)
	}
	for _, ann := range updated {
		s.hub.Broadcast("canvas_annotations_updated", map[string]any{
			"project":   ann.ProjectKey,
			"canvasId":  ann.CanvasID,
			"boardFile": ann.BoardFile,
			"id":        ann.ID,
			"status":    ann.Status,
		})
	}
	return &mcpserver.CanvasResolveOutput{
		OK:          true,
		Count:       len(updated),
		Annotation:  updated[0],
		Annotations: updated,
		Unknown:     unknown,
	}, nil
}

// CanvasHandoff registra el estado de entrega de una pantalla y lo emite por SSE.
func (s *AppServer) CanvasHandoff(ctx context.Context, in mcpserver.CanvasHandoffInput) (*mcpserver.CanvasHandoffOutput, error) {
	h, err := s.store.SetCanvasHandoff(ctx, in.Project, in.CanvasID, store.CanvasHandoffInput{
		BoardFile:  in.BoardFile,
		Status:     in.Status,
		Note:       in.Note,
		PreviewURL: in.PreviewURL,
		PartID:     in.PartID,
	})
	if err != nil {
		return nil, err
	}
	s.hub.Broadcast("canvas_handoff_updated", map[string]any{
		"project":    h.ProjectKey,
		"canvasId":   h.CanvasID,
		"boardFile":  h.BoardFile,
		"partId":     h.PartID,
		"status":     h.Status,
		"previewUrl": h.PreviewURL,
	})
	return &mcpserver.CanvasHandoffOutput{OK: true, Handoff: *h}, nil
}

func formatAnnotationsSummary(list []store.CanvasAnnotation) string {
	if len(list) == 0 {
		return "Sin comentarios pendientes en este lienzo."
	}
	var b strings.Builder
	for i, a := range list {
		if i > 0 {
			b.WriteByte('\n')
		}
		target := ""
		if a.TargetSelector != "" || a.TargetText != "" {
			target = fmt.Sprintf(" [el: %s %q]", a.TargetSelector, a.TargetText)
		}
		geomRaw, err := json.Marshal(a.Geometry)
		if err != nil || len(geomRaw) == 0 {
			geomRaw = []byte("{}")
		}
		intent := a.Intent
		if intent == "" {
			intent = "change"
		}
		fmt.Fprintf(&b, "- [%s · %s · %s · %s · %s]%s geom=%s — %s",
			a.ID, a.BoardFile, intent, a.Kind, a.Status, target, string(geomRaw), a.Comment)
		// Filas previas a v9 reabiertas pueden conservar una nota vieja: solo applied/resolved la muestran.
		if a.ResolutionNote != "" && a.Status != "open" {
			fmt.Fprintf(&b, " (nota: %s)", a.ResolutionNote)
		}
	}
	return b.String()
}

// --- Handlers HTTP ---

func (s *AppServer) handleListCanvases(w http.ResponseWriter, r *http.Request) {
	out, err := s.CanvasList(r.Context(), mcpserver.CanvasListInput{Project: r.URL.Query().Get("project")})
	if err != nil {
		writeCanvasError(w, r, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *AppServer) handleRegisterCanvas(w http.ResponseWriter, r *http.Request) {
	var in mcpserver.CanvasRegisterInput
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64*1024))
	if err := dec.Decode(&in); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": fmt.Sprintf("JSON inválido: %v", err)})
		return
	}
	out, err := s.CanvasRegister(r.Context(), in)
	if err != nil {
		writeCanvasError(w, r, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *AppServer) handleCanvasManifest(w http.ResponseWriter, r *http.Request) {
	project := r.PathValue("project")
	canvasID := r.PathValue("canvasId")
	c, err := s.store.GetDesignCanvas(r.Context(), project, canvasID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			writeJSON(w, http.StatusNotFound, map[string]any{"error": "lienzo no encontrado"})
			return
		}
		writeCanvasError(w, r, http.StatusInternalServerError, err)
		return
	}

	rawManifest, err := readContainedCanvasFile(c.DirPath, c.EntryJSON)
	if err != nil {
		log.Printf("dioptra: %s %s: manifiesto inaccesible: %v", r.Method, r.URL.Path, err)
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "manifiesto inaccesible"})
		return
	}
	var manifest any
	if err := json.Unmarshal(rawManifest, &manifest); err != nil {
		writeJSON(w, http.StatusUnprocessableEntity, map[string]any{"error": fmt.Sprintf("canvas.json inválido: %v", err)})
		return
	}
	annotations, err := s.store.ListCanvasAnnotations(r.Context(), c.ProjectKey, c.CanvasID, "all", "")
	if err != nil {
		writeCanvasError(w, r, http.StatusInternalServerError, err)
		return
	}
	handoffs, err := s.store.ListCanvasHandoffs(r.Context(), c.ProjectKey, c.CanvasID)
	if err != nil {
		writeCanvasError(w, r, http.StatusInternalServerError, err)
		return
	}
	// Directorio base relativo donde viven las pantallas *.dc.html respecto a dir_path (p. ej. "project/").
	// Las pantallas se sirven bajo /canvas-assets/{clave aleatoria}/: solo quien lee este
	// manifiesto (la UI del mismo origen) conoce la ruta que recibe ACAO: null.
	assetDir := path.Dir(strings.ReplaceAll(c.EntryJSON, `\`, "/"))
	baseHref := fmt.Sprintf("/canvases/%s/%s/", url.PathEscape(c.ProjectKey), url.PathEscape(c.CanvasID))
	if c.AssetKey != "" {
		baseHref = "/canvas-assets/" + c.AssetKey + "/"
	}
	if assetDir != "." && assetDir != "" && assetDir != "/" {
		baseHref += strings.Trim(assetDir, "/") + "/"
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"canvas":      c,
		"manifest":    manifest,
		"annotations": annotations,
		"handoffs":    handoffs,
		"baseHref":    baseHref,
	})
}

func writeCanvasStoreError(w http.ResponseWriter, r *http.Request, err error) {
	if errors.Is(err, sql.ErrNoRows) {
		writeCanvasError(w, r, http.StatusNotFound, err)
		return
	}
	writeCanvasError(w, r, http.StatusBadRequest, err)
}

// publicErrorText quita del mensaje el texto del error envuelto con %w (p. ej. "sql: no rows in
// result set" o errores del sistema de archivos): el cliente ve solo el contexto propio de Dioptra.
func publicErrorText(err error) string {
	msg := err.Error()
	for inner := errors.Unwrap(err); inner != nil; inner = errors.Unwrap(inner) {
		if t := inner.Error(); t != "" && strings.HasSuffix(msg, t) && len(msg) > len(t) {
			msg = strings.TrimRight(strings.TrimSuffix(msg, t), ": ")
			break
		}
	}
	// Envuelto pero sin sufijo reconocible (p. ej. %w a mitad del texto): mensaje genérico.
	if strings.TrimSpace(msg) == "" || (msg == err.Error() && errors.Unwrap(err) != nil) {
		return "error interno de Dioptra"
	}
	return msg
}

// writeCanvasError responde un error de las rutas del lienzo sin texto interno; el error completo
// queda en el log del demonio. Los 500 devuelven un mensaje genérico.
func writeCanvasError(w http.ResponseWriter, r *http.Request, status int, err error) {
	msg := publicErrorText(err)
	if status >= http.StatusInternalServerError {
		msg = "error interno de Dioptra"
	}
	if msg != err.Error() {
		log.Printf("dioptra: %s %s: %d: %v", r.Method, r.URL.Path, status, err)
	}
	writeJSON(w, status, map[string]any{"error": msg})
}

func (s *AppServer) handleResolveCanvasAnnotations(w http.ResponseWriter, r *http.Request) {
	var payload struct {
		IDs        []string `json:"ids"`
		Status     string   `json:"status"`
		Note       string   `json:"note"`
		ResolvedBy string   `json:"resolvedBy"`
	}
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 256*1024))
	if err := dec.Decode(&payload); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": fmt.Sprintf("JSON inválido: %v", err)})
		return
	}
	resolvedBy := strings.TrimSpace(payload.ResolvedBy)
	if resolvedBy == "" {
		resolvedBy = "usuario"
	}
	out, err := s.CanvasResolveFeedback(r.Context(), mcpserver.CanvasResolveInput{
		Project:    r.PathValue("project"),
		CanvasID:   r.PathValue("canvasId"),
		IDs:        payload.IDs,
		Status:     payload.Status,
		Note:       payload.Note,
		ResolvedBy: resolvedBy,
	})
	if err != nil {
		writeCanvasStoreError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *AppServer) handleListCanvasHandoffs(w http.ResponseWriter, r *http.Request) {
	list, err := s.store.ListCanvasHandoffs(r.Context(), r.PathValue("project"), r.PathValue("canvasId"))
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			writeJSON(w, http.StatusNotFound, map[string]any{"error": "lienzo no encontrado"})
			return
		}
		writeCanvasError(w, r, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"count": len(list), "handoffs": list})
}

func (s *AppServer) handlePutCanvasHandoff(w http.ResponseWriter, r *http.Request) {
	var payload struct {
		BoardFile  string `json:"board_file"`
		Status     string `json:"status"`
		Note       string `json:"note"`
		PreviewURL string `json:"preview_url"`
		PartID     string `json:"part_id"`
	}
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64*1024))
	if err := dec.Decode(&payload); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": fmt.Sprintf("JSON inválido: %v", err)})
		return
	}
	out, err := s.CanvasHandoff(r.Context(), mcpserver.CanvasHandoffInput{
		Project:    r.PathValue("project"),
		CanvasID:   r.PathValue("canvasId"),
		BoardFile:  payload.BoardFile,
		Status:     payload.Status,
		Note:       payload.Note,
		PreviewURL: payload.PreviewURL,
		PartID:     payload.PartID,
	})
	if err != nil {
		writeCanvasStoreError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *AppServer) handleListCanvasAnnotations(w http.ResponseWriter, r *http.Request) {
	out, err := s.CanvasGetFeedback(r.Context(), mcpserver.CanvasFeedbackInput{
		Project:   r.PathValue("project"),
		CanvasID:  r.PathValue("canvasId"),
		Status:    r.URL.Query().Get("status"),
		BoardFile: r.URL.Query().Get("board"),
		Intent:    r.URL.Query().Get("intent"),
	})
	if err != nil {
		if strings.Contains(err.Error(), "intent inválido") {
			writeCanvasError(w, r, http.StatusBadRequest, err)
			return
		}
		writeCanvasError(w, r, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *AppServer) handleCreateCanvasAnnotation(w http.ResponseWriter, r *http.Request) {
	var payload struct {
		PageID         string         `json:"pageId"`
		BoardFile      string         `json:"boardFile"`
		Kind           string         `json:"kind"`
		Geometry       map[string]any `json:"geometry"`
		TargetSelector string         `json:"targetSelector"`
		TargetText     string         `json:"targetText"`
		Comment        string         `json:"comment"`
		Author         string         `json:"author"`
		Intent         string         `json:"intent"`
		PartID         string         `json:"partId"`
	}
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 128*1024))
	if err := dec.Decode(&payload); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": fmt.Sprintf("JSON inválido: %v", err)})
		return
	}
	ann, err := s.store.CreateCanvasAnnotation(r.Context(), store.CanvasAnnotation{
		ProjectKey:     r.PathValue("project"),
		CanvasID:       r.PathValue("canvasId"),
		PageID:         payload.PageID,
		BoardFile:      payload.BoardFile,
		Kind:           payload.Kind,
		Geometry:       payload.Geometry,
		TargetSelector: payload.TargetSelector,
		TargetText:     payload.TargetText,
		Comment:        payload.Comment,
		Author:         payload.Author,
		Intent:         payload.Intent,
		PartID:         payload.PartID,
	})
	if err != nil {
		writeCanvasError(w, r, http.StatusBadRequest, err)
		return
	}
	s.hub.Broadcast("canvas_annotations_updated", map[string]any{
		"project":   ann.ProjectKey,
		"canvasId":  ann.CanvasID,
		"boardFile": ann.BoardFile,
		"id":        ann.ID,
		"status":    ann.Status,
	})
	writeJSON(w, http.StatusCreated, map[string]any{"ok": true, "annotation": ann})
}

func (s *AppServer) handleUpdateCanvasAnnotation(w http.ResponseWriter, r *http.Request) {
	var payload struct {
		Status         string `json:"status"`
		Comment        string `json:"comment"`
		Intent         string `json:"intent"`
		ResolutionNote string `json:"resolutionNote"`
		ResolvedBy     string `json:"resolvedBy"`
	}
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64*1024))
	if err := dec.Decode(&payload); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": fmt.Sprintf("JSON inválido: %v", err)})
		return
	}
	ann, err := s.store.PatchCanvasAnnotation(
		r.Context(),
		r.PathValue("project"),
		r.PathValue("canvasId"),
		r.PathValue("annId"),
		store.CanvasAnnotationPatch{
			Status:         payload.Status,
			Comment:        payload.Comment,
			Intent:         payload.Intent,
			ResolutionNote: payload.ResolutionNote,
			ResolvedBy:     payload.ResolvedBy,
		},
	)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			writeJSON(w, http.StatusNotFound, map[string]any{"error": "anotación no encontrada"})
			return
		}
		writeCanvasError(w, r, http.StatusBadRequest, err)
		return
	}
	s.hub.Broadcast("canvas_annotations_updated", map[string]any{
		"project":   ann.ProjectKey,
		"canvasId":  ann.CanvasID,
		"boardFile": ann.BoardFile,
		"id":        ann.ID,
		"status":    ann.Status,
	})
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "annotation": ann})
}

func (s *AppServer) handleDeleteCanvasAnnotation(w http.ResponseWriter, r *http.Request) {
	ok, err := s.store.DeleteCanvasAnnotation(r.Context(), r.PathValue("project"), r.PathValue("canvasId"), r.PathValue("annId"))
	if err != nil {
		writeCanvasError(w, r, http.StatusInternalServerError, err)
		return
	}
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "anotación no encontrada"})
		return
	}
	s.hub.Broadcast("canvas_annotations_updated", map[string]any{
		"project":  r.PathValue("project"),
		"canvasId": r.PathValue("canvasId"),
		"id":       r.PathValue("annId"),
		"deleted":  true,
	})
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func isCanvasMediaExt(ext string) bool {
	switch ext {
	case ".mp4", ".webm", ".ogg", ".ogv", ".mp3", ".wav", ".m4a":
		return true
	default:
		return false
	}
}

func canvasContentType(ext string, sniff []byte) string {
	switch ext {
	case ".html", ".htm":
		return "text/html; charset=utf-8"
	case ".js", ".mjs":
		return "application/javascript; charset=utf-8"
	case ".css":
		return "text/css; charset=utf-8"
	case ".json":
		return "application/json; charset=utf-8"
	case ".svg":
		return "image/svg+xml"
	case ".mp4":
		return "video/mp4"
	case ".webm":
		return "video/webm"
	case ".ogg", ".ogv":
		return "video/ogg"
	case ".mp3":
		return "audio/mpeg"
	case ".wav":
		return "audio/wav"
	case ".m4a":
		return "audio/mp4"
	}
	if ct := mime.TypeByExtension(ext); ct != "" {
		return ct
	}
	if len(sniff) > 0 {
		return http.DetectContentType(sniff)
	}
	return "application/octet-stream"
}

// canvasSubresourceDests son los Sec-Fetch-Dest de subrecursos que una pantalla del lienzo pide
// en modo CORS desde su iframe sandbox (módulos, workers, fuentes, imágenes/medios con
// crossorigin). fetch()/XHR ("empty") quedan fuera: la CSP del lienzo ya impone connect-src 'none'.
var canvasSubresourceDests = map[string]bool{
	"script": true, "worker": true, "sharedworker": true, "font": true, "style": true,
	"image": true, "audio": true, "video": true, "track": true,
}

// setCanvasAssetCORS sustituye el antiguo ACAO=*: solo responde ACAO "null" cuando el Origin es
// exactamente "null" (iframe sandbox="allow-scripts" de la UI), la petición llegó por la ruta con
// clave aleatoria del lienzo y, si el navegador envía Sec-Fetch-Dest, es un subrecurso (no fetch()).
// Orígenes reales nunca reciben ACAO.
func setCanvasAssetCORS(w http.ResponseWriter, r *http.Request, keyed bool) {
	w.Header().Add("Vary", "Origin")
	w.Header().Add("Vary", "Sec-Fetch-Dest")
	if !keyed || r.Header.Get("Origin") != "null" {
		return
	}
	if dest := strings.ToLower(strings.TrimSpace(r.Header.Get("Sec-Fetch-Dest"))); dest != "" && !canvasSubresourceDests[dest] {
		return
	}
	w.Header().Set("Access-Control-Allow-Origin", "null")
}

// handleServeCanvasAssetByKey sirve los archivos del lienzo bajo /canvas-assets/{clave}/ (la ruta
// que publica baseHref en el manifiesto).
func (s *AppServer) handleServeCanvasAssetByKey(w http.ResponseWriter, r *http.Request) {
	c, err := s.store.GetDesignCanvasByAssetKey(r.Context(), r.PathValue("assetKey"))
	if err != nil {
		http.NotFound(w, r)
		return
	}
	s.serveCanvasFile(w, r, c, true)
}

// handleServeCanvasAsset mantiene la ruta legacy /canvases/{project}/{canvasId}/… (sin CORS).
func (s *AppServer) handleServeCanvasAsset(w http.ResponseWriter, r *http.Request) {
	c, err := s.store.GetDesignCanvas(r.Context(), r.PathValue("project"), r.PathValue("canvasId"))
	if err != nil {
		http.NotFound(w, r)
		return
	}
	s.serveCanvasFile(w, r, c, false)
}

func (s *AppServer) serveCanvasFile(w http.ResponseWriter, r *http.Request, c *store.DesignCanvas, keyed bool) {
	rawRel := r.PathValue("file")
	rel, ok := cleanRelPath(rawRel)
	if !ok || isBlockedPath(rel) {
		http.Error(w, "ruta no permitida", http.StatusForbidden)
		return
	}
	ext := strings.ToLower(path.Ext(rel))

	// Media local (.mp4/.webm/.mp3/.wav): servir vía http.ServeContent para soporte
	// nativo de HTTP Range (206 Partial Content / scrubbing) y límite de 64 MiB.
	if isCanvasMediaExt(ext) {
		f, fi, err := openContainedCanvasFile(c.DirPath, rel, designCanvasMaxMediaBytes)
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				http.NotFound(w, r)
				return
			}
			http.Error(w, "ruta no permitida", http.StatusForbidden)
			return
		}
		defer f.Close()
		w.Header().Set("Content-Security-Policy", DesignCanvasCSP)
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Cache-Control", "no-store")
		setCanvasAssetCORS(w, r, keyed)
		w.Header().Set("Content-Type", canvasContentType(ext, nil))
		http.ServeContent(w, r, fi.Name(), fi.ModTime(), f)
		return
	}

	data, err := readContainedCanvasFile(c.DirPath, rel)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			http.NotFound(w, r)
			return
		}
		http.Error(w, "ruta no permitida", http.StatusForbidden)
		return
	}

	ct := canvasContentType(ext, data)
	w.Header().Set("Content-Security-Policy", DesignCanvasCSP)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "no-store")
	if ext != ".html" && ext != ".htm" {
		// Permite que iframes sandbox="allow-scripts" (origen opaco null) carguen
		// módulos ES locales (.js/.mjs), fuentes y assets propios; nunca ACAO=*.
		setCanvasAssetCORS(w, r, keyed)
	}
	w.Header().Set("Content-Type", ct)

	if ext == ".html" || ext == ".htm" {
		data = injectCanvasProbe(data)
	}
	_, _ = w.Write(data)
}

func openContainedCanvasFile(rootDir, rel string, maxBytes int64) (*os.File, os.FileInfo, error) {
	cleanRel, ok := cleanRelPath(rel)
	if !ok || isBlockedPath(cleanRel) {
		return nil, nil, errors.New("ruta bloqueada")
	}
	realRoot, err := filepath.EvalSymlinks(rootDir)
	if err != nil {
		return nil, nil, err
	}
	realPath, err := filepath.EvalSymlinks(filepath.Join(realRoot, filepath.FromSlash(cleanRel)))
	if err != nil {
		return nil, nil, err
	}
	inner, err := filepath.Rel(realRoot, realPath)
	if err != nil || inner == ".." || strings.HasPrefix(inner, ".."+string(filepath.Separator)) || filepath.IsAbs(inner) {
		return nil, nil, errors.New("ruta fuera del lienzo")
	}
	if isBlockedPath(filepath.ToSlash(inner)) {
		return nil, nil, errors.New("archivo bloqueado")
	}
	fi, err := os.Stat(realPath)
	if err != nil {
		return nil, nil, err
	}
	if !fi.Mode().IsRegular() || fi.Size() > maxBytes {
		return nil, nil, errors.New("archivo no válido o excede límite")
	}
	f, err := os.Open(realPath)
	if err != nil {
		return nil, nil, err
	}
	return f, fi, nil
}

func readContainedCanvasFile(rootDir, rel string) ([]byte, error) {
	f, _, err := openContainedCanvasFile(rootDir, rel, designCanvasMaxFileBytes)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, designCanvasMaxFileBytes+1))
	if err != nil {
		return nil, err
	}
	if len(data) > designCanvasMaxFileBytes {
		return nil, errors.New("archivo excede límite")
	}
	return data, nil
}

func injectCanvasProbe(htmlBytes []byte) []byte {
	lower := bytes.ToLower(htmlBytes)
	probe := []byte(designCanvasProbeScript)
	if idx := bytes.LastIndex(lower, []byte("</body>")); idx >= 0 {
		out := make([]byte, 0, len(htmlBytes)+len(probe))
		out = append(out, htmlBytes[:idx]...)
		out = append(out, probe...)
		out = append(out, htmlBytes[idx:]...)
		return out
	}
	return append(htmlBytes, probe...)
}
