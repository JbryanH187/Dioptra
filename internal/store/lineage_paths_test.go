package store_test

import (
	"context"
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"

	"dioptra/internal/store"
)

type lineageSnap struct {
	bid       string
	edits     int
	editedRev int
}

func lnInt(v any) int {
	switch n := v.(type) {
	case int:
		return n
	case int64:
		return int(n)
	case float64:
		return int(n)
	}
	return -1
}

// lnFlatten aplana bloques (incluye hijos de section) en orden de recorrido.
func lnFlatten(blocks []map[string]any) []map[string]any {
	var out []map[string]any
	for _, b := range blocks {
		out = append(out, b)
		switch kids := b["blocks"].(type) {
		case []map[string]any:
			out = append(out, lnFlatten(kids)...)
		case []any:
			var ms []map[string]any
			for _, k := range kids {
				if m, ok := k.(map[string]any); ok {
					ms = append(ms, m)
				}
			}
			out = append(out, lnFlatten(ms)...)
		}
	}
	return out
}

func lnSnapshot(t *testing.T, blocks []map[string]any) []lineageSnap {
	t.Helper()
	flat := lnFlatten(blocks)
	out := make([]lineageSnap, 0, len(flat))
	for i, b := range flat {
		bid, _ := b["bid"].(string)
		if bid == "" {
			t.Fatalf("bloque %d (%v) sin bid: %+v", i, b["t"], b)
		}
		e, r := lnInt(b["edits"]), lnInt(b["editedRev"])
		if e < 0 || r < 0 {
			t.Fatalf("bloque %d (%v) sin edits/editedRev: %+v", i, b["t"], b)
		}
		out = append(out, lineageSnap{bid, e, r})
	}
	return out
}

func lnEqual(t *testing.T, label string, a, b []lineageSnap) {
	t.Helper()
	if len(a) != len(b) {
		t.Fatalf("%s: distinto número de bloques %d vs %d", label, len(a), len(b))
	}
	for i := range a {
		if a[i] != b[i] {
			t.Fatalf("%s: bloque %d cambió el linaje: antes=%+v después=%+v", label, i, a[i], b[i])
		}
	}
}

func lnOverrideBlocks(proseMD string) []any {
	return []any{
		map[string]any{"t": "prose", "title": "Resumen", "md": proseMD},
		map[string]any{"t": "callout", "sev": "info", "title": "Nota", "body": "fijo"},
		map[string]any{"t": "section", "title": "Detalle", "blocks": []any{
			map[string]any{"t": "prose", "md": "hijo estable"},
		}},
		map[string]any{"t": "checklist", "title": "Pendientes", "items": []any{
			map[string]any{"id": "chk-1", "text": "Primera", "done": false},
			map[string]any{"id": "chk-2", "text": "Segunda", "done": false},
		}},
	}
}

// Prueba A: marcar una casilla conserva el linaje y no suma ediciones.
func TestLineage_ChecklistToggleKeepsLineage(t *testing.T) {
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	ctx := context.Background()
	md := "# Linaje\n\nTexto.\n\n- [ ] Primera\n- [ ] Segunda"

	r1, err := st.Publish(ctx, store.PublishParams{Title: "Linaje", Project: "ojo", Markdown: md, BlocksOverride: lnOverrideBlocks("uno")})
	if err != nil {
		t.Fatal(err)
	}
	r2, err := st.Publish(ctx, store.PublishParams{ID: r1.ID, Title: "Linaje", Project: "ojo", Markdown: md, BlocksOverride: lnOverrideBlocks("dos"), ChangeNote: "edita prosa"})
	if err != nil {
		t.Fatal(err)
	}
	if r2.Revision != 2 {
		t.Fatalf("rev esperada 2, obtuvo %d", r2.Revision)
	}
	env2, err := st.GetEnvelope(ctx, r1.ID)
	if err != nil {
		t.Fatal(err)
	}
	before := lnSnapshot(t, env2.Report.Blocks)
	flat := lnFlatten(env2.Report.Blocks)
	if len(flat) != 5 {
		t.Fatalf("se esperaban 5 bloques aplanados, obtuvo %d", len(flat))
	}
	if before[0].edits != 1 || before[0].editedRev != 2 {
		t.Fatalf("la prosa editada debe tener edits=1 editedRev=2: %+v", before[0])
	}
	for i := 1; i < len(before); i++ {
		if before[i].edits != 0 {
			t.Fatalf("bloque %d intacto debe heredar edits=0 (prev rev1 sin linaje): %+v", i, before[i])
		}
	}

	if _, _, err := st.UpdateChecklistItem(ctx, r1.ID, "chk-1", true); err != nil {
		t.Fatal(err)
	}
	env3, err := st.GetEnvelope(ctx, r1.ID)
	if err != nil {
		t.Fatal(err)
	}
	if env3.Report.Revision != 2 {
		t.Fatalf("marcar casilla no debe cambiar revisión: %d", env3.Report.Revision)
	}
	lnEqual(t, "tras UpdateChecklistItem", before, lnSnapshot(t, env3.Report.Blocks))
	var done bool
	for _, b := range lnFlatten(env3.Report.Blocks) {
		if b["t"] == "checklist" {
			raw, _ := json.Marshal(b["items"])
			done = strings.Contains(string(raw), `"done":true`)
		}
	}
	if !done {
		t.Fatal("la casilla no quedó marcada")
	}
}

