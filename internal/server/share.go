package server

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"path"
	"strings"

	"dioptra/internal/e2e"
	"dioptra/internal/export"
	"dioptra/internal/publishers"
)

func (s *AppServer) registerShareRoutes() {
	s.mux.HandleFunc("GET /api/reports/{id}/export", s.handleExportReport)
	s.mux.HandleFunc("GET /api/canvases/{project}/{canvasId}/export", s.handleExportCanvas)
	s.mux.HandleFunc("GET /api/publishers", s.handleListPublishers)
	s.mux.HandleFunc("POST /api/publishers/{destId}/send", s.handleSendPublisher)
}

func (s *AppServer) publishersManager() *publishers.Manager {
	s.pubOnce.Do(func() {
		s.publishers = publishers.NewManager(s.store.BaseDir())
	})
	return s.publishers
}

func (s *AppServer) handleExportReport(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(r.PathValue("id"))
	format := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("format")))
	blockPath := strings.TrimSpace(r.URL.Query().Get("block"))
	if format == "" {
		format = "pptx"
	}

	if format == "clipboard" {
		env, err := s.store.GetEnvelope(r.Context(), id)
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				writeJSON(w, http.StatusNotFound, map[string]any{"error": "reporte no encontrado"})
				return
			}
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
			return
		}
		var rawMD string
		if blockPath != "" {
			scoped, _, sErr := export.ScopeEnvelopeToBlockPath(env, blockPath)
			if sErr != nil {
				writeJSON(w, http.StatusBadRequest, map[string]any{"error": sErr.Error()})
				return
			}
			env = scoped
		} else if st, err := s.store.GetReportState(r.Context(), id); err == nil {
			rawMD = st.Markdown
		}
		clip, err := export.BuildClipboardPayload(env, rawMD)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, clip)
		return
	}

	art, status, err := s.buildReportArtifact(r.Context(), id, format, blockPath)
	if err != nil {
		writeJSON(w, status, map[string]any{"error": err.Error()})
		return
	}
	w.Header().Set("Content-Type", art.ContentType)
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", art.Filename))
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(art.Data)
}

func (s *AppServer) handleExportCanvas(w http.ResponseWriter, r *http.Request) {
	project := strings.TrimSpace(r.PathValue("project"))
	canvasID := strings.TrimSpace(r.PathValue("canvasId"))
	format := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("format")))
	boardFile := strings.TrimSpace(r.URL.Query().Get("board"))
	if format == "" {
		format = "pptx"
	}

	art, status, err := s.buildCanvasArtifact(r.Context(), project, canvasID, format, boardFile)
	if err != nil {
		writeJSON(w, status, map[string]any{"error": err.Error()})
		return
	}
	w.Header().Set("Content-Type", art.ContentType)
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", art.Filename))
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(art.Data)
}

func (s *AppServer) handleListPublishers(w http.ResponseWriter, _ *http.Request) {
	list, err := s.publishersManager().ListPublic()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	if list == nil {
		list = []publishers.PublicDestination{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"destinations": list})
}

