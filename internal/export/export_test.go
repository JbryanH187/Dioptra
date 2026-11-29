package export

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/xml"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"dioptra/internal/contract"
	"dioptra/internal/store"
)

func sampleEnvelope() *contract.Envelope {
	return &contract.Envelope{
		V: 1,
		Report: contract.Report{
			ID:       "r_share01",
			Project:  "genius-code-cli",
			Title:    "Auditoría TUI & Share Hub",
			TS:       "2026-11-26T12:00:00Z",
			Revision: 2,
			Blocks: []map[string]any{
				{
					"t":     "prose",
					"title": "Resumen Ejecutivo",
					"md":    "Token filtrado password=mySecretPass123 y correo juan.perez@empresa.mx en **producción**.",
				},
				{
					"t": "kpi",
					"items": []any{
						map[string]any{"label": "Ventana Activa", "value": "220k", "unit": "tok", "delta": "+63%", "sev": "success"},
						map[string]any{"label": "Errores CSP", "value": 0, "sev": "info"},
					},
				},
				{
					"t":     "callout",
					"sev":   "warning",
					"title": "Revisar frontera KV-Cache",
					"body":  "Ajustado en `src/core/context-manager.js:172-228`.",
					"ref":   "src/core/context-manager.js:172-228",
				},
				{
					"t": "table",
					"cols": []any{
						map[string]any{"key": "sev", "label": "Severidad", "type": "sev"},
						map[string]any{"key": "mod", "label": "Módulo", "type": "text"},
						map[string]any{"key": "ref", "label": "Ubicación", "type": "ref"},
					},
					"rows": []any{
						map[string]any{"sev": "success", "mod": "Split Rail", "ref": "src/ui/split-rail.js:44"},
						map[string]any{"sev": "info", "mod": "Evidence", "ref": "internal/server/source.go:140"},
					},
				},
				{
					"t": "checklist",
					"items": []any{
						map[string]any{"id": "chk-1", "text": "Validar OOXML en Slides", "done": true, "owner": "@ux"},
						map[string]any{"id": "chk-2", "text": "Probar video MP4 embebido", "done": false, "owner": "@qa"},
					},
				},
				{
					"t":    "code",
					"lang": "go",
					"ref":  "internal/export/pptx.go:88",
					"src":  "package export\nfunc Demo() string { return \"ok\" }",
				},
				{
					"t":    "diagram",
					"kind": "flow",
					"svg":  `<svg viewBox="0 0 300 120" xmlns="http://www.w3.org/2000/svg"><g class="dg-node"><rect x="10" y="20" width="120" height="40"/><text x="70" y="45" class="dg-node-label">Dioptra</text></g></svg>`,
					"nodes": []any{
						map[string]any{"id": "a", "label": "Dioptra", "sev": "info"},
						map[string]any{"id": "b", "label": "Slides", "sev": "success"},
					},
					"edges": []any{
						[]any{"a", "b", "PPTX"},
					},
				},
				{
					"t":   "canvas",
					"src": "/canvas/r_share01/b_1",
					"h":   360,
				},
			},
		},
	}
}

func assertValidXMLZip(t *testing.T, rawZip []byte) map[string][]byte {
	t.Helper()
	zr, err := zip.NewReader(bytes.NewReader(rawZip), int64(len(rawZip)))
	if err != nil {
		t.Fatalf("ZIP inválido: %v", err)
	}
	entries := map[string][]byte{}
	for _, f := range zr.File {
		rc, err := f.Open()
		if err != nil {
			t.Fatalf("abriendo %s: %v", f.Name, err)
		}
		data, err := io.ReadAll(rc)
		_ = rc.Close()
		if err != nil {
			t.Fatalf("leyendo %s: %v", f.Name, err)
		}
		entries[f.Name] = data
		if strings.HasSuffix(f.Name, ".xml") || strings.HasSuffix(f.Name, ".rels") {
			dec := xml.NewDecoder(bytes.NewReader(data))
			for {
				if _, err := dec.Token(); err != nil {
					if err == io.EOF {
						break
					}
					t.Fatalf("XML malformado en %s: %v\n%s", f.Name, err, string(data))
				}
			}
		}
	}
	return entries
}

