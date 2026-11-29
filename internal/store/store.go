package store

import (
	"context"
	"crypto/sha1"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"unicode"

	"dioptra/internal/contract"

	_ "modernc.org/sqlite"
)

var nonSlugRe = regexp.MustCompile(`[^a-z0-9-]+`)

// Store administra los archivos .md fuente de verdad y el índice SQLite puro.
type Store struct {
	baseDir string
	db      *sql.DB
	hasFTS  bool
	mu      sync.Mutex
	disk    diskState
}

// DefaultReportsDir devuelve ~/.dioptra/reports expandido de forma segura.
func DefaultReportsDir() string {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return filepath.Join(".", ".dioptra", "reports")
	}
	return filepath.Join(home, ".dioptra", "reports")
}

// Open inicializa el directorio raíz de reportes .md y el índice SQLite (modernc.org/sqlite).
func Open(baseDir string) (*Store, error) {
	if strings.TrimSpace(baseDir) == "" {
		baseDir = DefaultReportsDir()
	}
	absBase, err := filepath.Abs(baseDir)
	if err != nil {
		return nil, err
	}
	indexDir := filepath.Join(absBase, ".index")
	cacheDir := filepath.Join(absBase, ".cache")
	for _, d := range []string{absBase, indexDir, cacheDir} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			return nil, fmt.Errorf("creando directorio %s: %w", d, err)
		}
	}

	dbPath := filepath.Join(indexDir, "dioptra.db")
	dsn := "file:" + filepath.ToSlash(dbPath) + "?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_pragma=synchronous(NORMAL)&_pragma=temp_store(MEMORY)&_pragma=cache_size(-16000)"
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("abriendo SQLite: %w", err)
	}
	db.SetMaxOpenConns(1)

	s := &Store{
		baseDir: absBase,
		db:      db,
	}
	prevVer, _ := s.SchemaVersion()
	if err := s.initSchema(); err != nil {
		_ = db.Close()
		return nil, err
	}
	if prevVer < 8 {
		s.rescueOversizeDegradedCanvases(context.Background())
	}
	return s, nil
}

// BaseDir devuelve la ruta absoluta donde residen los .md fuente de verdad.
func (s *Store) BaseDir() string {
	return s.baseDir
}

// Close cierra la conexión SQLite limpia y ordenadamente.
func (s *Store) Close() error {
	if s.db != nil {
		return s.db.Close()
	}
	return nil
}

func makeDocID(relSlash string) string {
	sum := sha1.Sum([]byte(relSlash))
	return "r_" + hex.EncodeToString(sum[:6])
}

func inferFirstHeading(md string) string {
	for _, line := range strings.Split(strings.ReplaceAll(md, "\r\n", "\n"), "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "# ") {
			return strings.TrimSpace(strings.TrimPrefix(trimmed, "# "))
		}
	}
	return ""
}

func slugify(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(strings.TrimSpace(s)) {
		switch r {
		case 'á', 'à', 'ä', 'â':
			b.WriteByte('a')
		case 'é', 'è', 'ë', 'ê':
			b.WriteByte('e')
		case 'í', 'ì', 'ï', 'î':
			b.WriteByte('i')
		case 'ó', 'ò', 'ö', 'ô':
			b.WriteByte('o')
		case 'ú', 'ù', 'ü', 'û':
			b.WriteByte('u')
		case 'ñ':
			b.WriteByte('n')
		default:
			if unicode.IsLetter(r) || unicode.IsDigit(r) {
				b.WriteRune(r)
			} else {
				b.WriteByte('-')
			}
		}
	}
	res := strings.Trim(nonSlugRe.ReplaceAllString(b.String(), "-"), "-")
	if res == "" {
		return "reporte"
	}
	if len(res) > 64 {
		res = strings.Trim(res[:64], "-")
	}
	return res
}

func writeFileAtomic(targetPath string, data []byte) error {
	tmpPath := targetPath + ".tmp"
	if err := os.WriteFile(tmpPath, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmpPath, targetPath)
}

