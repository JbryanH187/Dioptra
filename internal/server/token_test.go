package server_test

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"dioptra/internal/server"
	"dioptra/internal/store"
)

const testToken = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"

func setupTokenServer(t *testing.T, token string) *httptest.Server {
	t.Helper()
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatalf("store.Open: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	ts := httptest.NewServer(server.New(server.Options{Store: st, BaseURL: "http://127.0.0.1:7474", Token: token}))
	t.Cleanup(ts.Close)
	return ts
}

func doTok(t *testing.T, method, url, body string, headers map[string]string) (int, string, http.Header) {
	t.Helper()
	req, _ := http.NewRequest(method, url, strings.NewReader(body))
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("%s %s: %v", method, url, err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(b), resp.Header
}

func reportCount(t *testing.T, baseURL string) int {
	t.Helper()
	code, body, _ := doTok(t, http.MethodGet, baseURL+"/api/reports", "", nil)
	if code != http.StatusOK {
		t.Fatalf("GET /api/reports sin token: esperaba 200, obtuvo %d (%s)", code, body)
	}
	var out struct {
		Items []json.RawMessage `json:"items"`
	}
	_ = json.Unmarshal([]byte(body), &out)
	return len(out.Items)
}

func checklistDone(t *testing.T, baseURL, id string) bool {
	t.Helper()
	code, body, _ := doTok(t, http.MethodGet, baseURL+"/api/reports/"+id+"/state", "", nil)
	if code != http.StatusOK {
		t.Fatalf("GET state sin token: esperaba 200, obtuvo %d (%s)", code, body)
	}
	var st struct {
		Checklists []struct {
			Done bool `json:"done"`
		} `json:"checklists"`
	}
	_ = json.Unmarshal([]byte(body), &st)
	if len(st.Checklists) == 0 {
		t.Fatalf("reporte sin casillas: %s", body)
	}
	return st.Checklists[0].Done
}

// TestToken_WritesRequireToken (S1): con token configurado, toda escritura sin
// token o con token incorrecto responde 401 sin efectos; con el token correcto
// (cabecera X-Dioptra-Token o Authorization: Bearer) funciona.
func TestToken_WritesRequireToken(t *testing.T) {
	ts := setupTokenServer(t, testToken)
	good := map[string]string{"X-Dioptra-Token": testToken}
	pub := `{"title":"Tok","project":"tok","markdown":"# Tok\n\n- [ ] Aprobar\n"}`

	code, body, _ := doTok(t, http.MethodPost, ts.URL+"/api/reports", pub, good)
	if code != http.StatusCreated {
		t.Fatalf("POST con token correcto: esperaba 201, obtuvo %d (%s)", code, body)
	}
	var out struct {
		ID string `json:"id"`
	}
	_ = json.Unmarshal([]byte(body), &out)
	before := reportCount(t, ts.URL)

	other := `{"title":"Otro","project":"tok","markdown":"# Otro"}`
	bad := []struct {
		name    string
		headers map[string]string
	}{
		{"sin token", nil},
		{"token incorrecto", map[string]string{"X-Dioptra-Token": strings.Repeat("f", 64)}},
		{"token vacío", map[string]string{"X-Dioptra-Token": ""}},
		{"bearer incorrecto", map[string]string{"Authorization": "Bearer nope"}},
		{"token como Basic", map[string]string{"Authorization": "Basic " + testToken}},
	}
	for _, b := range bad {
		if code, body, _ := doTok(t, http.MethodPost, ts.URL+"/api/reports", other, b.headers); code != http.StatusUnauthorized || !strings.Contains(body, "invalid_token") {
			t.Errorf("POST %s: esperaba 401 invalid_token, obtuvo %d (%s)", b.name, code, body)
		}
		if code, body, _ := doTok(t, http.MethodPatch, ts.URL+"/api/reports/"+out.ID+"/check", `{"id":"chk-1","done":true}`, b.headers); code != http.StatusUnauthorized {
			t.Errorf("PATCH %s: esperaba 401, obtuvo %d (%s)", b.name, code, body)
		}
		if code, body, _ := doTok(t, http.MethodDelete, ts.URL+"/api/canvases/p/c/annotations/a1", "", b.headers); code != http.StatusUnauthorized {
			t.Errorf("DELETE %s: esperaba 401, obtuvo %d (%s)", b.name, code, body)
		}
	}
	if got := reportCount(t, ts.URL); got != before {
		t.Fatalf("un POST rechazado creó reportes: antes=%d después=%d", before, got)
	}
	if checklistDone(t, ts.URL, out.ID) {
		t.Fatalf("un PATCH rechazado marcó la casilla")
	}

	// Token correcto por Authorization: Bearer.
	if code, body, _ := doTok(t, http.MethodPatch, ts.URL+"/api/reports/"+out.ID+"/check", `{"id":"chk-1","done":true}`,
		map[string]string{"Authorization": "Bearer " + testToken}); code != http.StatusOK {
		t.Fatalf("PATCH con Bearer correcto: esperaba 200, obtuvo %d (%s)", code, body)
	}
	if !checklistDone(t, ts.URL, out.ID) {
		t.Fatalf("PATCH con token correcto no marcó la casilla")
	}
	if code, body, _ := doTok(t, http.MethodDelete, ts.URL+"/api/canvases/p/c/annotations/a1", "", good); code == http.StatusUnauthorized {
		t.Fatalf("DELETE con token correcto no debe dar 401 (%s)", body)
	}

	// Lecturas y salud siguen abiertas.
	for _, p := range []string{"/api/health", "/api/reports", "/api/reports/" + out.ID, "/api/projects", "/app.js"} {
		if code, body, _ := doTok(t, http.MethodGet, ts.URL+p, "", nil); code != http.StatusOK {
			t.Errorf("GET %s sin token: esperaba 200, obtuvo %d (%s)", p, code, body)
		}
	}
}

// TestToken_MCPRequiresToken (S1): /mcp exige token en cualquier método.
func TestToken_MCPRequiresToken(t *testing.T) {
	ts := setupTokenServer(t, testToken)
	list := `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`
	accept := "application/json, text/event-stream"
	if code, body, _ := doTok(t, http.MethodPost, ts.URL+"/mcp", list, map[string]string{"Accept": accept}); code != http.StatusUnauthorized {
		t.Errorf("POST /mcp sin token: esperaba 401, obtuvo %d (%s)", code, body)
	}
	if code, body, _ := doTok(t, http.MethodGet, ts.URL+"/mcp", "", map[string]string{"Accept": accept}); code != http.StatusUnauthorized {
		t.Errorf("GET /mcp sin token: esperaba 401, obtuvo %d (%s)", code, body)
	}
	if code, body, _ := doTok(t, http.MethodPost, ts.URL+"/mcp", list, map[string]string{"Accept": accept, "X-Dioptra-Token": "x"}); code != http.StatusUnauthorized {
		t.Errorf("POST /mcp token incorrecto: esperaba 401, obtuvo %d (%s)", code, body)
	}

	// Cliente MCP oficial con el token en la cabecera: funciona.
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	client := mcp.NewClient(&mcp.Implementation{Name: "tok", Version: "1"}, nil)
	session, err := client.Connect(ctx, &mcp.StreamableClientTransport{
		Endpoint:   ts.URL + "/mcp",
		HTTPClient: &http.Client{Transport: headerRT{key: "X-Dioptra-Token", val: testToken}},
	}, nil)
	if err != nil {
		t.Fatalf("MCP con token: %v", err)
	}
	defer session.Close()
	if _, err := session.ListTools(ctx, nil); err != nil {
		t.Fatalf("tools/list con token: %v", err)
	}
}

type headerRT struct{ key, val string }

func (h headerRT) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.Header.Set(h.key, h.val)
	return http.DefaultTransport.RoundTrip(r)
}

// TestToken_IndexMetaNotCached (S1): la UI recibe el token en un <meta> (sin
// script inline) y ese HTML no se cachea ni se revalida con ETag entre demonios.
func TestToken_IndexMetaNotCached(t *testing.T) {
	ts := setupTokenServer(t, testToken)
	code, body, h := doTok(t, http.MethodGet, ts.URL+"/", "", nil)
	if code != http.StatusOK {
		t.Fatalf("GET /: %d", code)
	}
	if !strings.Contains(body, `<meta name="dioptra-token" content="`+testToken+`">`) {
		t.Fatalf("index.html sin meta dioptra-token:\n%s", body)
	}
	if h.Get("ETag") != "" || !strings.Contains(h.Get("Cache-Control"), "no-store") {
		t.Fatalf("index con token cacheable: etag=%q cache=%q", h.Get("ETag"), h.Get("Cache-Control"))
	}
	if h.Get("Content-Security-Policy") != server.MainCSP {
		t.Fatalf("CSP cambió: %q", h.Get("Content-Security-Policy"))
	}
	if strings.Contains(body, "<script>") {
		t.Fatalf("index.html con script inline")
	}
	// Una revalidación con cualquier ETag previo no puede devolver 304 (HTML sin token).
	if code, _, _ := doTok(t, http.MethodGet, ts.URL+"/", "", map[string]string{"If-None-Match": `"` + strings.Repeat("0", 16) + `", *`}); code != http.StatusOK {
		t.Fatalf("GET / con If-None-Match: esperaba 200, obtuvo %d", code)
	}
}

// TestToken_EmptyKeepsOldBehavior: sin token configurado (servidores de prueba)
// todo se comporta como antes: escrituras sin token y index.html estático con ETag.
func TestToken_EmptyKeepsOldBehavior(t *testing.T) {
	ts := setupTokenServer(t, "")
	if code, body, _ := doTok(t, http.MethodPost, ts.URL+"/api/reports", `{"title":"a","project":"b","markdown":"# a"}`, nil); code != http.StatusCreated {
		t.Fatalf("POST sin token con token vacío: esperaba 201, obtuvo %d (%s)", code, body)
	}
	code, body, h := doTok(t, http.MethodGet, ts.URL+"/", "", nil)
	if code != http.StatusOK || strings.Contains(body, "dioptra-token") || h.Get("ETag") == "" || h.Get("Cache-Control") != "no-cache" {
		t.Fatalf("index sin token cambió: code=%d etag=%q cache=%q meta=%v", code, h.Get("ETag"), h.Get("Cache-Control"), strings.Contains(body, "dioptra-token"))
	}
}

// TestToken_FileCreateAndReuse: ~/.dioptra/token junto a publishers.json/roots.json
// (padre del directorio de reportes); se crea con 32 bytes hex y se reutiliza.
func TestToken_FileCreateAndReuse(t *testing.T) {
	root := t.TempDir()
	reports := filepath.Join(root, "reports")
	path := server.TokenFilePath(reports)
	if path != filepath.Join(root, "token") {
		t.Fatalf("TokenFilePath = %q, esperaba %q", path, filepath.Join(root, "token"))
	}
	if got := server.ReadTokenFile(path); got != "" {
		t.Fatalf("ReadTokenFile sin archivo: esperaba vacío")
	}
	restricted := ""
	tok, err := server.LoadOrCreateToken(path, func(p string) error { restricted = p; return nil })
	if err != nil {
		t.Fatalf("LoadOrCreateToken: %v", err)
	}
	if raw, err := hex.DecodeString(tok); err != nil || len(raw) != 32 {
		t.Fatalf("token no es 32 bytes hex: %q", tok)
	}
	if restricted != path {
		t.Fatalf("no se aplicó la restricción de permisos al crear (%q)", restricted)
	}
	if runtime.GOOS != "windows" {
		fi, err := os.Stat(path)
		if err != nil || fi.Mode().Perm() != 0o600 {
			t.Fatalf("permisos del token: %v %v", fi.Mode().Perm(), err)
		}
	}
	again, err := server.LoadOrCreateToken(path, nil)
	if err != nil || again != tok {
		t.Fatalf("reuso: %q vs %q (%v)", again, tok, err)
	}
	if got := server.ReadTokenFile(path); got != tok {
		t.Fatalf("ReadTokenFile: %q", got)
	}
	// Archivo vacío o corrupto: se regenera.
	if err := os.WriteFile(path, []byte("  \n"), 0o600); err != nil {
		t.Fatal(err)
	}
	regen, err := server.LoadOrCreateToken(path, nil)
	if err != nil || len(regen) != 64 || regen == tok {
		t.Fatalf("regeneración: %q (%v)", regen, err)
	}
}

// TestToken_RejectsVariants (verificador de 67f43f7): variantes del token, esquemas y rutas
// alternativas de /mcp responden 401 sin efectos en el store.
func TestToken_RejectsVariants(t *testing.T) {
	ts := setupTokenServer(t, testToken)
	before := reportCount(t, ts.URL)
	pub := `{"title":"Var","project":"tok","markdown":"# Var"}`
	call := `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"publish_report","arguments":{"title":"Var","project":"tok","markdown":"# Var"}}}`
	accept := "application/json, text/event-stream"

	tokenVariants := map[string]map[string]string{
		"token +1":          {"X-Dioptra-Token": testToken + "0"},
		"token -1":          {"X-Dioptra-Token": testToken[:63]},
		"hex mayúsculas":    {"X-Dioptra-Token": strings.ToUpper(testToken)},
		"Basic":             {"Authorization": "Basic " + testToken},
		"Bearer -1":         {"Authorization": "Bearer " + testToken[:63]},
		"Bearer mayúsculas": {"Authorization": "Bearer " + strings.ToUpper(testToken)},
	}
	for name, h := range tokenVariants {
		if code, body, _ := doTok(t, http.MethodPost, ts.URL+"/api/reports", pub, h); code != http.StatusUnauthorized || !strings.Contains(body, "invalid_token") {
			t.Errorf("POST /api/reports con %s: esperaba 401, obtuvo %d (%s)", name, code, body)
		}
		h2 := map[string]string{"Accept": accept}
		for k, v := range h {
			h2[k] = v
		}
		if code, body, _ := doTok(t, http.MethodPost, ts.URL+"/mcp", call, h2); code != http.StatusUnauthorized {
			t.Errorf("POST /mcp con %s: esperaba 401, obtuvo %d (%s)", name, code, body)
		}
	}
	for _, rq := range []struct{ method, path, body string }{
		{http.MethodPost, "//mcp", call},
		{http.MethodPost, "/mcp/", call},
		{http.MethodHead, "/mcp", ""},
		{http.MethodGet, "/mcp/", ""},
		{http.MethodPut, "/api/health", `{}`},
	} {
		h := map[string]string{"Accept": accept}
		if rq.body != "" {
			h["Content-Type"] = "application/json"
		}
		if code, body, _ := doTok(t, rq.method, ts.URL+rq.path, rq.body, h); code != http.StatusUnauthorized {
			t.Errorf("%s %s sin token: esperaba 401, obtuvo %d (%s)", rq.method, rq.path, code, body)
		}
	}
	if got := reportCount(t, ts.URL); got != before {
		t.Fatalf("una variante rechazada cambió el store: antes=%d después=%d", before, got)
	}
}

// TestToken_ReuseReappliesRestriction: al reutilizar un token existente se vuelve a aplicar
// la restricción solo-dueño (DACL en Windows / 0600), por si el archivo quedó con permisos amplios.
func TestToken_ReuseReappliesRestriction(t *testing.T) {
	path := filepath.Join(t.TempDir(), "token")
	if err := os.WriteFile(path, []byte(testToken+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" {
		_ = os.Chmod(path, 0o644)
	}
	restricted := []string{}
	tok, err := server.LoadOrCreateToken(path, func(p string) error { restricted = append(restricted, p); return nil })
	if err != nil || tok != testToken {
		t.Fatalf("reuso: %q (%v)", tok, err)
	}
	if len(restricted) != 1 || restricted[0] != path {
		t.Fatalf("la restricción debe aplicarse al token reutilizado: %v", restricted)
	}
	if runtime.GOOS != "windows" {
		if fi, err := os.Stat(path); err != nil || fi.Mode().Perm() != 0o600 {
			t.Fatalf("permisos tras reuso: %v %v", fi.Mode().Perm(), err)
		}
	}
	if raw, _ := os.ReadFile(path); strings.TrimSpace(string(raw)) != testToken {
		t.Fatalf("el reuso no debe cambiar el contenido: %q", raw)
	}
}
