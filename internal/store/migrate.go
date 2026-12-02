package store

import (
	"database/sql"
	"fmt"
	"strings"
	"time"
)

// dbExec lo satisfacen *sql.DB y *sql.Tx, para reutilizar la misma migración dentro de una transacción.
type dbExec interface {
	Exec(query string, args ...any) (sql.Result, error)
	Query(query string, args ...any) (*sql.Rows, error)
}

type schemaMigration struct {
	version int
	name    string
	up      func(tx *sql.Tx) error
}

// schemaMigrations es la lista ordenada y append-only de cambios de esquema.
// Reglas: nunca editar una entrada ya publicada, nunca DROP, cada `up` debe ser idempotente
// (las bases previas a user_version arrancan en 0 pero ya contienen las columnas de la v1).
var schemaMigrations = []schemaMigration{
	{1, "columnas de versionado, tool/model/project_key, índices y backfill", func(tx *sql.Tx) error {
		return ensureReportColumns(tx)
	}},
	{2, "tabla project_aliases (unificación de proyectos equivalentes)", func(tx *sql.Tx) error {
		_, err := tx.Exec(`
			CREATE TABLE IF NOT EXISTS project_aliases (
				alias_key     TEXT PRIMARY KEY,
				canonical_key TEXT NOT NULL,
				created_at    TEXT NOT NULL
			);
			CREATE INDEX IF NOT EXISTS idx_project_aliases_canonical ON project_aliases(canonical_key);`)
		return err
	}},
	{3, "columna reports.md_hash (hash puro del markdown para evitar falsos SyncDiskChanges)", func(tx *sql.Tx) error {
		return ensureReportColumn(tx, "md_hash", `ALTER TABLE reports ADD COLUMN md_hash TEXT NOT NULL DEFAULT ''`)
	}},
	{4, "tabla e2e_runs (Observador E2E: corridas como documento JSON)", func(tx *sql.Tx) error {
		_, err := tx.Exec(`
			CREATE TABLE IF NOT EXISTS e2e_runs (
				id         TEXT PRIMARY KEY,
				project    TEXT NOT NULL DEFAULT '',
				title      TEXT NOT NULL DEFAULT '',
				status     TEXT NOT NULL DEFAULT '',
				updated_at TEXT NOT NULL,
				doc        TEXT NOT NULL
			);
			CREATE INDEX IF NOT EXISTS idx_e2e_runs_updated ON e2e_runs(updated_at);`)
		return err
	}},
	{5, "tabla board_tasks (tablero de equipo Dev · Tester · PO)", func(tx *sql.Tx) error {
		_, err := tx.Exec(`
			CREATE TABLE IF NOT EXISTS board_tasks (
				project_key TEXT NOT NULL,
				id          TEXT NOT NULL,
				status      TEXT NOT NULL DEFAULT '',
				updated_at  TEXT NOT NULL,
				doc         TEXT NOT NULL,
				PRIMARY KEY (project_key, id)
			);`)
		return err
	}},
	{6, "tablas workspace_groups y workspace_audit_ignores (jerarquía de workspaces y sync)", func(tx *sql.Tx) error {
		_, err := tx.Exec(`
			CREATE TABLE IF NOT EXISTS workspace_groups (
				project_key TEXT PRIMARY KEY,
				parent_key  TEXT NOT NULL,
				label       TEXT NOT NULL DEFAULT '',
				created_at  TEXT NOT NULL
			);
			CREATE INDEX IF NOT EXISTS idx_workspace_groups_parent ON workspace_groups(parent_key);
			CREATE TABLE IF NOT EXISTS workspace_audit_ignores (
				pair_key   TEXT PRIMARY KEY,
				created_at TEXT NOT NULL
			);`)
		return err
	}},
	{7, "tablas design_canvases y canvas_annotations (lienzos multipantalla opt-in y comentarios)", func(tx *sql.Tx) error {
		_, err := tx.Exec(`
			CREATE TABLE IF NOT EXISTS design_canvases (
				project_key TEXT NOT NULL,
				canvas_id   TEXT NOT NULL,
				title       TEXT NOT NULL,
				dir_path    TEXT NOT NULL,
				entry_json  TEXT NOT NULL DEFAULT 'project/canvas.json',
				updated_at  TEXT NOT NULL,
				PRIMARY KEY (project_key, canvas_id)
			);
			CREATE TABLE IF NOT EXISTS canvas_annotations (
				id              TEXT PRIMARY KEY,
				project_key     TEXT NOT NULL,
				canvas_id       TEXT NOT NULL,
				page_id         TEXT NOT NULL DEFAULT '',
				board_file      TEXT NOT NULL,
				kind            TEXT NOT NULL,
				geometry_json   TEXT NOT NULL,
				target_selector TEXT NOT NULL DEFAULT '',
				target_text     TEXT NOT NULL DEFAULT '',
				comment         TEXT NOT NULL,
				author          TEXT NOT NULL DEFAULT 'usuario',
				status          TEXT NOT NULL DEFAULT 'open',
				resolution_note TEXT NOT NULL DEFAULT '',
				created_at      TEXT NOT NULL,
				updated_at      TEXT NOT NULL
			);
			CREATE INDEX IF NOT EXISTS idx_canvas_ann_lookup
				ON canvas_annotations(project_key, canvas_id, status);`)
		return err
	}},
	{8, "índices cubrientes para disksync, proyectos y orden de actividad reciente", func(tx *sql.Tx) error {
		_, err := tx.Exec(`
			CREATE INDEX IF NOT EXISTS idx_reports_disksync
				ON reports(md_rel_path, id, title, project, md_hash);
			CREATE INDEX IF NOT EXISTS idx_reports_projects_cover
				ON reports(project_key, ts ASC, updated_at, project, tool, model);
			CREATE INDEX IF NOT EXISTS idx_reports_activity_sort
				ON reports(COALESCE(NULLIF(updated_at, ''), ts) DESC, ts DESC);`)
		return err
	}},
	{9, "lienzo estilo gentle_design: intent/resolución/partes en canvas_annotations, tabla canvas_handoffs, chosen_board y asset_key", func(tx *sql.Tx) error {
		cols := []struct{ table, col, ddl string }{
			{"canvas_annotations", "intent", `ALTER TABLE canvas_annotations ADD COLUMN intent TEXT NOT NULL DEFAULT 'change'`},
			{"canvas_annotations", "resolved_at", `ALTER TABLE canvas_annotations ADD COLUMN resolved_at TEXT NOT NULL DEFAULT ''`},
			{"canvas_annotations", "resolved_by", `ALTER TABLE canvas_annotations ADD COLUMN resolved_by TEXT NOT NULL DEFAULT ''`},
			{"canvas_annotations", "part_id", `ALTER TABLE canvas_annotations ADD COLUMN part_id TEXT NOT NULL DEFAULT ''`},
			{"design_canvases", "chosen_board", `ALTER TABLE design_canvases ADD COLUMN chosen_board TEXT NOT NULL DEFAULT ''`},
			{"design_canvases", "asset_key", `ALTER TABLE design_canvases ADD COLUMN asset_key TEXT NOT NULL DEFAULT ''`},
		}
		for _, c := range cols {
			if err := ensureTableColumn(tx, c.table, c.col, c.ddl); err != nil {
				return err
			}
		}
		// Backfill (solo UPDATE de valores vacíos): las anotaciones ya aplicadas/resueltas toman
		// su updated_at como resolved_at, y cada lienzo recibe una clave aleatoria para sus assets.
		_, err := tx.Exec(`
			UPDATE canvas_annotations SET resolved_at = updated_at
				WHERE status IN ('applied', 'resolved') AND resolved_at = '';
			UPDATE design_canvases SET asset_key = lower(hex(randomblob(16))) WHERE asset_key = '';
			CREATE UNIQUE INDEX IF NOT EXISTS idx_design_canvases_asset_key
				ON design_canvases(asset_key) WHERE asset_key <> '';
			CREATE TABLE IF NOT EXISTS canvas_handoffs (
				project_key    TEXT NOT NULL,
				canvas_id      TEXT NOT NULL,
				board_file     TEXT NOT NULL,
				part_id        TEXT NOT NULL DEFAULT '',
				status         TEXT NOT NULL,
				note           TEXT NOT NULL DEFAULT '',
				preview_url    TEXT NOT NULL DEFAULT '',
				sent_at        TEXT NOT NULL,
				started_at     TEXT,
				implemented_at TEXT,
				updated_at     TEXT NOT NULL,
				PRIMARY KEY (project_key, canvas_id, board_file, part_id)
			);`)
		return err
	}},
}

