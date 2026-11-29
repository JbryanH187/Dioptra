package store

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// DesignCanvas representa un lienzo multipantalla local registrado opt-in para un proyecto
// (p. ej. Tsugi en C:\Dev\tsugi\design\canvas con project/canvas.json y pantallas .dc.html).
type DesignCanvas struct {
	ProjectKey      string `json:"projectKey"`
	CanvasID        string `json:"canvasId"`
	Title           string `json:"title"`
	DirPath         string `json:"dirPath"`
	EntryJSON       string `json:"entryJson"`
	UpdatedAt       string `json:"updatedAt"`
	OpenAnnotations int    `json:"openAnnotations"`
	// ChosenBoard es la última pantalla entregada (estilo gentle_design `chosen`).
	ChosenBoard string `json:"chosenBoard,omitempty"`
	// AssetKey es el segmento aleatorio de /canvas-assets/{key}/…; nunca se serializa en listados.
	AssetKey string `json:"-"`
}

// CanvasAnnotation representa un comentario visual (Pin, Caja o Marcador) dejado sobre
// una pantalla del lienzo con coordenadas normalizadas 0..1 y contexto DOM opcional.
type CanvasAnnotation struct {
	ID             string         `json:"id"`
	ProjectKey     string         `json:"projectKey"`
	CanvasID       string         `json:"canvasId"`
	PageID         string         `json:"pageId,omitempty"`
	BoardFile      string         `json:"boardFile"`
	PartID         string         `json:"partId,omitempty"`
	Kind           string         `json:"kind"`   // pin | box | highlight (forma)
	Intent         string         `json:"intent"` // directive | question | change | note
	Geometry       map[string]any `json:"geometry"`
	TargetSelector string         `json:"targetSelector,omitempty"`
	TargetText     string         `json:"targetText,omitempty"`
	Comment        string         `json:"comment"`
	Author         string         `json:"author"`
	Status         string         `json:"status"` // open | applied | resolved
	ResolutionNote string         `json:"resolutionNote,omitempty"`
	ResolvedAt     string         `json:"resolvedAt,omitempty"`
	ResolvedBy     string         `json:"resolvedBy,omitempty"`
	CreatedAt      string         `json:"createdAt"`
	UpdatedAt      string         `json:"updatedAt"`
}

// CanvasAnnotationFilter filtra el listado de anotaciones ("" o "all" = sin filtro).
type CanvasAnnotationFilter struct {
	Status    string
	BoardFile string
	Intent    string
}

// CanvasAnnotationPatch describe un cambio parcial; los campos vacíos no se tocan.
type CanvasAnnotationPatch struct {
	Status         string
	Comment        string
	Intent         string
	ResolutionNote string
	ResolvedBy     string
}

const (
	// CanvasResolutionNoteLimit es el máximo de la nota de resolución (una línea), como gentle_design.
	CanvasResolutionNoteLimit = 500
	// CanvasResolveBatchLimit es el máximo de ids por resolución en lote.
	CanvasResolveBatchLimit = 500
	canvasCommentLimit      = 2000
	canvasResolvedByLimit   = 80
)

var (
	validAnnotationKinds    = map[string]bool{"pin": true, "box": true, "highlight": true}
	validAnnotationStatuses = map[string]bool{"open": true, "applied": true, "resolved": true}
	validAnnotationIntents  = map[string]bool{"directive": true, "question": true, "change": true, "note": true}
	canvasPartIDRe          = regexp.MustCompile(`^[a-z0-9]{1,32}$`)
)

const designCanvasCols = `d.project_key, d.canvas_id, d.title, d.dir_path, d.entry_json, d.updated_at,
	       (SELECT COUNT(*) FROM canvas_annotations a
	         WHERE a.project_key = d.project_key AND a.canvas_id = d.canvas_id AND a.status = 'open'),
	       d.chosen_board, d.asset_key`

const canvasAnnotationCols = `id, project_key, canvas_id, page_id, board_file, kind, geometry_json,
	target_selector, target_text, comment, author, status, resolution_note, created_at, updated_at,
	intent, part_id, resolved_at, resolved_by`

type rowScanner interface {
	Scan(dest ...any) error
}

func scanDesignCanvas(r rowScanner) (DesignCanvas, error) {
	var c DesignCanvas
	err := r.Scan(&c.ProjectKey, &c.CanvasID, &c.Title, &c.DirPath, &c.EntryJSON, &c.UpdatedAt, &c.OpenAnnotations, &c.ChosenBoard, &c.AssetKey)
	return c, err
}

