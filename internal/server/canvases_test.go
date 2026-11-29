package server

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"dioptra/internal/mcpserver"
	"dioptra/internal/store"
)

func TestDesignCanvasHTTP_SecurityAndMCPFlow(t *testing.T) {
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatalf("store.Open: %v", err)
	}
	defer st.Close()

	canvasRoot := t.TempDir()
	projDir := filepath.Join(canvasRoot, "project")
	if err := os.MkdirAll(projDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(projDir, "canvas.json"), []byte(`{
		"title":"Tsugi Test",
		"pages":[{"id":"v3","name":"v3"}],
		"boards":{"Hero.dc.html":{"x":0,"y":0,"w":390,"h":844,"title":"Hero","page":"v3","is_interactive":true}}
	}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(projDir, "Hero.dc.html"), []byte(`<!doctype html><html><body><button class="cta">Reservar</button></body></html>`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(canvasRoot, ".env"), []byte("SECRET=supersecret"), 0o644); err != nil {
		t.Fatal(err)
	}

	srv := New(Options{Store: st, BaseURL: "http://127.0.0.1:7474"})
	ts := httptest.NewServer(srv)
	defer ts.Close()
	bridge := &mcpserver.HTTPBridgeBackend{BaseURL: ts.URL, Client: ts.Client()}
	ctx := context.Background()

	// 1. Registrar lienzo vía MCP bridge.
	regOut, err := bridge.CanvasRegister(ctx, mcpserver.CanvasRegisterInput{
		Project:  "tsugi",
		CanvasID: "tsugi-mvp",
		Title:    "Tsugi MVP",
		DirPath:  canvasRoot,
	})
	if err != nil || !regOut.OK {
		t.Fatalf("CanvasRegister: %v %+v", err, regOut)
	}

	// 2. Servir pantalla .dc.html: verifica DesignCanvasCSP e inyección en vuelo de dxProbePoint (sin mutar disco).
	req := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:7474/canvases/tsugi/tsugi-mvp/project/Hero.dc.html", nil)
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("asset status=%d body=%s", rec.Code, rec.Body.String())
	}
	if gotCSP := rec.Header().Get("Content-Security-Policy"); gotCSP != DesignCanvasCSP {
		t.Fatalf("CSP inesperada: %q", gotCSP)
	}
	if !strings.Contains(DesignCanvasCSP, "https://fonts.googleapis.com") || !strings.Contains(DesignCanvasCSP, "https://fonts.gstatic.com") || !strings.Contains(DesignCanvasCSP, "connect-src 'none'") {
		t.Fatalf("DesignCanvasCSP debe permitir Google Fonts y mantener connect-src 'none': %q", DesignCanvasCSP)
	}
	if !strings.Contains(rec.Body.String(), "dxProbePoint") {
		t.Fatalf("faltó sonda de solo lectura dxProbePoint en respuesta HTML")
	}
	onDisk, _ := os.ReadFile(filepath.Join(projDir, "Hero.dc.html"))
	if strings.Contains(string(onDisk), "dxProbePoint") {
		t.Fatal("el archivo en disco NO debe modificarse nunca")
	}

	// 3. Seguridad: path traversal, %2e%2e, backslash y .env bloqueados.
	for _, bad := range []string{
		"/canvases/tsugi/tsugi-mvp/.env",
		"/canvases/tsugi/tsugi-mvp/project/%2e%2e/%2e%2e/windows/win.ini",
		"/canvases/tsugi/tsugi-mvp/project/..\\..\\windows\\win.ini",
	} {
		r := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:7474"+bad, nil)
		w := httptest.NewRecorder()
		srv.ServeHTTP(w, r)
		if w.Code != http.StatusForbidden && w.Code != http.StatusNotFound && w.Code != http.StatusTemporaryRedirect && w.Code != http.StatusMovedPermanently {
			t.Fatalf("ruta %s debía bloquearse, obtuvo %d", bad, w.Code)
		}
	}
	if _, err := readContainedCanvasFile(canvasRoot, "../../windows/win.ini"); err == nil {
		t.Fatal("readContainedCanvasFile debía rechazar ..")
	}

	// 4. Seguridad: Origin: null (iframe sandboxed) NO puede crear anotaciones (403).
	annPayload := []byte(`{"pageId":"v3","boardFile":"Hero.dc.html","kind":"pin","geometry":{"x":0.5,"y":0.5},"comment":"Hola"}`)
	rNull := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:7474/api/canvases/tsugi/tsugi-mvp/annotations", bytes.NewReader(annPayload))
	rNull.Header.Set("Content-Type", "application/json")
	rNull.Header.Set("Origin", "null")
	wNull := httptest.NewRecorder()
	srv.ServeHTTP(wNull, rNull)
	if wNull.Code != http.StatusForbidden {
		t.Fatalf("Origin: null debía rechazarse con 403, obtuvo %d", wNull.Code)
	}

	// 5. Crear anotación legítima desde la UI (mismo origen), leerla vía MCP y resolverla vía MCP.
	rCreate := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:7474/api/canvases/tsugi/tsugi-mvp/annotations", bytes.NewReader(annPayload))
	rCreate.Header.Set("Content-Type", "application/json")
	rCreate.Header.Set("Origin", "http://127.0.0.1:7474")
	wCreate := httptest.NewRecorder()
	srv.ServeHTTP(wCreate, rCreate)
	if wCreate.Code != http.StatusCreated {
		t.Fatalf("create annotation status=%d body=%s", wCreate.Code, wCreate.Body.String())
	}
	var created struct {
		Annotation store.CanvasAnnotation `json:"annotation"`
	}
	if err := json.Unmarshal(wCreate.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}

	fb, err := bridge.CanvasGetFeedback(ctx, mcpserver.CanvasFeedbackInput{Project: "tsugi", CanvasID: "tsugi-mvp"})
	if err != nil || fb.Count != 1 || !strings.Contains(fb.Summary, "Hero.dc.html") {
		t.Fatalf("CanvasGetFeedback inesperado: err=%v fb=%+v", err, fb)
	}

	resOut, err := bridge.CanvasResolveFeedback(ctx, mcpserver.CanvasResolveInput{
		Project:      "tsugi",
		CanvasID:     "tsugi-mvp",
		AnnotationID: created.Annotation.ID,
		Status:       "applied",
		Note:         "Botón ajustado en Hero.dc.html:1",
	})
	if err != nil || !resOut.OK || resOut.Annotation.Status != "applied" {
		t.Fatalf("CanvasResolveFeedback falló: err=%v out=%+v", err, resOut)
	}

	// 6. Verificar manifest endpoint (baseHref bajo /canvas-assets/{clave aleatoria}/project/).
	rMan := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:7474/api/canvases/tsugi/tsugi-mvp/manifest", nil)
	wMan := httptest.NewRecorder()
	srv.ServeHTTP(wMan, rMan)
	if wMan.Code != http.StatusOK || !strings.Contains(wMan.Body.String(), `"baseHref":"/canvas-assets/`) || !strings.Contains(wMan.Body.String(), `/project/"`) {
		t.Fatalf("manifest inesperado: %d %s", wMan.Code, wMan.Body.String())
	}
}

func TestDesignCanvasHTTP_MediaRangeAndModuleCORS(t *testing.T) {
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatalf("store.Open: %v", err)
	}
	defer st.Close()

	canvasRoot := t.TempDir()
	projDir := filepath.Join(canvasRoot, "project")
	if err := os.MkdirAll(projDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(projDir, "canvas.json"), []byte(`{
		"title":"Reel 2.5D",
		"pages":[{"id":"v1","name":"v1"}],
		"boards":{"Reel.dc.html":{"x":0,"y":0,"w":540,"h":960,"title":"Reel","page":"v1","is_interactive":true}}
	}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(projDir, "Reel.dc.html"), []byte(`<!doctype html><html><body><video src="./demo.mp4"></video></body></html>`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(projDir, "scene.mjs"), []byte(`export const ok = true;`), 0o644); err != nil {
		t.Fatal(err)
	}
	fakeMp4 := []byte("0123456789ABCDEF0123456789ABCDEF")
	if err := os.WriteFile(filepath.Join(projDir, "demo.mp4"), fakeMp4, 0o644); err != nil {
		t.Fatal(err)
	}

	srv := New(Options{Store: st, BaseURL: "http://127.0.0.1:7474"})
	if _, err := srv.CanvasRegister(context.Background(), mcpserver.CanvasRegisterInput{
		Project:  "demo-project",
		CanvasID: "reel-test",
		Title:    "Reel Test",
		DirPath:  canvasRoot,
	}); err != nil {
		t.Fatalf("CanvasRegister: %v", err)
	}

	// 1. Range request (206 Partial Content) sobre MP4 local + media-src en CSP + CORS.
	reqMp4 := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:7474/canvases/demo-project/reel-test/project/demo.mp4", nil)
	reqMp4.Header.Set("Range", "bytes=0-7")
	recMp4 := httptest.NewRecorder()
	srv.ServeHTTP(recMp4, reqMp4)
	if recMp4.Code != http.StatusPartialContent {
		t.Fatalf("esperaba 206 Partial Content, obtuvo %d (%s)", recMp4.Code, recMp4.Body.String())
	}
	if got := recMp4.Body.String(); got != "01234567" {
		t.Fatalf("rango MP4 inesperado: %q", got)
	}
	if ct := recMp4.Header().Get("Content-Type"); ct != "video/mp4" {
		t.Fatalf("Content-Type MP4 inesperado: %q", ct)
	}
	if !strings.Contains(recMp4.Header().Get("Content-Security-Policy"), "media-src 'self'") {
		t.Fatalf("CSP debe incluir media-src 'self': %q", recMp4.Header().Get("Content-Security-Policy"))
	}
	if aca := recMp4.Header().Get("Access-Control-Allow-Origin"); aca != "" {
		t.Fatalf("MP4 sin Origin no debe llevar ACAO, obtuvo %q", aca)
	}

	// 2. Módulo ES local (.mjs) pedido sin Origin: se sirve, pero nunca con ACAO=*.
	reqJs := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:7474/canvases/demo-project/reel-test/project/scene.mjs", nil)
	recJs := httptest.NewRecorder()
	srv.ServeHTTP(recJs, reqJs)
	if recJs.Code != http.StatusOK || recJs.Header().Get("Access-Control-Allow-Origin") != "" {
		t.Fatalf("scene.mjs inesperado: code=%d acao=%q", recJs.Code, recJs.Header().Get("Access-Control-Allow-Origin"))
	}
}

// canvasFixtureServer registra un lienzo con pantalla HTML, módulo, fuente y video.
func canvasFixtureServer(t *testing.T) (*AppServer, *store.Store) {
	t.Helper()
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatalf("store.Open: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	root := t.TempDir()
	proj := filepath.Join(root, "project")
	if err := os.MkdirAll(proj, 0o755); err != nil {
		t.Fatal(err)
	}
	files := map[string]string{
		"canvas.json":  `{"title":"T","boards":{"Hero.dc.html":{"x":0,"y":0,"w":390,"h":844}}}`,
		"Hero.dc.html": `<!doctype html><html><body><script type="module" src="./scene.mjs"></script></body></html>`,
		"scene.mjs":    `export const ok = true;`,
		"font.woff2":   "wOF2fake",
		"demo.mp4":     "0123456789ABCDEF",
	}
	for name, body := range files {
		if err := os.WriteFile(filepath.Join(proj, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	srv := New(Options{Store: st, BaseURL: "http://127.0.0.1:7474"})
	if _, err := srv.CanvasRegister(context.Background(), mcpserver.CanvasRegisterInput{Project: "tsugi", CanvasID: "tsugi-mvp", Title: "T", DirPath: root}); err != nil {
		t.Fatalf("CanvasRegister: %v", err)
	}
	return srv, st
}

func canvasManifest(t *testing.T, srv *AppServer) map[string]any {
	t.Helper()
	r := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:7474/api/canvases/tsugi/tsugi-mvp/manifest", nil)
	w := httptest.NewRecorder()
	srv.ServeHTTP(w, r)
	if w.Code != http.StatusOK {
		t.Fatalf("manifest status=%d body=%s", w.Code, w.Body.String())
	}
	var out map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func serveCanvas(srv *AppServer, method, path string, headers map[string]string, body string) *httptest.ResponseRecorder {
	var rd *strings.Reader
	if body != "" {
		rd = strings.NewReader(body)
	}
	var r *http.Request
	if rd != nil {
		r = httptest.NewRequest(method, "http://127.0.0.1:7474"+path, rd)
		r.Header.Set("Content-Type", "application/json")
	} else {
		r = httptest.NewRequest(method, "http://127.0.0.1:7474"+path, nil)
	}
	for k, v := range headers {
		r.Header.Set(k, v)
	}
	w := httptest.NewRecorder()
	srv.ServeHTTP(w, r)
	return w
}

// S2: sin ACAO=*; solo Origin exactamente "null" (iframe sandbox) pidiendo un subrecurso por la
// ruta con clave aleatoria del lienzo recibe ACAO=null. Simula los encabezados reales del iframe.
func TestDesignCanvasHTTP_CORSOnlyForSandboxedCanvasSubresources(t *testing.T) {
	srv, _ := canvasFixtureServer(t)
	man := canvasManifest(t, srv)
	base, _ := man["baseHref"].(string)
	if !strings.HasPrefix(base, "/canvas-assets/") || !strings.HasSuffix(base, "/project/") || len(base) != len("/canvas-assets/")+32+len("/project/") {
		t.Fatalf("baseHref debe usar la clave aleatoria del lienzo: %q", base)
	}
	if c, _ := man["canvas"].(map[string]any); c["assetKey"] != nil || strings.Contains(fmt.Sprint(c), base[len("/canvas-assets/"):len("/canvas-assets/")+32]) {
		t.Fatalf("la clave no debe filtrarse en el objeto canvas: %+v", c)
	}
	list := serveCanvas(srv, http.MethodGet, "/api/canvases", nil, "")
	if strings.Contains(list.Body.String(), base[len("/canvas-assets/"):len("/canvas-assets/")+32]) {
		t.Fatal("GET /api/canvases no debe exponer la clave de assets")
	}

	iframe := map[string]string{"Sec-Fetch-Dest": "iframe", "Sec-Fetch-Mode": "navigate", "Sec-Fetch-Site": "same-origin"}
	module := map[string]string{"Origin": "null", "Sec-Fetch-Dest": "script", "Sec-Fetch-Mode": "cors", "Sec-Fetch-Site": "cross-site"}
	font := map[string]string{"Origin": "null", "Sec-Fetch-Dest": "font", "Sec-Fetch-Mode": "cors", "Sec-Fetch-Site": "cross-site"}

	// La pantalla carga en su iframe sandbox y luego sus módulos y fuentes con Origin null.
	if w := serveCanvas(srv, http.MethodGet, base+"Hero.dc.html", iframe, ""); w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "dxProbePoint") || w.Header().Get("Access-Control-Allow-Origin") != "" {
		t.Fatalf("pantalla por baseHref: code=%d acao=%q", w.Code, w.Header().Get("Access-Control-Allow-Origin"))
	}
	for _, tc := range []struct {
		name, file string
		h          map[string]string
	}{{"módulo", "scene.mjs", module}, {"fuente", "font.woff2", font}, {"video", "demo.mp4", map[string]string{"Origin": "null", "Sec-Fetch-Dest": "video"}}} {
		w := serveCanvas(srv, http.MethodGet, base+tc.file, tc.h, "")
		if w.Code != http.StatusOK || w.Header().Get("Access-Control-Allow-Origin") != "null" {
			t.Fatalf("%s desde iframe sandbox: code=%d acao=%q", tc.name, w.Code, w.Header().Get("Access-Control-Allow-Origin"))
		}
		if v := w.Header().Values("Vary"); !strings.Contains(strings.Join(v, ","), "Origin") {
			t.Fatalf("%s debe declarar Vary: Origin, got %v", tc.name, v)
		}
	}

	none := []struct {
		name, path string
		h          map[string]string
	}{
		{"origen real ajeno", base + "scene.mjs", map[string]string{"Origin": "https://evil.example", "Sec-Fetch-Dest": "script", "Sec-Fetch-Mode": "cors"}},
		{"sin Origin", base + "scene.mjs", nil},
		{"Origin null con fetch()/XHR (dest empty)", base + "scene.mjs", map[string]string{"Origin": "null", "Sec-Fetch-Dest": "empty", "Sec-Fetch-Mode": "cors"}},
		{"Origin null por la ruta legacy sin clave", "/canvases/tsugi/tsugi-mvp/project/scene.mjs", module},
		{"Origin NULL (no exacto)", base + "scene.mjs", map[string]string{"Origin": "NULL", "Sec-Fetch-Dest": "script"}},
		{"Origin null sobre HTML", base + "Hero.dc.html", module},
	}
	for _, tc := range none {
		w := serveCanvas(srv, http.MethodGet, tc.path, tc.h, "")
		if w.Code != http.StatusOK {
			t.Fatalf("%s: el recurso debe seguir sirviéndose (code=%d)", tc.name, w.Code)
		}
		if acao := w.Header().Get("Access-Control-Allow-Origin"); acao != "" {
			t.Fatalf("%s: no debe llevar ACAO, obtuvo %q", tc.name, acao)
		}
	}

	// Clave inexistente o mal formada: 404; traversal bajo la clave: bloqueado.
	for _, bad := range []string{"/canvas-assets/00000000000000000000000000000000/project/scene.mjs", "/canvas-assets/nope/project/scene.mjs"} {
		if w := serveCanvas(srv, http.MethodGet, bad, module, ""); w.Code != http.StatusNotFound {
			t.Fatalf("%s: esperaba 404, obtuvo %d", bad, w.Code)
		}
	}
	if w := serveCanvas(srv, http.MethodGet, base+"%2e%2e/%2e%2e/secret", module, ""); w.Code == http.StatusOK {
		t.Fatalf("traversal bajo /canvas-assets debe bloquearse, obtuvo %d", w.Code)
	}
}

// S4: intent, filtro, lote, entregas, manifiesto y SSE canvas_handoff_updated.
func TestDesignCanvasHTTP_IntentBatchResolveAndHandoffs(t *testing.T) {
	srv, _ := canvasFixtureServer(t)
	ts := httptest.NewServer(srv)
	defer ts.Close()
	bridge := &mcpserver.HTTPBridgeBackend{BaseURL: ts.URL, Client: ts.Client()}
	ctx := context.Background()
	same := map[string]string{"Origin": "http://127.0.0.1:7474"}

	ids := []string{}
	for _, it := range []string{"directive", "question", ""} {
		w := serveCanvas(srv, http.MethodPost, "/api/canvases/tsugi/tsugi-mvp/annotations", same,
			`{"boardFile":"Hero.dc.html","kind":"pin","geometry":{"x":0.5,"y":0.5},"comment":"c `+it+`","intent":"`+it+`"}`)
		if w.Code != http.StatusCreated {
			t.Fatalf("crear intent=%q: %d %s", it, w.Code, w.Body.String())
		}
		var out struct {
			Annotation store.CanvasAnnotation `json:"annotation"`
		}
		_ = json.Unmarshal(w.Body.Bytes(), &out)
		want := it
		if want == "" {
			want = "change"
		}
		if out.Annotation.Intent != want {
			t.Fatalf("intent esperado %q, got %q", want, out.Annotation.Intent)
		}
		ids = append(ids, out.Annotation.ID)
	}
	if w := serveCanvas(srv, http.MethodPost, "/api/canvases/tsugi/tsugi-mvp/annotations", same,
		`{"boardFile":"Hero.dc.html","kind":"pin","comment":"x","intent":"orden"}`); w.Code != http.StatusBadRequest {
		t.Fatalf("intent inválido debe dar 400, obtuvo %d", w.Code)
	}
	w := serveCanvas(srv, http.MethodGet, "/api/canvases/tsugi/tsugi-mvp/annotations?status=all&intent=question", nil, "")
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"count":1`) || !strings.Contains(w.Body.String(), `"intent":"question"`) {
		t.Fatalf("filtro ?intent=question: %d %s", w.Code, w.Body.String())
	}
	if fb, err := bridge.CanvasGetFeedback(ctx, mcpserver.CanvasFeedbackInput{Project: "tsugi", CanvasID: "tsugi-mvp", Intent: "directive"}); err != nil || fb.Count != 1 || fb.Annotations[0].Intent != "directive" || !strings.Contains(fb.Summary, "directive") {
		t.Fatalf("feedback por intent vía MCP: %+v err=%v", fb, err)
	}

	// PATCH con intent y edición bloqueada tras aplicar.
	if w := serveCanvas(srv, http.MethodPatch, "/api/canvases/tsugi/tsugi-mvp/annotations/"+ids[2], same, `{"intent":"note"}`); w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"intent":"note"`) {
		t.Fatalf("PATCH intent: %d %s", w.Code, w.Body.String())
	}

	// Nota > 500 por MCP: rechazo sin cambios.
	if _, err := bridge.CanvasResolveFeedback(ctx, mcpserver.CanvasResolveInput{Project: "tsugi", CanvasID: "tsugi-mvp", IDs: ids[:2], Note: strings.Repeat("x", 501)}); err == nil {
		t.Fatal("nota de 501 caracteres debe rechazarse")
	}
	// Lote por MCP (ids[] + annotation_id legacy) con un id desconocido.
	res, err := bridge.CanvasResolveFeedback(ctx, mcpserver.CanvasResolveInput{Project: "tsugi", CanvasID: "tsugi-mvp", AnnotationID: ids[0], IDs: []string{ids[1], "ann_nope"}, Note: "Hecho\nen Hero.dc.html:1"})
	if err != nil || !res.OK || res.Count != 2 || len(res.Unknown) != 1 || res.Annotation.ID != ids[0] {
		t.Fatalf("resolver en lote: %+v err=%v", res, err)
	}
	for _, a := range res.Annotations {
		if a.Status != "applied" || a.ResolutionNote != "Hecho en Hero.dc.html:1" || a.ResolvedBy != "agente" || a.ResolvedAt == "" {
			t.Fatalf("anotación resuelta inesperada: %+v", a)
		}
	}
	if w := serveCanvas(srv, http.MethodPatch, "/api/canvases/tsugi/tsugi-mvp/annotations/"+ids[0], same, `{"comment":"otro texto"}`); w.Code != http.StatusBadRequest {
		t.Fatalf("editar texto aplicado debe dar 400, obtuvo %d", w.Code)
	}
	// Solo ids desconocidos: 404 por HTTP y error por MCP.
	if _, err := bridge.CanvasResolveFeedback(ctx, mcpserver.CanvasResolveInput{Project: "tsugi", CanvasID: "tsugi-mvp", AnnotationID: "ann_nope"}); err == nil {
		t.Fatal("resolver solo ids desconocidos debe fallar")
	}
	if w := serveCanvas(srv, http.MethodPost, "/api/canvases/tsugi/tsugi-mvp/annotations/resolve", same, `{"ids":["ann_nope"],"status":"resolved"}`); w.Code != http.StatusNotFound {
		t.Fatalf("lote solo desconocidos: esperaba 404, obtuvo %d", w.Code)
	}
	// Reabrir por HTTP en lote borra la nota.
	w = serveCanvas(srv, http.MethodPost, "/api/canvases/tsugi/tsugi-mvp/annotations/resolve", same, `{"ids":["`+ids[0]+`"],"status":"open"}`)
	if w.Code != http.StatusOK || strings.Contains(w.Body.String(), "resolutionNote") {
		t.Fatalf("reabrir en lote: %d %s", w.Code, w.Body.String())
	}

	// Entregas.
	before := len(srv.hub.history)
	ho, err := bridge.CanvasHandoff(ctx, mcpserver.CanvasHandoffInput{Project: "tsugi", CanvasID: "tsugi-mvp", BoardFile: "Hero.dc.html", Status: "implemented", Note: "Listo", PreviewURL: "http://localhost:5173/hero"})
	if err != nil || !ho.OK || ho.Handoff.Status != "implemented" || ho.Handoff.PreviewURL != "http://localhost:5173/hero" {
		t.Fatalf("canvas_handoff vía MCP: %+v err=%v", ho, err)
	}
	var sawEvent bool
	for _, ev := range srv.hub.history[before:] {
		if ev.Name == "canvas_handoff_updated" && strings.Contains(string(ev.Data), `"boardFile":"Hero.dc.html"`) && strings.Contains(string(ev.Data), `"status":"implemented"`) {
			sawEvent = true
		}
	}
	if !sawEvent {
		t.Fatal("faltaba el evento SSE canvas_handoff_updated")
	}
	for _, body := range []string{
		`{"board_file":"Hero.dc.html","status":"sent","preview_url":"https://evil.example/"}`,
		`{"board_file":"Hero.dc.html","status":"sent","preview_url":"http://user:pw@localhost/"}`,
		`{"board_file":"Hero.dc.html","status":"done"}`,
		`{"board_file":"../x.html","status":"sent"}`,
	} {
		if w := serveCanvas(srv, http.MethodPut, "/api/canvases/tsugi/tsugi-mvp/handoffs", same, body); w.Code != http.StatusBadRequest {
			t.Fatalf("PUT inválido %s: esperaba 400, obtuvo %d %s", body, w.Code, w.Body.String())
		}
	}
	if w := serveCanvas(srv, http.MethodPut, "/api/canvases/tsugi/nope/handoffs", same, `{"board_file":"Hero.dc.html","status":"sent"}`); w.Code != http.StatusNotFound {
		t.Fatalf("lienzo inexistente: esperaba 404, obtuvo %d", w.Code)
	}
	w = serveCanvas(srv, http.MethodPut, "/api/canvases/tsugi/tsugi-mvp/handoffs", same, `{"board_file":"Hero.dc.html","status":"sent","part_id":"cta1","note":"Solo el CTA"}`)
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"partId":"cta1"`) {
		t.Fatalf("PUT parte: %d %s", w.Code, w.Body.String())
	}
	w = serveCanvas(srv, http.MethodGet, "/api/canvases/tsugi/tsugi-mvp/handoffs", nil, "")
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"count":2`) || !strings.Contains(w.Body.String(), `"previewUrl":"http://localhost:5173/hero"`) {
		t.Fatalf("GET handoffs: %d %s", w.Code, w.Body.String())
	}
	man := canvasManifest(t, srv)
	hs, _ := man["handoffs"].([]any)
	c, _ := man["canvas"].(map[string]any)
	if len(hs) != 2 || c["chosenBoard"] != "Hero.dc.html" {
		t.Fatalf("manifest debe incluir entregas y chosenBoard: handoffs=%v canvas=%v", hs, c)
	}
}

// Una pantalla abierta directamente en una pestaña («Abrir») corre con origen opaco gracias a la
// directiva sandbox de la CSP; sigue cargando como iframe y como pestaña, y sus subrecursos por
// la ruta con clave reciben ACAO null.
func TestDesignCanvasCSP_SandboxedDirectTab(t *testing.T) {
	if !strings.Contains(DesignCanvasCSP, "sandbox allow-scripts") || strings.Contains(DesignCanvasCSP, "allow-same-origin") {
		t.Fatalf("DesignCanvasCSP debe incluir sandbox allow-scripts sin allow-same-origin: %q", DesignCanvasCSP)
	}
	srv, _ := canvasFixtureServer(t)
	base, _ := canvasManifest(t, srv)["baseHref"].(string)
	for _, tc := range []struct {
		name string
		h    map[string]string
	}{
		{"iframe", map[string]string{"Sec-Fetch-Dest": "iframe", "Sec-Fetch-Mode": "navigate", "Sec-Fetch-Site": "same-origin"}},
		{"pestaña directa", map[string]string{"Sec-Fetch-Dest": "document", "Sec-Fetch-Mode": "navigate", "Sec-Fetch-Site": "same-origin", "Sec-Fetch-User": "?1"}},
	} {
		w := serveCanvas(srv, http.MethodGet, base+"Hero.dc.html", tc.h, "")
		if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "dxProbePoint") || !strings.Contains(w.Body.String(), "scene.mjs") {
			t.Fatalf("%s: code=%d", tc.name, w.Code)
		}
		if csp := w.Header().Get("Content-Security-Policy"); !strings.Contains(csp, "sandbox allow-scripts") {
			t.Fatalf("%s: la pantalla debe llevar CSP sandbox, got %q", tc.name, csp)
		}
	}
	// Desde la pestaña sandbox (origen null) el módulo y la fuente siguen cargando.
	for _, f := range []struct{ file, dest string }{{"scene.mjs", "script"}, {"font.woff2", "font"}} {
		w := serveCanvas(srv, http.MethodGet, base+f.file, map[string]string{"Origin": "null", "Sec-Fetch-Dest": f.dest, "Sec-Fetch-Mode": "cors", "Sec-Fetch-Site": "cross-site"}, "")
		if w.Code != http.StatusOK || w.Header().Get("Access-Control-Allow-Origin") != "null" {
			t.Fatalf("%s desde pestaña sandbox: code=%d acao=%q", f.file, w.Code, w.Header().Get("Access-Control-Allow-Origin"))
		}
	}
}

// Filas anteriores a v9 reabiertas pueden conservar una nota vieja: el resumen solo la imprime
// cuando la anotación no está abierta.
func TestFormatAnnotationsSummary_NoteOnlyWhenNotOpen(t *testing.T) {
	list := []store.CanvasAnnotation{
		{ID: "a1", BoardFile: "Hero.dc.html", Kind: "pin", Status: "open", Comment: "abierta", ResolutionNote: "nota vieja"},
		{ID: "a2", BoardFile: "Hero.dc.html", Kind: "pin", Status: "applied", Comment: "aplicada", ResolutionNote: "hecho"},
		{ID: "a3", BoardFile: "Hero.dc.html", Kind: "pin", Status: "resolved", Comment: "resuelta", ResolutionNote: "ok"},
	}
	got := formatAnnotationsSummary(list)
	lines := strings.Split(got, "\n")
	if len(lines) != 3 {
		t.Fatalf("resumen inesperado:\n%s", got)
	}
	if strings.Contains(lines[0], "nota") {
		t.Fatalf("una anotación abierta no debe mostrar nota: %q", lines[0])
	}
	if !strings.HasSuffix(lines[1], " (nota: hecho)") || !strings.HasSuffix(lines[2], " (nota: ok)") {
		t.Fatalf("applied/resolved deben mostrar su nota:\n%s", got)
	}
}

// Matriz CORS de assets del lienzo (verificador de 67f43f7).
func TestCanvasAssetCORS_Matrix(t *testing.T) {
	srv, _ := canvasFixtureServer(t)
	base, _ := canvasManifest(t, srv)["baseHref"].(string)
	legacy := "/canvases/tsugi/tsugi-mvp/project/"
	cases := []struct {
		name, path string
		h          map[string]string
		code       int
		acao       string
	}{
		{"null+script", base + "scene.mjs", map[string]string{"Origin": "null", "Sec-Fetch-Dest": "script"}, 200, "null"},
		{"null+font", base + "font.woff2", map[string]string{"Origin": "null", "Sec-Fetch-Dest": "font"}, 200, "null"},
		{"null+style", base + "scene.mjs", map[string]string{"Origin": "null", "Sec-Fetch-Dest": "style"}, 200, "null"},
		{"null sin Sec-Fetch-Dest", base + "scene.mjs", map[string]string{"Origin": "null"}, 200, "null"},
		{"null+empty", base + "scene.mjs", map[string]string{"Origin": "null", "Sec-Fetch-Dest": "empty"}, 200, ""},
		{"null+iframe", base + "scene.mjs", map[string]string{"Origin": "null", "Sec-Fetch-Dest": "iframe"}, 200, ""},
		{"null+document", base + "scene.mjs", map[string]string{"Origin": "null", "Sec-Fetch-Dest": "document"}, 200, ""},
		{"null sobre .html", base + "Hero.dc.html", map[string]string{"Origin": "null", "Sec-Fetch-Dest": "script"}, 200, ""},
		{"origen real", base + "scene.mjs", map[string]string{"Origin": "https://evil.example", "Sec-Fetch-Dest": "script"}, 200, ""},
		{"origen propio", base + "scene.mjs", map[string]string{"Origin": "http://127.0.0.1:7474", "Sec-Fetch-Dest": "script"}, 200, ""},
		{"legacy null+script", legacy + "scene.mjs", map[string]string{"Origin": "null", "Sec-Fetch-Dest": "script"}, 200, ""},
		{"legacy null+font", legacy + "font.woff2", map[string]string{"Origin": "null", "Sec-Fetch-Dest": "font"}, 200, ""},
		{"clave desconocida", "/canvas-assets/ffffffffffffffffffffffffffffffff/project/scene.mjs", map[string]string{"Origin": "null", "Sec-Fetch-Dest": "script"}, 404, ""},
	}
	for _, tc := range cases {
		w := serveCanvas(srv, http.MethodGet, tc.path, tc.h, "")
		if w.Code != tc.code || w.Header().Get("Access-Control-Allow-Origin") != tc.acao {
			t.Errorf("%s: code=%d acao=%q, esperaba %d %q", tc.name, w.Code, w.Header().Get("Access-Control-Allow-Origin"), tc.code, tc.acao)
		}
	}
}

func jsonString(s string) string {
	b, _ := json.Marshal(s)
	return string(b)
}

// Los cuerpos de error HTTP no exponen texto interno envuelto (p. ej. "sql: no rows in result set").
func TestDesignCanvasHTTP_ErrorBodiesHideInternalText(t *testing.T) {
	srv, _ := canvasFixtureServer(t)
	same := map[string]string{"Origin": "http://127.0.0.1:7474"}
	cases := []struct {
		name, method, path, body string
		code                     int
		want                     string
	}{
		{"resolver solo ids desconocidos", http.MethodPost, "/api/canvases/tsugi/tsugi-mvp/annotations/resolve", `{"ids":["ann_nope"],"status":"resolved"}`, 404, "anotaciones no encontradas: ann_nope"},
		{"resolver en lienzo inexistente", http.MethodPost, "/api/canvases/tsugi/nope/annotations/resolve", `{"ids":["ann_nope"],"status":"resolved"}`, 404, "lienzo no encontrado (tsugi/nope)"},
		{"entrega en lienzo inexistente", http.MethodPut, "/api/canvases/tsugi/nope/handoffs", `{"board_file":"Hero.dc.html","status":"sent"}`, 404, "lienzo no encontrado (tsugi/nope)"},
		{"registrar dir inexistente", http.MethodPost, "/api/canvases/register", `{"project":"tsugi","canvas_id":"x","dir_path":` + jsonString(filepath.Join(t.TempDir(), "nope")) + `}`, 400, "dir_path"},
	}
	for _, tc := range cases {
		w := serveCanvas(srv, tc.method, tc.path, same, tc.body)
		var out struct {
			Error string `json:"error"`
		}
		_ = json.Unmarshal(w.Body.Bytes(), &out)
		if w.Code != tc.code || !strings.Contains(out.Error, tc.want) {
			t.Errorf("%s: code=%d body=%s, esperaba %d con %q", tc.name, w.Code, w.Body.String(), tc.code, tc.want)
		}
		if strings.Contains(w.Body.String(), "sql:") || strings.Contains(w.Body.String(), "no rows") {
			t.Errorf("%s: el cuerpo expone texto interno: %s", tc.name, w.Body.String())
		}
	}
}