// ensureTableColumn agrega una columna solo si la tabla aún no la tiene (migraciones idempotentes).
func ensureTableColumn(q dbExec, table, colName, ddl string) error {
	rows, err := q.Query(`PRAGMA table_info(` + table + `)`)
	if err != nil {
		return fmt.Errorf("inspeccionando columnas de %s: %w", table, err)
	}
	want := strings.ToLower(colName)
	found := false
	for rows.Next() {
		var cid int
		var name, colType string
		var notNull, pk int
		var dflt sql.NullString
		if err := rows.Scan(&cid, &name, &colType, &notNull, &dflt, &pk); err == nil && strings.ToLower(name) == want {
			found = true
		}
	}
	err = rows.Err()
	_ = rows.Close()
	if err != nil {
		return fmt.Errorf("inspeccionando columnas de %s: %w", table, err)
	}
	if found {
		return nil
	}
	if _, err := q.Exec(ddl); err != nil {
		return fmt.Errorf("migrando columna %s.%s: %w", table, colName, err)
	}
	return nil
}

// LatestSchemaVersion es la versión de esquema que deja Open tras migrar.
func LatestSchemaVersion() int {
	return schemaMigrations[len(schemaMigrations)-1].version
}

// SchemaVersion lee PRAGMA user_version.
func (s *Store) SchemaVersion() (int, error) {
	var v int
	err := s.db.QueryRow(`PRAGMA user_version`).Scan(&v)
	return v, err
}