func scanCanvasAnnotation(r rowScanner) (CanvasAnnotation, error) {
	var a CanvasAnnotation
	var geom string
	err := r.Scan(&a.ID, &a.ProjectKey, &a.CanvasID, &a.PageID, &a.BoardFile, &a.Kind, &geom,
		&a.TargetSelector, &a.TargetText, &a.Comment, &a.Author, &a.Status, &a.ResolutionNote, &a.CreatedAt, &a.UpdatedAt,
		&a.Intent, &a.PartID, &a.ResolvedAt, &a.ResolvedBy)
	if err == nil {
		a.Geometry = parseGeometryMap(geom)
	}
	return a, err
}

func sanitizeCanvasID(raw string) string {
	return ProjectKey(raw)
}

func randomHexID(prefix string) string {
	var b [6]byte
	_, _ = rand.Read(b[:])
	return prefix + hex.EncodeToString(b[:])
}

func randomAssetKey() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	return hex.EncodeToString(b[:])
}

// normalizeOneLineNote convierte la nota de resolución en una sola línea (como normalizeNote de
// gentle_design): cada salto de línea, con los espacios a su alrededor, se vuelve un espacio.
func normalizeOneLineNote(raw string) string {
	lines := strings.FieldsFunc(raw, func(r rune) bool {
		return r == '\r' || r == '\n' || r == '\u2028' || r == '\u2029'
	})
	parts := make([]string, 0, len(lines))
	for _, l := range lines {
		if t := strings.TrimSpace(l); t != "" {
			parts = append(parts, t)
		}
	}
	return strings.Join(parts, " ")
}

func normalizeIntent(raw string, allowEmpty bool) (string, error) {
	it := strings.ToLower(strings.TrimSpace(raw))
	if it == "" && allowEmpty {
		return "", nil
	}
	if it == "" {
		return "change", nil
	}
	if !validAnnotationIntents[it] {
		return "", fmt.Errorf("intent inválido %q (usa directive, question, change o note)", raw)
	}
	return it, nil
}

func normalizePartID(raw string) (string, error) {
	p := strings.TrimSpace(raw)
	if p == "" {
		return "", nil
	}
	if !canvasPartIDRe.MatchString(p) {
		return "", fmt.Errorf("part_id inválido %q (usa [a-z0-9]{1,32})", raw)
	}
	return p, nil
}

func checkResolutionNote(raw string) error {
	if utf16Len(raw) > CanvasResolutionNoteLimit {
		return fmt.Errorf("la nota de resolución excede %d caracteres", CanvasResolutionNoteLimit)
	}
	return nil
}

func normalizeResolvedBy(raw string) (string, error) {
	by := strings.TrimSpace(raw)
	if by == "" {
		by = "usuario"
	}
	if len([]rune(by)) > canvasResolvedByLimit || strings.ContainsAny(by, "\r\n") {
		return "", fmt.Errorf("resolvedBy inválido (una línea, máximo %d caracteres)", canvasResolvedByLimit)
	}
	return by, nil
}

func normalizeGeometryMap(in map[string]any) (map[string]any, string, error) {
	if len(in) == 0 {
		return map[string]any{}, "{}", nil
	}
	raw, err := json.Marshal(in)
	if err != nil || len(raw) > 64*1024 {
		return nil, "", errors.New("geometry JSON inválido o demasiado grande")
	}
	out := map[string]any{}
	if err := json.Unmarshal(raw, &out); err != nil || out == nil {
		return nil, "", errors.New("geometry JSON inválido o demasiado grande")
	}
	return out, string(raw), nil
}

func parseGeometryMap(raw string) map[string]any {
	out := map[string]any{}
	if strings.TrimSpace(raw) == "" {
		return out
	}
	if err := json.Unmarshal([]byte(raw), &out); err != nil || out == nil {
		return map[string]any{}
	}
	return out
}