func TestExportReportPPTX_EditableTablesEmbeddedMP4AndRedaction(t *testing.T) {
	ctx := context.Background()
	fakeMP4 := []byte("00000018ftypmp4200000000mp42isomFAKEVIDEOSTREAM")
	env := sampleEnvelope()

	pptxBytes, err := ExportReportPPTX(ctx, env, ReportPPTXOptions{
		LookupCanvasHTML: func(_ context.Context, docID, blockID string) (string, bool) {
			if docID == "r_share01" && blockID == "b_1" {
				return `<div><h3>Demo Animada</h3><video src="./reel-demo.mp4"></video></div>`, true
			}
			return "", false
		},
		ResolveMedia: func(ref string) ([]byte, string, bool) {
			if strings.HasSuffix(ref, "reel-demo.mp4") {
				return fakeMP4, "reel-demo.mp4", true
			}
			return nil, "", false
		},
	})
	if err != nil {
		t.Fatalf("ExportReportPPTX: %v", err)
	}

	entries := assertValidXMLZip(t, pptxBytes)
	for _, req := range []string{
		"[Content_Types].xml",
		"_rels/.rels",
		"ppt/presentation.xml",
		"ppt/_rels/presentation.xml.rels",
		"ppt/slideMasters/slideMaster1.xml",
		"ppt/slideLayouts/slideLayout1.xml",
		"ppt/theme/theme1.xml",
	} {
		if _, ok := entries[req]; !ok {
			t.Fatalf("falta parte OOXML obligatoria %s", req)
		}
	}

	ctXML := string(entries["[Content_Types].xml"])
	if !strings.Contains(ctXML, `Extension="mp4" ContentType="video/mp4"`) {
		t.Fatalf("[Content_Types].xml no registró video/mp4: %s", ctXML)
	}

	var allSlides strings.Builder
	var allRels strings.Builder
	foundMP4 := false
	foundPoster := false
	for name, data := range entries {
		if strings.HasPrefix(name, "ppt/slides/slide") && strings.HasSuffix(name, ".xml") {
			allSlides.Write(data)
		}
		if strings.HasPrefix(name, "ppt/slides/_rels/") {
			allRels.Write(data)
		}
		if strings.HasPrefix(name, "ppt/media/") && strings.HasSuffix(name, ".mp4") && bytes.Equal(data, fakeMP4) {
			foundMP4 = true
		}
		if strings.HasPrefix(name, "ppt/media/") && strings.HasSuffix(name, ".png") && bytes.HasPrefix(data, []byte{0x89, 'P', 'N', 'G'}) {
			foundPoster = true
		}
	}
	if !foundMP4 || !foundPoster {
		t.Fatalf("esperaba MP4 y poster PNG embebidos: mp4=%v poster=%v", foundMP4, foundPoster)
	}
	slidesStr := allSlides.String()
	relsStr := allRels.String()
	if !strings.Contains(slidesStr, "<a:tbl>") {
		t.Fatal("esperaba tablas editables DrawingML (<a:tbl>) en los slides")
	}
	if !strings.Contains(slidesStr, "<a:videoFile") || !strings.Contains(slidesStr, "p14:media") {
		t.Fatal("faltan etiquetas OOXML de video (<a:videoFile> + <p14:media>)")
	}
	if !strings.Contains(relsStr, "relationships/video") || !strings.Contains(relsStr, "2007/relationships/media") {
		t.Fatalf("faltan relaciones OOXML de video/media: %s", relsStr)
	}
	if strings.Contains(slidesStr, "mySecretPass123") || strings.Contains(slidesStr, "juan.perez@empresa.mx") {
		t.Fatal("los secretos y correos debían redactarse antes de exportar .pptx")
	}
}

