package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf16"
)

// CanvasHandoff es la entrega de una pantalla (o de una parte de ella) al agente, al estilo
// handoffs.json de gentle_design: sent → in_progress → implemented.
type CanvasHandoff struct {
	ProjectKey    string `json:"projectKey"`
	CanvasID      string `json:"canvasId"`
	BoardFile     string `json:"boardFile"`
	PartID        string `json:"partId,omitempty"`
	Status        string `json:"status"` // sent | in_progress | implemented
	Note          string `json:"note,omitempty"`
	PreviewURL    string `json:"previewUrl,omitempty"`
	SentAt        string `json:"sentAt"`
	StartedAt     string `json:"startedAt,omitempty"`
	ImplementedAt string `json:"implementedAt,omitempty"`
	UpdatedAt     string `json:"updatedAt"`
}

// CanvasHandoffInput es el cambio pedido; Note y PreviewURL quedan exactamente como se pasan
// (vacío = sin nota / sin preview), igual que setStatus de gentle_design.
type CanvasHandoffInput struct {
	BoardFile  string
	Status     string
	Note       string
	PreviewURL string
	PartID     string
}

const (
	// CanvasHandoffNoteLimit es el máximo de la nota de una entrega.
	CanvasHandoffNoteLimit = 1000
	// DesignPreviewURLLimit es el máximo de preview_url.
	DesignPreviewURLLimit = 2048
	canvasMaxHandoffs     = 256
	canvasBoardPathLimit  = 512
)

var validHandoffStatuses = map[string]bool{"sent": true, "in_progress": true, "implemented": true}

func utf16Len(s string) int {
	n := 0
	for _, r := range s {
		n += utf16.RuneLen(r)
	}
	return n
}

// isJSWhitespaceOrControl replica [\s\u0000-\u001f\u007f] de JavaScript.
func isJSWhitespaceOrControl(r rune) bool {
	return r <= 0x1f || r == 0x7f || r == 0xfeff || unicode.IsSpace(r)
}

// DesignPreviewURLProblem devuelve por qué value no puede ser un preview_url ("" si puede):
// una URL http(s) de la interfaz loopback (localhost, 127.0.0.1 o [::1], puerto 1–65535 si se indica),
// sin credenciales, espacios ni caracteres de control, de a lo sumo 2048 caracteres.
// Mismos mensajes y reglas que designPreviewUrlProblem de gentle_design.
func DesignPreviewURLProblem(value string) string {
	if value == "" {
		return "previewUrl must be a non-empty string"
	}
	if utf16Len(value) > DesignPreviewURLLimit {
		return fmt.Sprintf("previewUrl must have at most %d characters", DesignPreviewURLLimit)
	}
	if strings.IndexFunc(value, isJSWhitespaceOrControl) >= 0 {
		return "previewUrl must not contain whitespace or control characters"
	}
	u, err := url.Parse(value)
	if err != nil || u.Scheme == "" {
		return "previewUrl must be an absolute URL"
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return "previewUrl must use http or https"
	}
	if u.Opaque != "" || u.Host == "" {
		return "previewUrl must be an absolute URL"
	}
	if u.User != nil {
		return "previewUrl must not carry credentials"
	}
	if !isLoopbackPreviewHost(u.Hostname()) {
		return "previewUrl must point at localhost, 127.0.0.1 or [::1]"
	}
	if port := u.Port(); port != "" {
		if n, err := strconv.Atoi(port); err != nil || n < 1 || n > 65535 {
			return "previewUrl must use a port between 1 and 65535"
		}
	}
	if utf16Len(normalizePreviewURL(u)) > DesignPreviewURLLimit {
		return fmt.Sprintf("previewUrl must have at most %d characters", DesignPreviewURLLimit)
	}
	return ""
}