// UpsertDesignCanvas registra o actualiza un lienzo local opt-in validando que dir_path
// exista y contenga entry_json dentro del propio directorio.
func (s *Store) UpsertDesignCanvas(ctx context.Context, project, canvasID, title, dirPath, entryJSON string) (*DesignCanvas, error) {
	pKey := s.resolveProjectKey(ctx, ProjectKey(project))
	if pKey == "" {
		return nil, errors.New("falta project válido")
	}
	cID := sanitizeCanvasID(canvasID)
	if cID == "" {
		cID = "default"
	}
	t := strings.TrimSpace(title)
	if t == "" {
		t = cID
	}
	rawDir := strings.TrimSpace(dirPath)
	if rawDir == "" {
		return nil, errors.New("falta dir_path del lienzo")
	}
	absDir, err := filepath.Abs(rawDir)
	if err != nil {
		return nil, fmt.Errorf("dir_path inválido: %w", err)
	}
	absDir = filepath.Clean(absDir)
	fi, err := os.Stat(absDir)
	if err != nil || !fi.IsDir() {
		return nil, fmt.Errorf("dir_path no existe o no es un directorio: %s", absDir)
	}

	entry := strings.TrimSpace(strings.ReplaceAll(entryJSON, `\`, "/"))
	if entry == "" {
		// Detecta automáticamente project/canvas.json o canvas.json en la raíz.
		if _, err := os.Stat(filepath.Join(absDir, "project", "canvas.json")); err == nil {
			entry = "project/canvas.json"
		} else {
			entry = "canvas.json"
		}
	}
	if strings.HasPrefix(entry, "/") || strings.Contains(entry, "..") || strings.Contains(entry, ":") {
		return nil, fmt.Errorf("entry_json inválido: %q", entryJSON)
	}
	realDir, err := filepath.EvalSymlinks(absDir)
	if err != nil {
		return nil, fmt.Errorf("resolviendo dir_path: %w", err)
	}
	entryAbs := filepath.Join(realDir, filepath.FromSlash(entry))
	realEntry, err := filepath.EvalSymlinks(entryAbs)
	if err != nil {
		return nil, fmt.Errorf("no se encontró manifiesto %s dentro de %s", entry, absDir)
	}
	relCheck, err := filepath.Rel(realDir, realEntry)
	if err != nil || relCheck == ".." || strings.HasPrefix(relCheck, ".."+string(filepath.Separator)) || filepath.IsAbs(relCheck) {
		return nil, errors.New("entry_json escapa del directorio del lienzo")
	}

	now := time.Now().UTC().Format(time.RFC3339)
	s.mu.Lock()
	defer s.mu.Unlock()
	// asset_key se genera solo al insertar: re-registrar un lienzo conserva sus URLs de assets.
	if _, err := s.db.ExecContext(ctx, `
		INSERT INTO design_canvases (project_key, canvas_id, title, dir_path, entry_json, updated_at, asset_key)
		VALUES (?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(project_key, canvas_id) DO UPDATE SET
			title = excluded.title,
			dir_path = excluded.dir_path,
			entry_json = excluded.entry_json,
			updated_at = excluded.updated_at,
			asset_key = CASE WHEN design_canvases.asset_key = '' THEN excluded.asset_key ELSE design_canvases.asset_key END`,
		pKey, cID, t, absDir, entry, now, randomAssetKey()); err != nil {
		return nil, fmt.Errorf("guardando lienzo: %w", err)
	}
	return &DesignCanvas{
		ProjectKey: pKey,
		CanvasID:   cID,
		Title:      t,
		DirPath:    absDir,
		EntryJSON:  entry,
		UpdatedAt:  now,
	}, nil
}

// GetDesignCanvas obtiene un lienzo por proyecto y canvas_id. Si el proyecto es un sub-equipo
// sin lienzo propio, busca en su workspace padre para permitir compartir el lienzo.
func (s *Store) GetDesignCanvas(ctx context.Context, project, canvasID string) (*DesignCanvas, error) {
	pKey := s.resolveProjectKey(ctx, ProjectKey(project))
	cID := sanitizeCanvasID(canvasID)
	if pKey == "" || cID == "" {
		return nil, sql.ErrNoRows
	}
	keys := []string{pKey}
	if parent := s.ParentWorkspaceOf(ctx, pKey); parent != "" && parent != pKey {
		keys = append(keys, parent)
	}
	for _, k := range keys {
		c, err := scanDesignCanvas(s.db.QueryRowContext(ctx, `
			SELECT `+designCanvasCols+`
			FROM design_canvases d
			WHERE d.project_key = ? AND d.canvas_id = ?`, k, cID))
		if err == nil {
			s.ensureCanvasAssetKey(ctx, &c)
			return &c, nil
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return nil, err
		}
	}
	return nil, sql.ErrNoRows
}

// ensureCanvasAssetKey asigna una clave de assets a un lienzo que no la tiene (registrado por un
// binario anterior a v1.4.0 después de migrar) para que use la ruta /canvas-assets/{clave}/.
// El UPDATE condicionado es idempotente frente a carreras: gana la primera clave escrita y se relee.
// Best-effort: si falla, el lienzo sigue sirviéndose por la ruta legacy.
func (s *Store) ensureCanvasAssetKey(ctx context.Context, c *DesignCanvas) {
	if c.AssetKey != "" {
		return
	}
	if _, err := s.db.ExecContext(ctx, `UPDATE design_canvases SET asset_key = ? WHERE project_key = ? AND canvas_id = ? AND asset_key = ''`,
		randomAssetKey(), c.ProjectKey, c.CanvasID); err != nil {
		return
	}
	var key string
	if err := s.db.QueryRowContext(ctx, `SELECT asset_key FROM design_canvases WHERE project_key = ? AND canvas_id = ?`,
		c.ProjectKey, c.CanvasID).Scan(&key); err == nil {
		c.AssetKey = key
	}
}

// backfillCanvasAssetKeys rellena en cada Open las claves vacías (mismo UPDATE que la migración 9).
func (s *Store) backfillCanvasAssetKeys() {
	_, _ = s.db.Exec(`UPDATE design_canvases SET asset_key = lower(hex(randomblob(16))) WHERE asset_key = ''`)
}

// GetDesignCanvasByAssetKey resuelve el lienzo dueño de una clave de assets (/canvas-assets/{key}/…).
func (s *Store) GetDesignCanvasByAssetKey(ctx context.Context, key string) (*DesignCanvas, error) {
	k := strings.ToLower(strings.TrimSpace(key))
	if len(k) != 32 {
		return nil, sql.ErrNoRows
	}
	if _, err := hex.DecodeString(k); err != nil {
		return nil, sql.ErrNoRows
	}
	c, err := scanDesignCanvas(s.db.QueryRowContext(ctx, `
		SELECT `+designCanvasCols+`
		FROM design_canvases d
		WHERE d.asset_key = ?`, k))
	if err != nil {
		return nil, err
	}
	return &c, nil
}

// ListDesignCanvases lista los lienzos registrados (todos si project == "", o los del proyecto + su padre).
func (s *Store) ListDesignCanvases(ctx context.Context, project string) ([]DesignCanvas, error) {
	var (
		rows *sql.Rows
		err  error
	)
	if strings.TrimSpace(project) == "" {
		rows, err = s.db.QueryContext(ctx, `
			SELECT `+designCanvasCols+`
			FROM design_canvases d
			ORDER BY d.updated_at DESC, d.project_key, d.canvas_id`)
	} else {
		pKey := s.resolveProjectKey(ctx, ProjectKey(project))
		parent := s.ParentWorkspaceOf(ctx, pKey)
		if parent != "" && parent != pKey {
			rows, err = s.db.QueryContext(ctx, `
				SELECT `+designCanvasCols+`
				FROM design_canvases d
				WHERE d.project_key IN (?, ?)
				ORDER BY d.updated_at DESC, d.canvas_id`, pKey, parent)
		} else {
			rows, err = s.db.QueryContext(ctx, `
				SELECT `+designCanvasCols+`
				FROM design_canvases d
				WHERE d.project_key = ?
				ORDER BY d.updated_at DESC, d.canvas_id`, pKey)
		}
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []DesignCanvas{}
	for rows.Next() {
		c, err := scanDesignCanvas(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// CreateCanvasAnnotation guarda una nueva anotación visual sobre un board del lienzo.
func (s *Store) CreateCanvasAnnotation(ctx context.Context, ann CanvasAnnotation) (*CanvasAnnotation, error) {
	c, err := s.GetDesignCanvas(ctx, ann.ProjectKey, ann.CanvasID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, fmt.Errorf("lienzo no encontrado (%s/%s)", ann.ProjectKey, ann.CanvasID)
		}
		return nil, err
	}
	kind := strings.ToLower(strings.TrimSpace(ann.Kind))
	if !validAnnotationKinds[kind] {
		return nil, fmt.Errorf("tipo de anotación inválido %q (usa pin, box o highlight)", ann.Kind)
	}
	intent, err := normalizeIntent(ann.Intent, false)
	if err != nil {
		return nil, err
	}
	partID, err := normalizePartID(ann.PartID)
	if err != nil {
		return nil, err
	}
	boardFile := strings.TrimSpace(ann.BoardFile)
	if boardFile == "" || strings.Contains(boardFile, "..") {
		return nil, errors.New("falta boardFile válido")
	}
	comment := strings.TrimSpace(ann.Comment)
	if comment == "" {
		return nil, errors.New("el comentario no puede estar vacío")
	}
	if len([]rune(comment)) > canvasCommentLimit {
		return nil, errors.New("el comentario excede 2000 caracteres")
	}
	geomMap, geomStr, err := normalizeGeometryMap(ann.Geometry)
	if err != nil {
		return nil, err
	}
	author := strings.TrimSpace(ann.Author)
	if author == "" {
		author = "usuario"
	}

	now := time.Now().UTC().Format(time.RFC3339)
	id := randomHexID("ann_")
	out := CanvasAnnotation{
		ID:             id,
		ProjectKey:     c.ProjectKey,
		CanvasID:       c.CanvasID,
		PageID:         strings.TrimSpace(ann.PageID),
		BoardFile:      boardFile,
		PartID:         partID,
		Kind:           kind,
		Intent:         intent,
		Geometry:       geomMap,
		TargetSelector: strings.TrimSpace(ann.TargetSelector),
		TargetText:     strings.TrimSpace(ann.TargetText),
		Comment:        comment,
		Author:         author,
		Status:         "open",
		CreatedAt:      now,
		UpdatedAt:      now,
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	if _, err := s.db.ExecContext(ctx, `
		INSERT INTO canvas_annotations
			(id, project_key, canvas_id, page_id, board_file, kind, geometry_json,
			 target_selector, target_text, comment, author, status, resolution_note, created_at, updated_at,
			 intent, part_id, resolved_at, resolved_by)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, '', ?, ?, ?, ?, '', '')`,
		out.ID, out.ProjectKey, out.CanvasID, out.PageID, out.BoardFile, out.Kind, geomStr,
		out.TargetSelector, out.TargetText, out.Comment, out.Author, out.Status, out.CreatedAt, out.UpdatedAt,
		out.Intent, out.PartID); err != nil {
		return nil, fmt.Errorf("guardando anotación: %w", err)
	}
	return &out, nil
}

// ListCanvasAnnotations devuelve las anotaciones de un lienzo filtradas opcionalmente por estado y pantalla.
func (s *Store) ListCanvasAnnotations(ctx context.Context, project, canvasID, status, boardFile string) ([]CanvasAnnotation, error) {
	return s.ListCanvasAnnotationsFiltered(ctx, project, canvasID, CanvasAnnotationFilter{Status: status, BoardFile: boardFile})
}

// ListCanvasAnnotationsFiltered devuelve las anotaciones de un lienzo filtradas por estado, pantalla e intención.
func (s *Store) ListCanvasAnnotationsFiltered(ctx context.Context, project, canvasID string, f CanvasAnnotationFilter) ([]CanvasAnnotation, error) {
	intent := strings.ToLower(strings.TrimSpace(f.Intent))
	if intent == "all" {
		intent = ""
	}
	if intent != "" && !validAnnotationIntents[intent] {
		return nil, fmt.Errorf("intent inválido %q (usa directive, question, change, note o all)", f.Intent)
	}
	pKey := s.resolveProjectKey(ctx, ProjectKey(project))
	if pKey == "" {
		return []CanvasAnnotation{}, nil
	}
	cID := sanitizeCanvasID(canvasID)
	if cID != "" {
		if c, err := s.GetDesignCanvas(ctx, pKey, cID); err == nil {
			pKey = c.ProjectKey
			cID = c.CanvasID
		}
	} else if parent := s.ParentWorkspaceOf(ctx, pKey); parent != "" {
		// Si piden feedback para un sub-equipo sin especificar canvasId, incluir los del padre si el sub-equipo no tiene lienzos propios.
		var own int
		_ = s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM design_canvases WHERE project_key = ?`, pKey).Scan(&own)
		if own == 0 {
			pKey = parent
		}
	}

	var conds []string
	var args []any
	conds = append(conds, "project_key = ?")
	args = append(args, pKey)
	if cID != "" {
		conds = append(conds, "canvas_id = ?")
		args = append(args, cID)
	}
	stFilter := strings.ToLower(strings.TrimSpace(f.Status))
	if stFilter != "" && stFilter != "all" {
		conds = append(conds, "status = ?")
		args = append(args, stFilter)
	}
	if bf := strings.TrimSpace(f.BoardFile); bf != "" {
		conds = append(conds, "board_file = ?")
		args = append(args, bf)
	}
	if intent != "" {
		conds = append(conds, "intent = ?")
		args = append(args, intent)
	}

	q := `SELECT ` + canvasAnnotationCols + `
	      FROM canvas_annotations
	      WHERE ` + strings.Join(conds, " AND ") + `
	      ORDER BY CASE status WHEN 'open' THEN 0 WHEN 'applied' THEN 1 ELSE 2 END, created_at ASC`

	rows, err := s.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []CanvasAnnotation{}
	for rows.Next() {
		a, err := scanCanvasAnnotation(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// UpdateCanvasAnnotation actualiza el estado, comentario o nota de resolución de una anotación
// (atajo compatible de PatchCanvasAnnotation).
func (s *Store) UpdateCanvasAnnotation(ctx context.Context, project, canvasID, annID, status, comment, resolutionNote string) (*CanvasAnnotation, error) {
	return s.PatchCanvasAnnotation(ctx, project, canvasID, annID, CanvasAnnotationPatch{
		Status:         status,
		Comment:        comment,
		ResolutionNote: resolutionNote,
	})
}

// applyResolution aplica un cambio de estado con la semántica de gentle_design: la nota (una
// línea, ≤500) solo acompaña a applied/resolved, reabrir borra nota y resolvedAt/By, y
// resolvedAt/By se registran al entrar en un estado no abierto distinto del actual.
func applyResolution(a *CanvasAnnotation, status, note, by, now string) {
	if status != "" && status != a.Status {
		a.Status = status
		if status == "open" {
			a.ResolvedAt, a.ResolvedBy = "", ""
		} else {
			a.ResolvedAt, a.ResolvedBy = now, by
		}
	}
	if a.Status == "open" {
		a.ResolutionNote = ""
		a.ResolvedAt, a.ResolvedBy = "", ""
		return
	}
	if note != "" {
		a.ResolutionNote = note
	}
}

func validateResolution(status, rawNote string) (string, string, error) {
	st := strings.ToLower(strings.TrimSpace(status))
	if st != "" && !validAnnotationStatuses[st] {
		return "", "", fmt.Errorf("estado inválido %q (usa open, applied o resolved)", status)
	}
	if err := checkResolutionNote(rawNote); err != nil {
		return "", "", err
	}
	return st, normalizeOneLineNote(rawNote), nil
}

func (s *Store) getCanvasAnnotationLocked(ctx context.Context, q interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}, c *DesignCanvas, id string) (CanvasAnnotation, error) {
	return scanCanvasAnnotation(q.QueryRowContext(ctx, `
		SELECT `+canvasAnnotationCols+`
		FROM canvas_annotations
		WHERE id = ? AND project_key = ? AND canvas_id = ?`, id, c.ProjectKey, c.CanvasID))
}

type canvasExecer interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
}

func writeCanvasAnnotation(ctx context.Context, q canvasExecer, a *CanvasAnnotation) error {
	_, err := q.ExecContext(ctx, `
		UPDATE canvas_annotations
		SET status = ?, comment = ?, intent = ?, resolution_note = ?, resolved_at = ?, resolved_by = ?, updated_at = ?
		WHERE id = ? AND project_key = ? AND canvas_id = ?`,
		a.Status, a.Comment, a.Intent, a.ResolutionNote, a.ResolvedAt, a.ResolvedBy, a.UpdatedAt,
		a.ID, a.ProjectKey, a.CanvasID)
	return err
}

// PatchCanvasAnnotation cambia estado, texto, intención o nota de resolución de una anotación.
// El texto y la intención quedan bloqueados mientras la anotación no esté abierta (reabrir primero).
func (s *Store) PatchCanvasAnnotation(ctx context.Context, project, canvasID, annID string, p CanvasAnnotationPatch) (*CanvasAnnotation, error) {
	c, err := s.GetDesignCanvas(ctx, project, canvasID)
	if err != nil {
		return nil, err
	}
	id := strings.TrimSpace(annID)
	if id == "" {
		return nil, errors.New("falta id de anotación")
	}
	status, note, err := validateResolution(p.Status, p.ResolutionNote)
	if err != nil {
		return nil, err
	}
	intent, err := normalizeIntent(p.Intent, true)
	if err != nil {
		return nil, err
	}
	comment := strings.TrimSpace(p.Comment)
	if len([]rune(comment)) > canvasCommentLimit {
		return nil, errors.New("el comentario excede 2000 caracteres")
	}
	by, err := normalizeResolvedBy(p.ResolvedBy)
	if err != nil {
		return nil, err
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	a, err := s.getCanvasAnnotationLocked(ctx, s.db, c, id)
	if err != nil {
		return nil, err
	}
	finalStatus := a.Status
	if status != "" {
		finalStatus = status
	}
	if note != "" && finalStatus == "open" {
		return nil, errors.New("la nota de resolución solo acompaña a applied o resolved")
	}
	if (comment != "" && comment != a.Comment) || (intent != "" && intent != a.Intent) {
		if a.Status != "open" && finalStatus != "open" {
			return nil, fmt.Errorf("la anotación %s ya está %s: su texto e intención no pueden cambiar; reábrela primero", a.ID, a.Status)
		}
		if comment != "" {
			a.Comment = comment
		}
		if intent != "" {
			a.Intent = intent
		}
	}
	now := time.Now().UTC().Format(time.RFC3339)
	applyResolution(&a, status, note, by, now)
	a.UpdatedAt = now
	if err := writeCanvasAnnotation(ctx, s.db, &a); err != nil {
		return nil, err
	}
	return &a, nil
}

// ResolveCanvasAnnotations cambia en lote (≤500 ids, una transacción) el estado de varias
// anotaciones con una nota opcional de una línea (≤500). Devuelve las actualizadas y los ids
// desconocidos, como gentle_design_comments resolve.
func (s *Store) ResolveCanvasAnnotations(ctx context.Context, project, canvasID string, ids []string, status, rawNote, resolvedBy string) ([]CanvasAnnotation, []string, error) {
	st, note, err := validateResolution(status, rawNote)
	if err != nil {
		return nil, nil, err
	}
	if st == "" {
		st = "applied"
	}
	if note != "" && st == "open" {
		return nil, nil, errors.New("la nota de resolución solo acompaña a applied o resolved")
	}
	if len(ids) == 0 {
		return nil, nil, errors.New("faltan ids de anotaciones")
	}
	if len(ids) > CanvasResolveBatchLimit {
		return nil, nil, fmt.Errorf("máximo %d ids por lote", CanvasResolveBatchLimit)
	}
	by, err := normalizeResolvedBy(resolvedBy)
	if err != nil {
		return nil, nil, err
	}
	c, err := s.GetDesignCanvas(ctx, project, canvasID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil, fmt.Errorf("lienzo no encontrado (%s/%s): %w", project, canvasID, sql.ErrNoRows)
		}
		return nil, nil, err
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, nil, err
	}
	defer func() { _ = tx.Rollback() }()
	now := time.Now().UTC().Format(time.RFC3339)
	seen := map[string]bool{}
	updated := []CanvasAnnotation{}
	unknown := []string{}
	for _, raw := range ids {
		id := strings.TrimSpace(raw)
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		a, err := s.getCanvasAnnotationLocked(ctx, tx, c, id)
		if errors.Is(err, sql.ErrNoRows) {
			unknown = append(unknown, id)
			continue
		}
		if err != nil {
			return nil, nil, err
		}
		applyResolution(&a, st, note, by, now)
		a.UpdatedAt = now
		if err := writeCanvasAnnotation(ctx, tx, &a); err != nil {
			return nil, nil, err
		}
		updated = append(updated, a)
	}
	if err := tx.Commit(); err != nil {
		return nil, nil, err
	}
	return updated, unknown, nil
}

// DeleteCanvasAnnotation elimina una anotación del lienzo.
func (s *Store) DeleteCanvasAnnotation(ctx context.Context, project, canvasID, annID string) (bool, error) {
	c, err := s.GetDesignCanvas(ctx, project, canvasID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return false, nil
		}
		return false, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	res, err := s.db.ExecContext(ctx, `
		DELETE FROM canvas_annotations WHERE id = ? AND project_key = ? AND canvas_id = ?`,
		strings.TrimSpace(annID), c.ProjectKey, c.CanvasID)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
}