// migrate aplica en orden las migraciones pendientes, cada una en su propia transacción
// junto con el avance de user_version (todo o nada). Si otro proceso (serve o puente MCP)
// migra a la vez y esta conexión pierde la carrera, se relee la versión y se reintenta.
func (s *Store) migrate() error {
	var lastErr error
	for attempt := 0; attempt < 4; attempt++ {
		if attempt > 0 {
			time.Sleep(time.Duration(attempt) * 150 * time.Millisecond)
		}
		lastErr = s.migrateOnce()
		if lastErr == nil {
			return nil
		}
		msg := strings.ToLower(lastErr.Error())
		if !strings.Contains(msg, "locked") && !strings.Contains(msg, "busy") {
			return lastErr
		}
	}
	return lastErr
}

func (s *Store) migrateOnce() error {
	cur, err := s.SchemaVersion()
	if err != nil {
		return fmt.Errorf("leyendo user_version: %w", err)
	}
	for _, m := range schemaMigrations {
		if m.version <= cur {
			continue
		}
		tx, err := s.db.Begin()
		if err != nil {
			return fmt.Errorf("migración %d: iniciando transacción: %w", m.version, err)
		}
		if err := m.up(tx); err != nil {
			_ = tx.Rollback()
			return fmt.Errorf("migración %d (%s): %w", m.version, m.name, err)
		}
		if _, err := tx.Exec(fmt.Sprintf(`PRAGMA user_version = %d`, m.version)); err != nil {
			_ = tx.Rollback()
			return fmt.Errorf("migración %d: actualizando user_version: %w", m.version, err)
		}
		if err := tx.Commit(); err != nil {
			return fmt.Errorf("migración %d: commit: %w", m.version, err)
		}
		cur = m.version
	}
	return nil
}
