package contract

import "testing"

func lgProse(title, md string) map[string]any {
	return map[string]any{"t": "prose", "title": title, "md": md}
}

func lgChecklist(done bool) map[string]any {
	return map[string]any{"t": "checklist", "items": []map[string]any{{"id": "chk-1", "text": "Tarea", "done": done}}}
}

func lgSection(title string, children ...map[string]any) map[string]any {
	return map[string]any{"t": "section", "title": title, "open": true, "blocks": children}
}

func lgInt(b map[string]any, k string) int { return b[k].(int) }

func TestApplyBlockLineage_PrimeraPublicacionNoAnadeNada(t *testing.T) {
	next := []map[string]any{lgProse("A", "x")}
	ApplyBlockLineage(nil, next, 1)
	for _, k := range []string{"bid", "edits", "editedRev"} {
		if _, ok := next[0][k]; ok {
			t.Fatalf("rev1 no debe añadir %q", k)
		}
	}
}

func TestApplyBlockLineage_TresRevisiones(t *testing.T) {
	r1 := []map[string]any{lgProse("A", "uno"), lgProse("B", "fijo")}
	r2 := []map[string]any{lgProse("A", "dos"), lgProse("B", "fijo")}
	r3 := []map[string]any{lgProse("A", "tres"), lgProse("B", "fijo"), lgProse("C", "nuevo")}

	ApplyBlockLineage(nil, r1, 1)
	ApplyBlockLineage(r1, r2, 2)
	// rev2: A editado (prev sin linaje => 0+1), B intacto hereda 0.
	if lgInt(r2[0], "edits") != 1 || lgInt(r2[0], "editedRev") != 2 {
		t.Fatalf("rev2 A: %+v", r2[0])
	}
	ApplyBlockLineage(r2, r3, 3)

	casos := []struct {
		nombre         string
		b              map[string]any
		edits, editRev int
	}{
		{"editado en rev3", r3[0], 2, 3},
		{"B intacto conserva", r3[1], 0, 0},
		{"nuevo arranca en 1", r3[2], 1, 3},
	}
	for _, c := range casos {
		t.Run(c.nombre, func(t *testing.T) {
			if lgInt(c.b, "edits") != c.edits || lgInt(c.b, "editedRev") != c.editRev {
				t.Fatalf("got edits=%v editedRev=%v, want %d/%d", c.b["edits"], c.b["editedRev"], c.edits, c.editRev)
			}
			if s, _ := c.b["bid"].(string); len(s) < 8 || len(s) > 10 {
				t.Fatalf("bid inválido: %q", s)
			}
		})
	}

	// Tercera edición consecutiva del mismo bloque => 3.
	r4 := []map[string]any{lgProse("A", "cuatro"), lgProse("B", "fijo"), lgProse("C", "nuevo")}
	ApplyBlockLineage(r3, r4, 4)
	if lgInt(r4[0], "edits") != 3 || lgInt(r4[0], "editedRev") != 4 {
		t.Fatalf("A rev4: %+v", r4[0])
	}
	if lgInt(r4[2], "edits") != 1 || lgInt(r4[2], "editedRev") != 3 {
		t.Fatalf("C debe conservar: %+v", r4[2])
	}
}

func TestApplyBlockLineage_ChecklistDoneNoSuma(t *testing.T) {
	prev := []map[string]any{lgChecklist(false)}
	ApplyBlockLineage(nil, prev, 1)
	next := []map[string]any{lgChecklist(true)}
	ApplyBlockLineage(prev, next, 2)
	if lgInt(next[0], "edits") != 0 {
		t.Fatalf("marcar casilla no debe sumar: %+v", next[0])
	}
}

func TestApplyBlockLineage_SeccionYHijos(t *testing.T) {
	prev := []map[string]any{lgSection("S", lgProse("h", "a"), lgProse("g", "z"))}
	next := []map[string]any{lgSection("S", lgProse("h", "b"), lgProse("g", "z"))}
	ApplyBlockLineage(prev, next, 2)

	if lgInt(next[0], "edits") != 0 {
		t.Fatalf("la sección no debe sumar por hijo editado: %+v", next[0])
	}
	hijos := next[0]["blocks"].([]map[string]any)
	if lgInt(hijos[0], "edits") != 1 || lgInt(hijos[0], "editedRev") != 2 {
		t.Fatalf("hijo editado: %+v", hijos[0])
	}
	if lgInt(hijos[1], "edits") != 0 {
		t.Fatalf("hijo intacto: %+v", hijos[1])
	}

	// Sección con su propio cambio (open) sí suma.
	next2 := []map[string]any{lgSection("S", lgProse("h", "b"), lgProse("g", "z"))}
	next2[0]["open"] = false
	ApplyBlockLineage(next, next2, 3)
	if lgInt(next2[0], "edits") != 1 || lgInt(next2[0], "editedRev") != 3 {
		t.Fatalf("sección con cambio propio: %+v", next2[0])
	}
}

func TestApplyBlockLineage_ReordenCuentaComoNuevo(t *testing.T) {
	prev := []map[string]any{lgProse("", "uno"), lgProse("", "dos")}
	ApplyBlockLineage(nil, prev, 1)
	next := []map[string]any{lgProse("", "dos"), lgProse("", "uno")}
	ApplyBlockLineage(prev, next, 2)
	// Mismo tipo sin título: el índice entre hermanos es el bid; cambia el contenido de ambos.
	for i, b := range next {
		if lgInt(b, "edits") != 1 || lgInt(b, "editedRev") != 2 {
			t.Fatalf("bloque %d reordenado debe contar edición: %+v", i, b)
		}
	}
	// Con títulos distintos, mover un bloque cambia su índice => bid nuevo => arranca en 1.
	p2 := []map[string]any{lgProse("", "x"), lgSection("S")}
	ApplyBlockLineage(nil, p2, 1)
	n2 := []map[string]any{lgProse("", "x"), lgProse("", "y"), lgSection("S")}
	ApplyBlockLineage(p2, n2, 2)
	if lgInt(n2[1], "edits") != 1 {
		t.Fatalf("bloque insertado: %+v", n2[1])
	}
}

func TestApplyBlockLineage_CanvasSinCamposNoFalla(t *testing.T) {
	prev := []map[string]any{{"t": "canvas"}, {"t": "canvas", "html": "<p>a</p>"}}
	next := []map[string]any{{"t": "canvas"}, {"t": "canvas", "html": "<p>b</p>"}}
	ApplyBlockLineage(prev, next, 2)
	if lgInt(next[0], "edits") != 0 || lgInt(next[1], "edits") != 1 {
		t.Fatalf("canvas: %+v %+v", next[0], next[1])
	}
}