// Prueba B1: edición en disco de un .md goldmark sube edits solo del bloque cambiado.
func TestLineage_DiskEditBumpsOnlyChangedBlock(t *testing.T) {
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	ctx := context.Background()

	md1 := "# Plan\n\n## Alfa\n\nTexto alfa original.\n\n## Beta\n\nTexto beta original."
	res, err := st.Publish(ctx, store.PublishParams{Title: "Plan", Project: "ojo", Markdown: md1})
	if err != nil {
		t.Fatal(err)
	}
	if ch, err := st.SyncDiskChanges(ctx); err != nil || len(ch) != 0 {
		t.Fatalf("primera pasada: ch=%v err=%v", ch, err)
	}
	md2 := strings.Replace(md1, "Texto beta original.", "Texto beta EDITADO a mano.", 1)
	if err := os.WriteFile(res.MarkdownPath, []byte(md2), 0o644); err != nil {
		t.Fatal(err)
	}
	future := time.Now().Add(2 * time.Second)
	_ = os.Chtimes(res.MarkdownPath, future, future)
	ch, err := st.SyncDiskChanges(ctx)
	if err != nil || len(ch) != 1 || ch[0].Action != "updated" {
		t.Fatalf("se esperaba 1 actualización: ch=%+v err=%v", ch, err)
	}
	env, err := st.GetEnvelope(ctx, res.ID)
	if err != nil {
		t.Fatal(err)
	}
	if env.Report.Revision != 2 {
		t.Fatalf("rev esperada 2, obtuvo %d", env.Report.Revision)
	}
	snap := lnSnapshot(t, env.Report.Blocks)
	flat := lnFlatten(env.Report.Blocks)
	changed, intact := 0, 0
	for i, b := range flat {
		if b["t"] == "section" {
			// Una section se compara solo por contenido directo; el hijo lleva su contador.
			continue
		}
		raw, _ := json.Marshal(b)
		s := string(raw)
		switch {
		case strings.Contains(s, "EDITADO"):
			changed++
			if snap[i].edits != 1 || snap[i].editedRev != 2 {
				t.Fatalf("bloque editado %d debe tener edits=1 editedRev=2: %+v (%s)", i, snap[i], s)
			}
		case strings.Contains(s, "alfa original"):
			intact++
			if snap[i].edits != 0 {
				t.Fatalf("bloque intacto %d no debe sumar: %+v (%s)", i, snap[i], s)
			}
		}
	}
	if changed == 0 || intact == 0 {
		t.Fatalf("no se localizaron bloques editado/intacto: changed=%d intact=%d blocks=%+v", changed, intact, flat)
	}

	// Segunda edición del mismo bloque suma de nuevo.
	md3 := strings.Replace(md2, "EDITADO a mano.", "EDITADO otra vez.", 1)
	if err := os.WriteFile(res.MarkdownPath, []byte(md3), 0o644); err != nil {
		t.Fatal(err)
	}
	future2 := time.Now().Add(5 * time.Second)
	_ = os.Chtimes(res.MarkdownPath, future2, future2)
	if ch, err := st.SyncDiskChanges(ctx); err != nil || len(ch) != 1 {
		t.Fatalf("segunda edición: ch=%+v err=%v", ch, err)
	}
	env, _ = st.GetEnvelope(ctx, res.ID)
	snap = lnSnapshot(t, env.Report.Blocks)
	for i, b := range lnFlatten(env.Report.Blocks) {
		raw, _ := json.Marshal(b)
		if b["t"] != "section" && strings.Contains(string(raw), "otra vez") && (snap[i].edits != 2 || snap[i].editedRev != 3) {
			t.Fatalf("segunda edición debe dar edits=2 editedRev=3: %+v", snap[i])
		}
	}
}

// Prueba B2: SyncDiskChanges sin cambios reales no altera el linaje de blocks_override.
func TestLineage_SyncWithoutDiskChangesKeepsBlocksOverrideLineage(t *testing.T) {
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	ctx := context.Background()
	md := "# Linaje\n\nTexto.\n\n- [ ] Primera\n- [ ] Segunda"

	r1, err := st.Publish(ctx, store.PublishParams{Title: "Linaje", Project: "ojo", Markdown: md, BlocksOverride: lnOverrideBlocks("uno")})
	if err != nil {
		t.Fatal(err)
	}
	r2, err := st.Publish(ctx, store.PublishParams{ID: r1.ID, Title: "Linaje", Project: "ojo", Markdown: md, BlocksOverride: lnOverrideBlocks("dos"), ChangeNote: "v2"})
	if err != nil {
		t.Fatal(err)
	}
	envA, err := st.GetEnvelope(ctx, r1.ID)
	if err != nil {
		t.Fatal(err)
	}
	before := lnSnapshot(t, envA.Report.Blocks)

	_, _ = st.SyncDiskChanges(ctx)
	future := time.Now().Add(3 * time.Second)
	_ = os.Chtimes(r2.MarkdownPath, future, future)
	if ch, err := st.SyncDiskChanges(ctx); err != nil || len(ch) != 0 {
		t.Fatalf("no debe haber re-publicación: ch=%+v err=%v", ch, err)
	}
	envB, err := st.GetEnvelope(ctx, r1.ID)
	if err != nil {
		t.Fatal(err)
	}
	if envB.Report.Revision != 2 {
		t.Fatalf("revisión alterada: %d", envB.Report.Revision)
	}
	lnEqual(t, "tras SyncDiskChanges", before, lnSnapshot(t, envB.Report.Blocks))
}
