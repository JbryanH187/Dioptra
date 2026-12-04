package store_test

import (
	"context"
	"testing"
	"time"

	"dioptra/internal/store"
)

func TestStore_LinajeDeBloquesTresPublicaciones(t *testing.T) {
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatalf("store.Open: %v", err)
	}
	defer st.Close()
	ctx := context.Background()
	base := time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)

	blocks := func(texto string) []map[string]any {
		return []map[string]any{
			{"t": "prose", "title": "Fijo", "md": "contenido estable"},
			{"t": "prose", "title": "Cambiante", "md": texto},
		}
	}
	pub := func(i int, md string, bo []map[string]any) *store.PublishResult {
		anyBlocks := make([]any, 0, len(bo))
		for _, b := range bo {
			anyBlocks = append(anyBlocks, b)
		}
		r, err := st.Publish(ctx, store.PublishParams{
			Title: "Informe linaje", Project: "core-api", Markdown: md,
			BlocksOverride: anyBlocks, Now: base.Add(time.Duration(i) * time.Minute),
		})
		if err != nil {
			t.Fatalf("Publish %d: %v", i, err)
		}
		return r
	}

	r1 := pub(0, "# Informe linaje\n\nv1\n", blocks("v1"))
	env1, err := st.GetEnvelope(ctx, r1.ID)
	if err != nil {
		t.Fatalf("GetEnvelope rev1: %v", err)
	}
	for _, b := range env1.Report.Blocks {
		if _, ok := b["bid"]; ok {
			t.Fatalf("rev1 no debe llevar linaje: %+v", b)
		}
	}

	pub(1, "# Informe linaje\n\nv2\n", blocks("v2"))
	r3 := pub(2, "# Informe linaje\n\nv3\n", blocks("v3"))
	if r3.Action != "updated" || r3.Revision != 3 {
		t.Fatalf("esperaba updated rev3, obtuvo %s rev%d", r3.Action, r3.Revision)
	}

	env, err := st.GetEnvelope(ctx, r1.ID)
	if err != nil {
		t.Fatalf("GetEnvelope rev3: %v", err)
	}
	var fijo, camb map[string]any
	for _, b := range env.Report.Blocks {
		switch b["title"] {
		case "Fijo":
			fijo = b
		case "Cambiante":
			camb = b
		}
	}
	if fijo == nil || camb == nil {
		t.Fatalf("faltan bloques en %+v", env.Report.Blocks)
	}
	casos := []struct {
		nombre  string
		b       map[string]any
		edits   float64
		editRev float64
	}{
		{"cambiante", camb, 2, 3},
		{"fijo", fijo, 0, 0},
	}
	for _, c := range casos {
		t.Run(c.nombre, func(t *testing.T) {
			if c.b["edits"] != c.edits || c.b["editedRev"] != c.editRev {
				t.Fatalf("edits=%v editedRev=%v, esperaba %v/%v", c.b["edits"], c.b["editedRev"], c.edits, c.editRev)
			}
			if bid, _ := c.b["bid"].(string); len(bid) < 8 || len(bid) > 10 {
				t.Fatalf("bid inválido: %v", c.b["bid"])
			}
		})
	}

	// Idempotencia: mismo contenido => unchanged, revisión intacta.
	again := pub(3, "# Informe linaje\n\nv3\n", blocks("v3"))
	if again.Action != "unchanged" || again.Revision != 3 {
		t.Fatalf("idempotencia rota: %s rev%d", again.Action, again.Revision)
	}
}

func TestStore_LinajeRutaGoldmark(t *testing.T) {
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatalf("store.Open: %v", err)
	}
	defer st.Close()
	ctx := context.Background()
	t0 := time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)
	r1, err := st.Publish(ctx, store.PublishParams{Title: "Plan", Project: "core-api", Markdown: "# Plan\n\n## Métricas\n- Latencia: 340 ms\n", Now: t0})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.Publish(ctx, store.PublishParams{Title: "Plan", Project: "core-api", Markdown: "# Plan\n\n## Métricas\n- Latencia: 190 ms\n", Now: t0.Add(time.Minute)}); err != nil {
		t.Fatal(err)
	}
	env, err := st.GetEnvelope(ctx, r1.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(env.Report.Blocks) == 0 {
		t.Fatal("sin bloques")
	}
	for _, b := range env.Report.Blocks {
		if _, ok := b["bid"].(string); !ok {
			t.Fatalf("bloque sin bid en ruta goldmark: %+v", b)
		}
	}
}