func TestBuildClipboardPayload_RichHTMLAndMarkdownRedacted(t *testing.T) {
	payload, err := BuildClipboardPayload(sampleEnvelope(), "")
	if err != nil {
		t.Fatalf("BuildClipboardPayload: %v", err)
	}
	if !payload.OK || !strings.Contains(payload.HTML, "<table border=\"1\"") || !strings.Contains(payload.HTML, "data:image/svg+xml;base64,") {
		t.Fatalf("HTML de portapapeles incompleto: %s", payload.HTML)
	}
	if strings.Contains(payload.HTML, "mySecretPass123") || strings.Contains(payload.Markdown, "mySecretPass123") {
		t.Fatal("el portapapeles NO debe filtrar secretos sin redactar")
	}
	if !strings.Contains(payload.Markdown, "| Severidad | Módulo | Ubicación |") {
		t.Fatalf("Markdown sintetizado no incluye la tabla GFM: %s", payload.Markdown)
	}
}

func TestExportReportStandaloneHTML_PreviewModeRehydratesCanvasAndConditionalMermaid(t *testing.T) {
	ctx := context.Background()
	env := sampleEnvelope()

	htmlBytes, err := ExportReportStandaloneHTML(ctx, env, func(_ context.Context, docID, blockID string) (string, bool) {
		return `<div id="sim-canvas">Simulador Offline password=secret999</div>`, docID == "r_share01" && blockID == "b_1"
	})
	if err != nil {
		t.Fatalf("ExportReportStandaloneHTML: %v", err)
	}
	htmlStr := string(htmlBytes)
	if !strings.Contains(htmlStr, `data-dx-mode="preview"`) {
		t.Fatal("el bundle HTML debe activar data-dx-mode=\"preview\"")
	}
	if !strings.Contains(htmlStr, "sim-canvas") || strings.Contains(htmlStr, `"/canvas/r_share01/b_1"`) {
		t.Fatal("el bloque <dx-free-canvas> debía rehidratarse en html y eliminar src")
	}
	if strings.Contains(htmlStr, "secret999") || strings.Contains(htmlStr, "mySecretPass123") {
		t.Fatal("secretos no fueron redactados en el bundle HTML")
	}
	if strings.Contains(htmlStr, "mermaidAPI") {
		t.Fatal("NO debía incrustar mermaid.min.js cuando ningún diagrama tiene kind == 'mermaid'")
	}

	// Validar que el bundle IIFE generado desde ui/components/*.js tenga sintaxis JS 100% válida.
	if nodeBin, lookErr := exec.LookPath("node"); lookErr == nil {
		sIdx := strings.Index(htmlStr, "<script>\n")
		eIdx := strings.LastIndex(htmlStr, "\n  </script>")
		if sIdx < 0 || eIdx <= sIdx {
			t.Fatal("no se encontró bloque <script> autónomo en el bundle HTML")
		}
		scriptBody := htmlStr[sIdx+len("<script>\n") : eIdx]
		jsTmp := filepath.Join(t.TempDir(), "bundle-check.js")
		if err := os.WriteFile(jsTmp, []byte(scriptBody), 0o644); err != nil {
			t.Fatal(err)
		}
		if out, cErr := exec.Command(nodeBin, "--check", jsTmp).CombinedOutput(); cErr != nil {
			t.Fatalf("el bundle JS autónomo contiene errores de sintaxis: %v\n%s", cErr, string(out))
		}
	}

	// Ahora agregamos un diagrama kind: "mermaid" y comprobamos que sí se incrusta.
	envWithMermaid, _ := contract.CloneEnvelope(env)
	envWithMermaid.Report.Blocks = append(envWithMermaid.Report.Blocks, map[string]any{
		"t":    "diagram",
		"kind": "mermaid",
		"src":  "pie title Distribución\n  \"Cache\" : 85\n  \"Miss\" : 15",
	})
	htmlMermaid, err := ExportReportStandaloneHTML(ctx, envWithMermaid, nil)
	if err != nil {
		t.Fatalf("ExportReportStandaloneHTML con mermaid: %v", err)
	}
	if len(htmlMermaid) <= len(htmlBytes)+50000 {
		t.Fatalf("esperaba mermaid.min.js incrustado cuando existe kind == 'mermaid' (len=%d vs %d)", len(htmlMermaid), len(htmlBytes))
	}
}

