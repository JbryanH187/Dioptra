package export

import (
	"context"
	"regexp"
	"strings"
	"testing"

	"dioptra/internal/contract"
)

func lineageEnvelope() *contract.Envelope {
	return &contract.Envelope{
		V: 1,
		Report: contract.Report{
			ID: "r_lineage1", Project: "ojo", Title: "Linaje exportable", TS: "2026-12-02T10:00:00Z", Revision: 3,
			Blocks: []map[string]any{
				{"t": "prose", "title": "Resumen", "md": "Texto plano de resumen.", "bid": "aaaaaaaaa1", "edits": 2, "editedRev": 3},
				{"t": "callout", "sev": "info", "title": "Nota", "body": "Cuerpo de nota.", "bid": "aaaaaaaaa2", "edits": 1, "editedRev": 2},
				{"t": "kpi", "items": []any{map[string]any{"label": "Total", "value": 7}}, "bid": "aaaaaaaaa3", "edits": 0, "editedRev": 0},
				{"t": "table", "cols": []any{map[string]any{"key": "a", "label": "A", "type": "text"}},
					"rows": []any{map[string]any{"a": "x"}}, "bid": "aaaaaaaaa4", "edits": 1, "editedRev": 3},
				{"t": "code", "lang": "go", "src": "package x", "bid": "aaaaaaaaa5", "edits": 1, "editedRev": 3},
				{"t": "checklist", "items": []any{map[string]any{"id": "chk-1", "text": "Tarea", "done": false}},
					"bid": "aaaaaaaaa6", "edits": 3, "editedRev": 3},
				{"t": "section", "title": "Detalle", "bid": "aaaaaaaaa7", "edits": 1, "editedRev": 3, "blocks": []any{
					map[string]any{"t": "prose", "md": "Hijo anidado.", "bid": "aaaaaaaaa8", "edits": 4, "editedRev": 3},
					map[string]any{"t": "callout", "sev": "warning", "title": "Hijo", "body": "Aviso hijo.", "bid": "aaaaaaaaa9", "edits": 1, "editedRev": 3},
				}},
			},
		},
	}
}

var lineageBIDs = []string{"aaaaaaaaa1", "aaaaaaaaa2", "aaaaaaaaa3", "aaaaaaaaa4", "aaaaaaaaa5", "aaaaaaaaa6", "aaaaaaaaa7", "aaaaaaaaa8", "aaaaaaaaa9"}

func assertNoLineage(t *testing.T, label, out string) {
	t.Helper()
	forbidden := append([]string{`"edits"`, `"editedRev"`, `"bid"`, "editedRev", "dx-edit-eye", "×2", "×4", "👁"}, lineageBIDs...)
	for _, f := range forbidden {
		if strings.Contains(out, f) {
			t.Fatalf("%s contiene rastro de linaje %q", label, f)
		}
	}
	// "edits" como literal suelto (el contenido de prueba no lo usa).
	if strings.Contains(out, "edits") {
		t.Fatalf("%s contiene el literal \"edits\"", label)
	}
}

func TestExports_DoNotLeakBlockLineage(t *testing.T) {
	ctx := context.Background()

	t.Run("pptx", func(t *testing.T) {
		raw, err := ExportReportPPTX(ctx, lineageEnvelope(), ReportPPTXOptions{})
		if err != nil {
			t.Fatalf("ExportReportPPTX: %v", err)
		}
		entries := assertValidXMLZip(t, raw)
		for name, data := range entries {
			if strings.HasSuffix(name, ".xml") || strings.HasSuffix(name, ".rels") {
				assertNoLineage(t, "pptx:"+name, string(data))
			}
		}
	})

	t.Run("clipboard", func(t *testing.T) {
		p, err := BuildClipboardPayload(lineageEnvelope(), "")
		if err != nil {
			t.Fatalf("BuildClipboardPayload: %v", err)
		}
		assertNoLineage(t, "clipboard html", p.HTML)
		assertNoLineage(t, "clipboard markdown", p.Markdown)
		if !strings.Contains(p.HTML, "Hijo anidado.") {
			t.Fatalf("el hijo de section debe exportarse: %s", p.HTML)
		}
	})

	// Nota de port v1.4.1: el exportador Groma no existe en esta base; subtest "groma" omitido.

	t.Run("bundle html (UI)", func(t *testing.T) {
		out, err := ExportReportStandaloneHTML(ctx, lineageEnvelope(), nil)
		if err != nil {
			t.Fatalf("ExportReportStandaloneHTML: %v", err)
		}
		html := string(out)
		// El JS del bundle puede contener otro "const env = "; el JSON embebido empieza con `{"v"`.
		start := strings.Index(html, "  const env = {\"")
		if start < 0 {
			t.Fatal("no se encontró el envelope embebido en el bundle")
		}
		line := html[start:]
		if end := strings.Index(line, ";\n"); end > 0 {
			line = line[:end]
		}
		// DOCUMENTA el comportamiento actual: el bundle autónomo incrusta el envelope
		// crudo (con bid/edits/editedRev) para que el visor offline pueda dibujar el ojo.
		// Es aceptado a propósito; si cambia, esta aserción debe actualizarse.
		for _, want := range []string{`"bid":"aaaaaaaaa1"`, `"edits":2`, `"editedRev":3`, `"bid":"aaaaaaaaa8"`} {
			if !strings.Contains(line, want) {
				t.Fatalf("el envelope embebido en el bundle ya no conserva %s (comportamiento documentado cambió)", want)
			}
		}
		// El HTML renderizado/estático fuera del script del envelope no debe traer ojos.
		// El JS del componente sí viaja (menciona <dx-edit-eye> en comentarios), pero no debe haber
		// elementos estáticos con atributos; el montaje en runtime se desactiva con data-dx-mode="preview".
		if regexp.MustCompile(`<dx-edit-eye\s+[a-z-]+=`).MatchString(html) {
			t.Fatal("el bundle no debe incluir elementos <dx-edit-eye> estáticos")
		}
	})
}