func (s *AppServer) handleSendPublisher(w http.ResponseWriter, r *http.Request) {
	destID := strings.TrimSpace(r.PathValue("destId"))
	var payload struct {
		TargetType string `json:"targetType"` // "report" | "canvas"
		ID         string `json:"id"`
		Project    string `json:"project"`
		Format     string `json:"format"`
		BlockPath  string `json:"blockPath"`
		BoardFile  string `json:"boardFile"`
	}
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64*1024))
	if err := dec.Decode(&payload); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": fmt.Sprintf("JSON inválido: %v", err)})
		return
	}

	dest, ok, err := s.publishersManager().Lookup(destID, false)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "destino no encontrado o deshabilitado"})
		return
	}

	targetType := strings.ToLower(strings.TrimSpace(payload.TargetType))
	if targetType == "" {
		targetType = "report"
	}
	format := strings.ToLower(strings.TrimSpace(payload.Format))
	if format == "" {
		format = dest.DefaultFormat
	}

	var (
		art    publishers.Artifact
		status int
	)
	switch targetType {
	case "report":
		if format == "zip" {
			format = "html"
		}
		art, status, err = s.buildReportArtifact(r.Context(), payload.ID, format, strings.TrimSpace(payload.BlockPath))
	case "canvas":
		bf := strings.TrimSpace(payload.BoardFile)
		if bf == "" && (format == "html" || format == "md") {
			format = "zip"
		} else if bf != "" && format == "md" {
			format = "html"
		}
		art, status, err = s.buildCanvasArtifact(r.Context(), payload.Project, payload.ID, format, bf)
	default:
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "targetType debe ser report o canvas"})
		return
	}
	if err != nil {
		writeJSON(w, status, map[string]any{"error": err.Error()})
		return
	}

	res, err := s.publishersManager().Send(r.Context(), dest.ID, art, false)
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *AppServer) buildReportArtifact(ctx context.Context, id, format, blockPath string) (publishers.Artifact, int, error) {
	if strings.TrimSpace(id) == "" {
		return publishers.Artifact{}, http.StatusBadRequest, errors.New("falta id del reporte")
	}
	env, err := s.store.GetEnvelope(ctx, id)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return publishers.Artifact{}, http.StatusNotFound, errors.New("reporte no encontrado")
		}
		return publishers.Artifact{}, http.StatusInternalServerError, err
	}

	var scopeSlug string
	if strings.TrimSpace(blockPath) != "" {
		scoped, subSlug, sErr := export.ScopeEnvelopeToBlockPath(env, blockPath)
		if sErr != nil {
			return publishers.Artifact{}, http.StatusBadRequest, sErr
		}
		env = scoped
		scopeSlug = subSlug
	}

	slug := scopeSlug
	if slug == "" {
		slug = export.SafeSlug(env.Report.Title)
	}
	if slug == "" {
		slug = export.SafeSlug(id)
	}

	var data []byte
	var ct, ext string
	switch format {
	case "pptx":
		ext = "pptx"
		ct = "application/vnd.openxmlformats-officedocument.presentationml.presentation"
		data, err = export.ExportReportPPTX(ctx, env, export.ReportPPTXOptions{
			LookupCanvasHTML: s.store.LookupCanvasHTML,
			ResolveMedia:     s.makeProjectCanvasMediaResolver(ctx, env.Report.Project),
		})
	case "html":
		ext = "html"
		ct = "text/html; charset=utf-8"
		data, err = export.ExportReportStandaloneHTML(ctx, env, s.store.LookupCanvasHTML)
	case "md", "markdown":
		ext = "md"
		ct = "text/markdown; charset=utf-8"
		var rawMD string
		if strings.TrimSpace(blockPath) == "" {
			if st, sErr := s.store.GetReportState(ctx, id); sErr == nil {
				rawMD = st.Markdown
			}
		}
		if strings.TrimSpace(rawMD) == "" {
			safeEnv, rErr := export.RedactEnvelope(env)
			if rErr != nil {
				return publishers.Artifact{}, http.StatusInternalServerError, rErr
			}
			rawMD = export.SynthesizeMarkdown(safeEnv)
		} else {
			rawMD = e2e.RedactText(rawMD)
		}
		data = []byte(rawMD)
	default:
		return publishers.Artifact{}, http.StatusBadRequest, fmt.Errorf("formato de reporte no soportado %q (usa pptx, html, clipboard o md)", format)
	}
	if err != nil {
		return publishers.Artifact{}, http.StatusInternalServerError, err
	}

	return publishers.Artifact{
		TargetType:  "report",
		ID:          id,
		Project:     env.Report.Project,
		Slug:        slug,
		Title:       e2e.RedactText(env.Report.Title),
		Format:      ext,
		Filename:    slug + "." + ext,
		ContentType: ct,
		Data:        data,
	}, http.StatusOK, nil
}