func isLoopbackPreviewHost(host string) bool {
	h := strings.ToLower(host)
	if h == "localhost" || h == "127.0.0.1" {
		return true
	}
	if strings.Contains(h, ":") {
		ip := net.ParseIP(h)
		return ip != nil && ip.To4() == nil && ip.Equal(net.IPv6loopback)
	}
	return false
}

// normalizePreviewURL devuelve la forma canónica (como URL.href): host en minúsculas y "/" como ruta mínima.
func normalizePreviewURL(u *url.URL) string {
	c := *u
	c.Host = strings.ToLower(c.Host)
	if h := c.Hostname(); strings.Contains(h, ":") {
		port := c.Port()
		c.Host = "[::1]"
		if port != "" {
			c.Host += ":" + port
		}
	}
	if c.Path == "" && c.RawPath == "" {
		c.Path = "/"
	}
	return c.String()
}

// isCanvasBoardPath acepta rutas relativas .html de segmentos simples (como isArtboardPath de gentle_design).
func isCanvasBoardPath(v string) bool {
	if v == "" || len(v) > canvasBoardPathLimit {
		return false
	}
	for _, part := range strings.Split(v, "/") {
		if part == "" || strings.HasPrefix(part, ".") || strings.ContainsAny(part, "\\\x00:") {
			return false
		}
		if strings.IndexFunc(part, func(r rune) bool { return r <= 0x1f || r == 0x7f }) >= 0 {
			return false
		}
	}
	return strings.HasSuffix(strings.ToLower(v), ".html")
}

func normalizeHandoffNote(raw string) string {
	return strings.TrimSpace(strings.ReplaceAll(strings.ReplaceAll(raw, "\r\n", "\n"), "\r", "\n"))
}

func scanCanvasHandoff(r rowScanner) (CanvasHandoff, error) {
	var h CanvasHandoff
	var started, implemented sql.NullString
	err := r.Scan(&h.ProjectKey, &h.CanvasID, &h.BoardFile, &h.PartID, &h.Status, &h.Note, &h.PreviewURL,
		&h.SentAt, &started, &implemented, &h.UpdatedAt)
	h.StartedAt = started.String
	h.ImplementedAt = implemented.String
	return h, err
}

const canvasHandoffCols = `project_key, canvas_id, board_file, part_id, status, note, preview_url,
	sent_at, started_at, implemented_at, updated_at`

func nullIfEmpty(s string) any {
	if s == "" {
		return nil
	}
	return s
}

