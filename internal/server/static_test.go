package server_test

import (
	"io"
	"io/fs"
	"net/http"
	"regexp"
	"strings"
	"testing"

	"dioptra/internal/layoutagent"
	"dioptra/ui"
)

func readUIAsset(t *testing.T, name string) string {
	t.Helper()
	b, err := fs.ReadFile(ui.Assets, name)
	if err != nil {
		t.Fatalf("fs.ReadFile(%s): %v", name, err)
	}
	return string(b)
}

// v1.4.0 S1/S5: el helper de escrituras vive en components/dx-fetch.js (embebido por
// components/*.js) y todos los módulos que escriben lo importan de ahí.
func TestUIAssets_DxFetchHelperModule(t *testing.T) {
	fetchJS := readUIAsset(t, "components/dx-fetch.js")
	for _, want := range []string{"export function dxFetchWrite(", "export function dxLocalToken(", "X-Dioptra-Token", `meta[name="dioptra-token"]`} {
		if !strings.Contains(fetchJS, want) {
			t.Fatalf("dx-fetch.js sin %q", want)
		}
	}
	importers := map[string]string{
		"app.js":                         "from './components/dx-fetch.js'",
		"components/dx-share-menu.js":    "from './dx-fetch.js'",
		"components/dx-design-canvas.js": "from './dx-fetch.js'",
	}
	for file, want := range importers {
		src := readUIAsset(t, file)
		if !strings.Contains(src, want) {
			t.Fatalf("%s no importa dxFetchWrite de dx-fetch.js", file)
		}
		if strings.Contains(src, "function dxFetchWrite") {
			t.Fatalf("%s redefine dxFetchWrite", file)
		}
	}
	// Ninguna escritura de la UI usa fetch() directo con método de escritura.
	direct := regexp.MustCompile(`fetch\([^)]*method:\s*'(POST|PUT|PATCH|DELETE)'`)
	for _, file := range []string{"app.js", "components/dx-share-menu.js", "components/dx-design-canvas.js"} {
		if direct.MatchString(readUIAsset(t, file)) {
			t.Fatalf("%s escribe con fetch() directo en vez de dxFetchWrite", file)
		}
	}

	ts, _ := setupTestServer(t, layoutagent.Config{})
	resp, err := http.Get(ts.URL + "/components/dx-fetch.js")
	if err != nil {
		t.Fatalf("GET dx-fetch.js: %v", err)
	}
	body, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK || !strings.Contains(resp.Header.Get("Content-Type"), "javascript") {
		t.Fatalf("dx-fetch.js: %d %q", resp.StatusCode, resp.Header.Get("Content-Type"))
	}
	if !strings.Contains(string(body), "dxFetchWrite") {
		t.Fatal("dx-fetch.js servido sin dxFetchWrite")
	}
}

// v1.4.0 S5: el lienzo usa la intención, el lote, las entregas y baseHref del manifiesto.
func TestUIAssets_DesignCanvasFlow(t *testing.T) {
	canvas := readUIAsset(t, "components/dx-design-canvas.js")
	for _, want := range []string{
		"intent: this._draftIntent",                       // la intención viaja al crear
		"'Directiva'", "'Pregunta'", "'Cambio'", "'Nota'", // selector en español
		"['resolved', 'Resueltos']", // filtro Resueltos
		"/annotations/resolve",      // lote
		"maxlength: String(RESOLUTION_NOTE_LIMIT)",
		"const RESOLUTION_NOTE_LIMIT = 500;",
		"dc-res-badge",           // nota junto al pin
		"canvas_handoff_updated", // SSE de entregas
		"data.handoffs",          // manifiesto
		"'Comparar'",
		"allow-scripts allow-same-origin allow-forms allow-popups",
		"this._baseHref",
	} {
		if !strings.Contains(canvas, want) {
			t.Fatalf("dx-design-canvas.js sin %q", want)
		}
	}
	// Las URLs de pantallas salen de baseHref (/canvas-assets/{clave}/): nunca /canvases/ armado a mano.
	legacy := regexp.MustCompile("[`'\"]/canvases/")
	if legacy.MatchString(canvas) {
		t.Fatal("dx-design-canvas.js construye URLs /canvases/ en vez de usar baseHref")
	}
	if strings.Contains(canvas, ".style.cssText") || strings.Contains(canvas, "setAttribute('style'") {
		t.Fatal("dx-design-canvas.js escribe estilos inline")
	}

	app := readUIAsset(t, "app.js")
	if strings.Count(app, "canvas_handoff_updated") < 3 {
		t.Fatal("app.js no reenvía canvas_handoff_updated (SSE y multi-pestaña)")
	}
}
