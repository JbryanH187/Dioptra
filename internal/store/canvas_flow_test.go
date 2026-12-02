package store

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// newCanvasFixture registra un lienzo opt-in "tsugi/tsugi-mvp" con una pantalla Hero.dc.html.
func newCanvasFixture(t *testing.T, st *Store) {
	t.Helper()
	canvasDir := t.TempDir()
	projDir := filepath.Join(canvasDir, "project")
	if err := os.MkdirAll(projDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(projDir, "canvas.json"), []byte(`{"title":"Tsugi","boards":{"Hero.dc.html":{}}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := st.UpsertDesignCanvas(context.Background(), "tsugi", "tsugi-mvp", "Tsugi MVP", canvasDir, ""); err != nil {
		t.Fatalf("UpsertDesignCanvas: %v", err)
	}
}

func newAnn(t *testing.T, st *Store, intent, comment string) *CanvasAnnotation {
	t.Helper()
	a, err := st.CreateCanvasAnnotation(context.Background(), CanvasAnnotation{
		ProjectKey: "tsugi", CanvasID: "tsugi-mvp", BoardFile: "Hero.dc.html",
		Kind: "pin", Geometry: map[string]any{"x": 0.5, "y": 0.5}, Comment: comment, Intent: intent,
	})
	if err != nil {
		t.Fatalf("CreateCanvasAnnotation(%q): %v", intent, err)
	}
	return a
}

// Una base v8 real (migraciones 1–8 aplicadas, con un lienzo y anotaciones) sube a v9 sin perder filas.
func TestMigration9_UpgradesV8DatabaseWithoutDataLoss(t *testing.T) {
	dir := t.TempDir()
	saved := schemaMigrations
	schemaMigrations = saved[:8]
	st, err := Open(dir)
	schemaMigrations = saved
	if err != nil {
		t.Fatalf("Open v8: %v", err)
	}
	if v, _ := st.SchemaVersion(); v != 8 {
		_ = st.Close()
		t.Fatalf("fixture debía quedar en v8, quedó en %d", v)
	}
	if _, err := st.db.Exec(`
		INSERT INTO design_canvases (project_key, canvas_id, title, dir_path, entry_json, updated_at)
		VALUES ('tsugi', 'tsugi-mvp', 'Tsugi MVP', 'C:/x', 'project/canvas.json', '2026-01-01T00:00:00Z');
		INSERT INTO canvas_annotations (id, project_key, canvas_id, page_id, board_file, kind, geometry_json,
			target_selector, target_text, comment, author, status, resolution_note, created_at, updated_at)
		VALUES ('ann_open', 'tsugi', 'tsugi-mvp', 'v3', 'Hero.dc.html', 'pin', '{"x":0.1}', 'button', 'Reservar',
			'Subir contraste', 'usuario', 'open', '', '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z'),
		       ('ann_done', 'tsugi', 'tsugi-mvp', 'v3', 'Hero.dc.html', 'box', '{}', '', '',
			'Cambiar CTA', 'usuario', 'applied', 'Hecho en Hero.dc.html:4', '2026-01-01T00:00:00Z', '2026-01-02T00:00:00Z');`); err != nil {
		_ = st.Close()
		t.Fatalf("insertando filas v8: %v", err)
	}
	_ = st.Close()

	st2, err := Open(dir)
	if err != nil {
		t.Fatalf("migrar v8 -> v9: %v", err)
	}
	defer st2.Close()
	if v, _ := st2.SchemaVersion(); v != 9 || LatestSchemaVersion() != 9 {
		t.Fatalf("user_version=%d latest=%d, esperaba 9", v, LatestSchemaVersion())
	}
	ctx := context.Background()
	list, err := st2.ListCanvasAnnotations(ctx, "tsugi", "tsugi-mvp", "all", "")
	if err != nil || len(list) != 2 {
		t.Fatalf("se perdieron anotaciones v8: %+v err=%v", list, err)
	}
	byID := map[string]CanvasAnnotation{}
	for _, a := range list {
		byID[a.ID] = a
	}
	open, done := byID["ann_open"], byID["ann_done"]
	if open.Intent != "change" || open.Comment != "Subir contraste" || open.TargetText != "Reservar" || open.ResolvedAt != "" {
		t.Fatalf("anotación abierta v8 mal migrada: %+v", open)
	}
	if done.Intent != "change" || done.Status != "applied" || done.ResolutionNote != "Hecho en Hero.dc.html:4" || done.ResolvedAt != "2026-01-02T00:00:00Z" {
		t.Fatalf("anotación aplicada v8 mal migrada: %+v", done)
	}
	c, err := st2.GetDesignCanvas(ctx, "tsugi", "tsugi-mvp")
	if err != nil || c.Title != "Tsugi MVP" || c.OpenAnnotations != 1 || len(c.AssetKey) != 32 {
		t.Fatalf("lienzo v8 mal migrado: %+v err=%v", c, err)
	}
	if hs, err := st2.ListCanvasHandoffs(ctx, "tsugi", "tsugi-mvp"); err != nil || len(hs) != 0 {
		t.Fatalf("canvas_handoffs debía existir vacía: %+v err=%v", hs, err)
	}

	// La migración 9 es idempotente (columnas ya presentes no se vuelven a agregar).
	tx, err := st2.db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	if err := saved[8].up(tx); err != nil {
		_ = tx.Rollback()
		t.Fatalf("migración 9 no es idempotente: %v", err)
	}
	_ = tx.Rollback()
}

func TestCanvasAnnotation_IntentNoteLifecycleAndLock(t *testing.T) {
	st, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	newCanvasFixture(t, st)
	ctx := context.Background()

	def := newAnn(t, st, "", "Sin intención explícita")
	if def.Intent != "change" {
		t.Fatalf("intent por defecto esperado change, got %q", def.Intent)
	}
	q := newAnn(t, st, "Question", "¿Este botón va aquí?")
	if q.Intent != "question" {
		t.Fatalf("intent normalizado esperado question, got %q", q.Intent)
	}
	if _, err := st.CreateCanvasAnnotation(ctx, CanvasAnnotation{ProjectKey: "tsugi", CanvasID: "tsugi-mvp", BoardFile: "Hero.dc.html", Kind: "pin", Comment: "x", Intent: "orden"}); err == nil {
		t.Fatal("intent inválido debía rechazarse")
	}
	newAnn(t, st, "directive", "Usar tokens del sistema")
	newAnn(t, st, "note", "Para después")
	dirs, err := st.ListCanvasAnnotationsFiltered(ctx, "tsugi", "tsugi-mvp", CanvasAnnotationFilter{Status: "all", Intent: "directive"})
	if err != nil || len(dirs) != 1 || dirs[0].Intent != "directive" {
		t.Fatalf("filtro intent=directive: %+v err=%v", dirs, err)
	}
	if _, err := st.ListCanvasAnnotationsFiltered(ctx, "tsugi", "tsugi-mvp", CanvasAnnotationFilter{Intent: "bogus"}); err == nil {
		t.Fatal("filtro intent inválido debía rechazarse")
	}

	// Nota > 500 caracteres: rechazo sin cambios.
	long := strings.Repeat("a", 501)
	if _, err := st.PatchCanvasAnnotation(ctx, "tsugi", "tsugi-mvp", def.ID, CanvasAnnotationPatch{Status: "applied", ResolutionNote: long}); err == nil || !strings.Contains(err.Error(), "500") {
		t.Fatalf("nota de 501 debía rechazarse con límite 500, err=%v", err)
	}
	// Nota sin cambiar a applied/resolved: rechazo.
	if _, err := st.PatchCanvasAnnotation(ctx, "tsugi", "tsugi-mvp", def.ID, CanvasAnnotationPatch{ResolutionNote: "nota"}); err == nil {
		t.Fatal("nota sobre comentario abierto debía rechazarse")
	}
	still, _ := st.ListCanvasAnnotationsFiltered(ctx, "tsugi", "tsugi-mvp", CanvasAnnotationFilter{Status: "open"})
	if len(still) != 4 {
		t.Fatalf("los rechazos no debían cambiar estados: %d abiertas", len(still))
	}

	// Aplicar con nota multilínea: se normaliza a una línea y se registra resolvedAt/By.
	upd, err := st.PatchCanvasAnnotation(ctx, "tsugi", "tsugi-mvp", def.ID, CanvasAnnotationPatch{Status: "applied", ResolutionNote: "  CTA cambiado\r\n   en Hero.dc.html:44  \n", ResolvedBy: "agente"})
	if err != nil {
		t.Fatal(err)
	}
	if upd.ResolutionNote != "CTA cambiado en Hero.dc.html:44" || upd.ResolvedAt == "" || upd.ResolvedBy != "agente" {
		t.Fatalf("resolución inesperada: %+v", upd)
	}
	// Texto bloqueado una vez resuelto/aplicado.
	if _, err := st.PatchCanvasAnnotation(ctx, "tsugi", "tsugi-mvp", def.ID, CanvasAnnotationPatch{Comment: "editado"}); err == nil {
		t.Fatal("editar texto de un comentario aplicado debía rechazarse")
	}
	// Reabrir borra nota y resolvedAt/By.
	re, err := st.PatchCanvasAnnotation(ctx, "tsugi", "tsugi-mvp", def.ID, CanvasAnnotationPatch{Status: "open"})
	if err != nil || re.ResolutionNote != "" || re.ResolvedAt != "" || re.ResolvedBy != "" || re.Comment != "Sin intención explícita" {
		t.Fatalf("reabrir debía limpiar la resolución: %+v err=%v", re, err)
	}
	// Abierto: el texto vuelve a ser editable; el wrapper legacy sigue funcionando.
	if ed, err := st.UpdateCanvasAnnotation(ctx, "tsugi", "tsugi-mvp", def.ID, "", "Texto nuevo", ""); err != nil || ed.Comment != "Texto nuevo" {
		t.Fatalf("editar abierto: %+v err=%v", ed, err)
	}
	if ed, err := st.UpdateCanvasAnnotation(ctx, "tsugi", "tsugi-mvp", def.ID, "resolved", "", ""); err != nil || ed.ResolvedBy != "usuario" {
		t.Fatalf("resolved sin autor debía usar usuario: %+v err=%v", ed, err)
	}
}

func TestCanvasAnnotations_BatchResolve(t *testing.T) {
	st, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	newCanvasFixture(t, st)
	ctx := context.Background()
	a := newAnn(t, st, "change", "uno")
	b := newAnn(t, st, "directive", "dos")
	newAnn(t, st, "note", "tres")

	updated, unknown, err := st.ResolveCanvasAnnotations(ctx, "tsugi", "tsugi-mvp", []string{a.ID, b.ID, a.ID, "ann_nope"}, "applied", "Hecho\nen lote", "agente")
	if err != nil {
		t.Fatal(err)
	}
	if len(updated) != 2 || len(unknown) != 1 || unknown[0] != "ann_nope" {
		t.Fatalf("lote: updated=%d unknown=%v", len(updated), unknown)
	}
	for _, u := range updated {
		if u.Status != "applied" || u.ResolutionNote != "Hecho en lote" || u.ResolvedBy != "agente" || u.ResolvedAt == "" {
			t.Fatalf("anotación en lote inesperada: %+v", u)
		}
	}
	open, _ := st.ListCanvasAnnotationsFiltered(ctx, "tsugi", "tsugi-mvp", CanvasAnnotationFilter{Status: "open"})
	if len(open) != 1 {
		t.Fatalf("esperaba 1 abierta tras el lote, got %d", len(open))
	}
	if _, _, err := st.ResolveCanvasAnnotations(ctx, "tsugi", "tsugi-mvp", []string{a.ID}, "open", "nota", ""); err == nil {
		t.Fatal("nota al reabrir en lote debía rechazarse")
	}
	if _, _, err := st.ResolveCanvasAnnotations(ctx, "tsugi", "tsugi-mvp", nil, "applied", "", ""); err == nil {
		t.Fatal("lote vacío debía rechazarse")
	}
	many := make([]string, 501)
	for i := range many {
		many[i] = a.ID
	}
	if _, _, err := st.ResolveCanvasAnnotations(ctx, "tsugi", "tsugi-mvp", many, "applied", "", ""); err == nil {
		t.Fatal("más de 500 ids debía rechazarse")
	}
	reopened, _, err := st.ResolveCanvasAnnotations(ctx, "tsugi", "tsugi-mvp", []string{a.ID}, "open", "", "")
	if err != nil || len(reopened) != 1 || reopened[0].ResolutionNote != "" || reopened[0].ResolvedAt != "" {
		t.Fatalf("reabrir en lote: %+v err=%v", reopened, err)
	}
	if _, _, err := st.ResolveCanvasAnnotations(ctx, "tsugi", "nope", []string{a.ID}, "applied", "", ""); err == nil || !errorsIsNoRows(err) {
		t.Fatalf("lienzo inexistente debía dar ErrNoRows, err=%v", err)
	}
}

func errorsIsNoRows(err error) bool {
	for e := err; e != nil; {
		if e == sql.ErrNoRows {
			return true
		}
		u, ok := e.(interface{ Unwrap() error })
		if !ok {
			return false
		}
		e = u.Unwrap()
	}
	return false
}

func TestCanvasHandoffs_FlowAndValidation(t *testing.T) {
	st, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	newCanvasFixture(t, st)
	ctx := context.Background()

	sent, err := st.SetCanvasHandoff(ctx, "tsugi", "tsugi-mvp", CanvasHandoffInput{BoardFile: "Hero.dc.html", Status: "sent", Note: "  Implementar hero\r\n"})
	if err != nil {
		t.Fatal(err)
	}
	if sent.Status != "sent" || sent.SentAt == "" || sent.StartedAt != "" || sent.ImplementedAt != "" || sent.Note != "Implementar hero" {
		t.Fatalf("handoff sent inesperado: %+v", sent)
	}
	if c, _ := st.GetDesignCanvas(ctx, "tsugi", "tsugi-mvp"); c.ChosenBoard != "Hero.dc.html" {
		t.Fatalf("chosenBoard esperado Hero.dc.html, got %q", c.ChosenBoard)
	}
	prog, err := st.SetCanvasHandoff(ctx, "tsugi", "tsugi-mvp", CanvasHandoffInput{BoardFile: "Hero.dc.html", Status: "in_progress", PreviewURL: "http://localhost:5173"})
	if err != nil || prog.StartedAt == "" || prog.SentAt != sent.SentAt || prog.PreviewURL != "http://localhost:5173/" || prog.Note != "" {
		t.Fatalf("in_progress inesperado: %+v err=%v", prog, err)
	}
	impl, err := st.SetCanvasHandoff(ctx, "tsugi", "tsugi-mvp", CanvasHandoffInput{BoardFile: "Hero.dc.html", Status: "implemented", Note: "Listo", PreviewURL: "http://127.0.0.1:3000/hero"})
	if err != nil || impl.ImplementedAt == "" || impl.StartedAt != prog.StartedAt || impl.Note != "Listo" {
		t.Fatalf("implemented inesperado: %+v err=%v", impl, err)
	}
	part, err := st.SetCanvasHandoff(ctx, "tsugi", "tsugi-mvp", CanvasHandoffInput{BoardFile: "Hero.dc.html", Status: "sent", PartID: "cta1"})
	if err != nil || part.PartID != "cta1" {
		t.Fatalf("parte: %+v err=%v", part, err)
	}
	list, err := st.ListCanvasHandoffs(ctx, "tsugi", "tsugi-mvp")
	if err != nil || len(list) != 2 {
		t.Fatalf("esperaba 2 entregas (pantalla + parte): %+v err=%v", list, err)
	}

	bad := []CanvasHandoffInput{
		{BoardFile: "Hero.dc.html", Status: "done"},
		{BoardFile: "../x.html", Status: "sent"},
		{BoardFile: "Hero.css", Status: "sent"},
		{BoardFile: "Hero.dc.html", Status: "sent", Note: strings.Repeat("n", 1001)},
		{BoardFile: "Hero.dc.html", Status: "sent", PartID: "Bad_Part"},
		{BoardFile: "Hero.dc.html", Status: "sent", PreviewURL: "https://evil.example/"},
	}
	for _, in := range bad {
		if _, err := st.SetCanvasHandoff(ctx, "tsugi", "tsugi-mvp", in); err == nil {
			t.Fatalf("entrada inválida aceptada: %+v", in)
		}
	}
	if after, _ := st.ListCanvasHandoffs(ctx, "tsugi", "tsugi-mvp"); len(after) != 2 || after[0].Note != "Listo" && after[1].Note != "Listo" {
		t.Fatalf("los rechazos no debían cambiar entregas: %+v", after)
	}
	if _, err := st.SetCanvasHandoff(ctx, "tsugi", "nope", CanvasHandoffInput{BoardFile: "Hero.dc.html", Status: "sent"}); err == nil || !errorsIsNoRows(err) {
		t.Fatalf("lienzo inexistente debía dar ErrNoRows, err=%v", err)
	}
}

func TestDesignPreviewURLProblem_MatchesGentle(t *testing.T) {
	ok := []string{"http://localhost:5173", "https://127.0.0.1/app?x=1", "http://[::1]:8080/a", "HTTP://LOCALHOST/"}
	for _, v := range ok {
		if p := DesignPreviewURLProblem(v); p != "" {
			t.Fatalf("%q debía aceptarse: %s", v, p)
		}
	}
	bad := map[string]string{
		"": "non-empty",
		"http://localhost/" + strings.Repeat("a", 2048): "at most 2048",
		"http://localhost/a b":                          "whitespace",
		"http://localhost/\ta":                          "whitespace",
		"localhost:5173/x":                              "http or https",
		"/relative":                                     "absolute URL",
		"ftp://localhost/":                              "http or https",
		"javascript:alert(1)":                           "http or https",
		"http://user:pw@localhost/":                     "credentials",
		"http://evil.example/":                          "localhost, 127.0.0.1 or [::1]",
		"http://10.0.0.1/":                              "localhost, 127.0.0.1 or [::1]",
		"http://localhost.evil.example/":                "localhost, 127.0.0.1 or [::1]",
	}
	for v, want := range bad {
		if p := DesignPreviewURLProblem(v); !strings.Contains(p, want) {
			t.Fatalf("%q: problema %q, esperaba que contuviera %q", v, p, want)
		}
	}
}