// ListCanvasHandoffs devuelve las entregas de un lienzo ordenadas por pantalla y parte.
func (s *Store) ListCanvasHandoffs(ctx context.Context, project, canvasID string) ([]CanvasHandoff, error) {
	c, err := s.GetDesignCanvas(ctx, project, canvasID)
	if err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT `+canvasHandoffCols+`
		FROM canvas_handoffs
		WHERE project_key = ? AND canvas_id = ?
		ORDER BY board_file, part_id`, c.ProjectKey, c.CanvasID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []CanvasHandoff{}
	for rows.Next() {
		h, err := scanCanvasHandoff(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, h)
	}
	return out, rows.Err()
}

// SetCanvasHandoff registra el estado de entrega de una pantalla (o parte) con la semántica de
// gentle_design: `sent` reinicia la entrega y elige la pantalla; `in_progress` conserva el primer
// inicio si ya estaba en curso; `implemented` sella implementedAt; una pantalla sin entrega previa
// queda entregada ahora y elegida. Máximo 256 entregas por lienzo.
func (s *Store) SetCanvasHandoff(ctx context.Context, project, canvasID string, in CanvasHandoffInput) (*CanvasHandoff, error) {
	board := strings.TrimSpace(strings.ReplaceAll(in.BoardFile, `\`, "/"))
	if !isCanvasBoardPath(board) || strings.Contains(in.BoardFile, `\`) {
		return nil, errors.New("board_file debe ser una ruta .html relativa dentro del lienzo")
	}
	status := strings.ToLower(strings.TrimSpace(in.Status))
	if !validHandoffStatuses[status] {
		return nil, fmt.Errorf("estado de entrega inválido %q (usa sent, in_progress o implemented)", in.Status)
	}
	partID, err := normalizePartID(in.PartID)
	if err != nil {
		return nil, err
	}
	if utf16Len(in.Note) > CanvasHandoffNoteLimit {
		return nil, fmt.Errorf("la nota de entrega excede %d caracteres", CanvasHandoffNoteLimit)
	}
	note := normalizeHandoffNote(in.Note)
	preview := ""
	if in.PreviewURL != "" {
		if problem := DesignPreviewURLProblem(in.PreviewURL); problem != "" {
			return nil, errors.New(problem)
		}
		u, _ := url.Parse(in.PreviewURL)
		preview = normalizePreviewURL(u)
	}
	c, err := s.GetDesignCanvas(ctx, project, canvasID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, fmt.Errorf("lienzo no encontrado (%s/%s): %w", project, canvasID, sql.ErrNoRows)
		}
		return nil, err
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()

	cur, err := scanCanvasHandoff(tx.QueryRowContext(ctx, `
		SELECT `+canvasHandoffCols+`
		FROM canvas_handoffs
		WHERE project_key = ? AND canvas_id = ? AND board_file = ? AND part_id = ?`,
		c.ProjectKey, c.CanvasID, board, partID))
	exists := err == nil
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}
	if !exists {
		var n int
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM canvas_handoffs WHERE project_key = ? AND canvas_id = ?`,
			c.ProjectKey, c.CanvasID).Scan(&n); err != nil {
			return nil, err
		}
		if n >= canvasMaxHandoffs {
			return nil, fmt.Errorf("el lienzo %s/%s ya tiene %d entregas, el máximo", c.ProjectKey, c.CanvasID, canvasMaxHandoffs)
		}
	}

	stamp := time.Now().UTC().Format(time.RFC3339Nano)
	h := CanvasHandoff{
		ProjectKey: c.ProjectKey, CanvasID: c.CanvasID, BoardFile: board, PartID: partID,
		Status: status, Note: note, PreviewURL: preview, UpdatedAt: stamp,
	}
	switch {
	case status == "sent" || !exists:
		h.SentAt = stamp
		if status == "in_progress" {
			h.StartedAt = stamp
		}
		if status == "implemented" {
			h.ImplementedAt = stamp
		}
	default:
		h.SentAt = cur.SentAt
		h.StartedAt = cur.StartedAt
		if status == "in_progress" {
			if cur.Status != "in_progress" || cur.StartedAt == "" {
				h.StartedAt = stamp
			}
		} else {
			h.ImplementedAt = stamp
		}
	}

	if _, err := tx.ExecContext(ctx, `
		INSERT INTO canvas_handoffs (project_key, canvas_id, board_file, part_id, status, note, preview_url,
			sent_at, started_at, implemented_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(project_key, canvas_id, board_file, part_id) DO UPDATE SET
			status = excluded.status, note = excluded.note, preview_url = excluded.preview_url,
			sent_at = excluded.sent_at, started_at = excluded.started_at,
			implemented_at = excluded.implemented_at, updated_at = excluded.updated_at`,
		h.ProjectKey, h.CanvasID, h.BoardFile, h.PartID, h.Status, h.Note, h.PreviewURL,
		h.SentAt, nullIfEmpty(h.StartedAt), nullIfEmpty(h.ImplementedAt), h.UpdatedAt); err != nil {
		return nil, fmt.Errorf("guardando entrega: %w", err)
	}
	if status == "sent" || !exists {
		if _, err := tx.ExecContext(ctx, `UPDATE design_canvases SET chosen_board = ? WHERE project_key = ? AND canvas_id = ?`,
			board, c.ProjectKey, c.CanvasID); err != nil {
			return nil, err
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return &h, nil
}