func TestExportCanvasPPTXAndStandaloneZIP_ContainmentAndMP4(t *testing.T) {
	ctx := context.Background()
	canvasDir := t.TempDir()
	projDir := filepath.Join(canvasDir, "project")
	if err := os.MkdirAll(projDir, 0o755); err != nil {
		t.Fatal(err)
	}
	manifest := `{
		"title": "Lienzo Split Rail",
		"pages": [{"id": "v1", "name": "v1 · Split Rail"}],
		"order": ["SplitRail.dc.html"],
		"boards": {
			"SplitRail.dc.html": {"x": 0, "y": 0, "w": 1280, "h": 800, "title": "Propuesta Split", "page": "v1", "is_interactive": true}
		}
	}`
	if err := os.WriteFile(filepath.Join(projDir, "canvas.json"), []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(projDir, "SplitRail.dc.html"), []byte(`<!doctype html><html><body><h1>HUD</h1><video src="./hud.mp4"></video></body></html>`), 0o644); err != nil {
		t.Fatal(err)
	}
	mp4Payload := []byte("00000018ftypmp42HUD_DEMO_VIDEO")
	if err := os.WriteFile(filepath.Join(projDir, "hud.mp4"), mp4Payload, 0o644); err != nil {
		t.Fatal(err)
	}
	// Archivo sensible .env que JAMÁS debe incluirse en ZIP ni PPTX.
	if err := os.WriteFile(filepath.Join(canvasDir, ".env"), []byte("API_KEY=topsecret"), 0o644); err != nil {
		t.Fatal(err)
	}

	dc := &store.DesignCanvas{
		ProjectKey: "genius-code-cli",
		CanvasID:   "mejoras-tui-rendimiento",
		Title:      "Mejoras TUI",
		DirPath:    canvasDir,
		EntryJSON:  "project/canvas.json",
	}
	anns := []store.CanvasAnnotation{
		{
			ID:        "ann_1",
			BoardFile: "SplitRail.dc.html",
			Kind:      "highlight",
			Geometry:  map[string]any{"points": []any{[]any{0.1, 0.2}, []any{0.4, 0.25}}},
			Comment:   "Alinear margen derecho token=secretoABC",
			Status:    "open",
		},
	}

	pptxOut, err := ExportCanvasPPTX(ctx, dc, anns)
	if err != nil {
		t.Fatalf("ExportCanvasPPTX: %v", err)
	}
	pptxEntries := assertValidXMLZip(t, pptxOut)
	hasVideoInPPTX := false
	for k, v := range pptxEntries {
		if strings.HasSuffix(k, ".mp4") && bytes.Equal(v, mp4Payload) {
			hasVideoInPPTX = true
		}
		if strings.Contains(string(v), "topsecret") || strings.Contains(string(v), "secretoABC") {
			t.Fatalf("secreto filtrado en entrada PPTX %s", k)
		}
	}
	if !hasVideoInPPTX {
		t.Fatal("ExportCanvasPPTX debía incrustar hud.mp4")
	}

	zipOut, err := ExportCanvasStandaloneZIP(ctx, dc, anns)
	if err != nil {
		t.Fatalf("ExportCanvasStandaloneZIP: %v", err)
	}
	zr, err := zip.NewReader(bytes.NewReader(zipOut), int64(len(zipOut)))
	if err != nil {
		t.Fatalf("ZIP de lienzo inválido: %v", err)
	}
	seenFiles := map[string]bool{}
	for _, f := range zr.File {
		seenFiles[f.Name] = true
		if strings.Contains(f.Name, ".env") {
			t.Fatalf(".env bloqueado no debía empaquetarse en el ZIP: %s", f.Name)
		}
	}
	for _, want := range []string{"index.html", "annotations.json", "canvas/project/canvas.json", "canvas/project/SplitRail.dc.html", "canvas/project/hud.mp4"} {
		if !seenFiles[want] {
			t.Fatalf("falta archivo esperado %s en el ZIP del lienzo (vistos=%v)", want, seenFiles)
		}
	}
}