func (s *AppServer) buildCanvasArtifact(ctx context.Context, project, canvasID, format, boardFile string) (publishers.Artifact, int, error) {
	if strings.TrimSpace(project) == "" || strings.TrimSpace(canvasID) == "" {
		return publishers.Artifact{}, http.StatusBadRequest, errors.New("faltan project o canvasId")
	}
	c, err := s.store.GetDesignCanvas(ctx, project, canvasID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return publishers.Artifact{}, http.StatusNotFound, errors.New("lienzo no encontrado")
		}
		return publishers.Artifact{}, http.StatusInternalServerError, err
	}
	anns, _ := s.store.ListCanvasAnnotations(ctx, c.ProjectKey, c.CanvasID, "all", "")

	slug := export.SafeSlug(c.CanvasID)
	title := e2e.RedactText(c.Title)
	bf := strings.TrimSpace(boardFile)
	if bf != "" {
		slug = export.SafeSlug(c.CanvasID + "-" + strings.TrimSuffix(path.Base(bf), path.Ext(bf)))
	}

	var data []byte
	var ct, ext, filename string
	switch format {
	case "pptx":
		ext = "pptx"
		ct = "application/vnd.openxmlformats-officedocument.presentationml.presentation"
		filename = slug + ".pptx"
		data, err = export.ExportCanvasBoardPPTX(ctx, c, anns, bf)
	case "html":
		if bf == "" {
			return publishers.Artifact{}, http.StatusBadRequest, errors.New("formato html en lienzo requiere ?board=<archivo>")
		}
		ext = "html"
		ct = "text/html; charset=utf-8"
		var boardLabel string
		data, boardLabel, err = export.ExportCanvasSingleBoardHTML(c, bf)
		if boardLabel != "" {
			title = e2e.RedactText(boardLabel)
			slug = export.SafeSlug(boardLabel)
		}
		filename = slug + ".html"
	case "zip":
		ext = "zip"
		ct = "application/zip"
		filename = slug + "-bundle.zip"
		data, err = export.ExportCanvasStandaloneZIP(ctx, c, anns)
	default:
		return publishers.Artifact{}, http.StatusBadRequest, fmt.Errorf("formato de lienzo no soportado %q (usa pptx, html o zip)", format)
	}
	if err != nil {
		if errors.Is(err, export.ErrInvalidBlockPath) {
			return publishers.Artifact{}, http.StatusBadRequest, err
		}
		return publishers.Artifact{}, http.StatusInternalServerError, err
	}

	return publishers.Artifact{
		TargetType:  "canvas",
		ID:          c.CanvasID,
		Project:     c.ProjectKey,
		Slug:        slug,
		Title:       title,
		Format:      ext,
		Filename:    filename,
		ContentType: ct,
		Data:        data,
	}, http.StatusOK, nil
}

// makeProjectCanvasMediaResolver permite incrustar archivos .mp4 referenciados por un
// reporte ÚNICAMENTE si viven dentro de un DesignCanvas registrado del mismo proyecto.
func (s *AppServer) makeProjectCanvasMediaResolver(ctx context.Context, project string) func(ref string) ([]byte, string, bool) {
	canvases, err := s.store.ListDesignCanvases(ctx, project)
	if err != nil || len(canvases) == 0 {
		return nil
	}
	return func(ref string) ([]byte, string, bool) {
		clean := strings.TrimSpace(strings.ReplaceAll(ref, `\`, "/"))
		if idx := strings.IndexByte(clean, '?'); idx >= 0 {
			clean = clean[:idx]
		}
		// Soporta rutas /canvases/<project>/<canvasId>/<rel...> o nombres relativos dentro del lienzo.
		if strings.HasPrefix(clean, "/canvases/") {
			parts := strings.SplitN(strings.TrimPrefix(clean, "/canvases/"), "/", 3)
			if len(parts) == 3 {
				clean = parts[2]
			}
		}
		clean = strings.TrimPrefix(clean, "./")
		for _, c := range canvases {
			if data, rErr := export.ReadContainedFile(c.DirPath, clean, export.MaxMediaAssetBytes); rErr == nil && len(data) > 0 {
				return data, path.Base(clean), true
			}
			assetBase := path.Dir(strings.ReplaceAll(c.EntryJSON, `\`, "/"))
			if assetBase != "." && assetBase != "" && assetBase != "/" {
				joined := path.Join(assetBase, clean)
				if data, rErr := export.ReadContainedFile(c.DirPath, joined, export.MaxMediaAssetBytes); rErr == nil && len(data) > 0 {
					return data, path.Base(joined), true
				}
			}
		}
		return nil, "", false
	}
}