// rescueOversizeDegradedCanvases restaura automáticamente cualquier bloque free-canvas
// que en versiones previas fue degradado a t="code" por el antiguo tope de 1 MiB / 200 KB,
// siempre que su HTML esté íntegro y dentro del nuevo límite MaxCanvasHTMLBytes (8 MiB).
func (s *Store) rescueOversizeDegradedCanvases(ctx context.Context) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, envelope_json
		FROM reports
		WHERE warnings_count > 0 AND envelope_json LIKE '%excede el límite de%'
	`)
	if err != nil {
		return
	}
	type candidate struct {
		id      string
		envJSON string
	}
	var list []candidate
	for rows.Next() {
		var c candidate
		if scanErr := rows.Scan(&c.id, &c.envJSON); scanErr == nil {
			list = append(list, c)
		}
	}
	_ = rows.Close()

	for _, item := range list {
		var env contract.Envelope
		if err := json.Unmarshal([]byte(item.envJSON), &env); err != nil {
			continue
		}
		rescued := make(map[string]string)
		seq := 10
		var walk func(blocks []map[string]any)
		walk = func(blocks []map[string]any) {
			for _, b := range blocks {
				if t, _ := b["t"].(string); t == "code" {
					if deg, ok := b["degraded"].(map[string]any); ok {
						from, _ := deg["from"].(string)
						reason := fmt.Sprint(deg["reason"])
						rawHTML, _ := b["src"].(string)
						if from == "canvas" &&
							strings.Contains(reason, "excede el límite de") &&
							rawHTML != "" &&
							len(rawHTML) <= contract.MaxCanvasHTMLBytes &&
							!strings.HasPrefix(rawHTML, "<!-- Canvas omitido") {
							seq++
							blockID := fmt.Sprintf("b_%d", seq)
							rescued[blockID] = rawHTML
							for k := range b {
								delete(b, k)
							}
							b["t"] = "canvas"
							b["h"] = 680
							b["src"] = fmt.Sprintf("/canvas/%s/%s", item.id, blockID)
						}
					}
				}
				if subMaps, ok := b["blocks"].([]map[string]any); ok {
					walk(subMaps)
				} else if subAny, ok := b["blocks"].([]any); ok {
					var conv []map[string]any
					for _, x := range subAny {
						if m, ok := x.(map[string]any); ok {
							conv = append(conv, m)
						}
					}
					walk(conv)
				}
			}
		}
		walk(env.Report.Blocks)
		if len(rescued) == 0 {
			continue
		}

		var keptWarnings []contract.Warning
		for _, w := range env.Warnings {
			if w.Action == "degraded" && strings.Contains(w.Reason, "canvas:") && strings.Contains(w.Reason, "excede el límite de") {
				continue
			}
			keptWarnings = append(keptWarnings, w)
		}
		env.Warnings = keptWarnings

		newEnvBytes, err := json.Marshal(&env)
		if err != nil {
			continue
		}

		tx, err := s.db.BeginTx(ctx, nil)
		if err != nil {
			continue
		}
		okTx := true
		for blockID, rawHTML := range rescued {
			if _, err := tx.ExecContext(ctx, `
				INSERT INTO canvas_blocks (doc_id, block_id, html) VALUES (?, ?, ?)
				ON CONFLICT(doc_id, block_id) DO UPDATE SET html = excluded.html
			`, item.id, blockID, rawHTML); err != nil {
				okTx = false
				break
			}
		}
		if okTx {
			if _, err := tx.ExecContext(ctx, `
				UPDATE reports SET envelope_json = ?, warnings_count = ? WHERE id = ?
			`, string(newEnvBytes), len(keptWarnings), item.id); err != nil {
				okTx = false
			}
		}
		if !okTx {
			_ = tx.Rollback()
			continue
		}
		if err := tx.Commit(); err == nil {
			cacheFile := filepath.Join(s.baseDir, ".cache", item.id+".json")
			_ = os.WriteFile(cacheFile, newEnvBytes, 0o644)
		}
	}
}
