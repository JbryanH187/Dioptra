package main

import (
	"context"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"dioptra/internal/mcpserver"
	"dioptra/internal/server"
	"dioptra/internal/store"
)

// TestServeTokenAndStdioBridge (S1): `serve` crea ~/.dioptra/token junto al
// directorio de reportes y el puente de `dioptra mcp`/`open` lo lee y lo envía;
// sin el token el demonio rechaza la escritura.
func TestServeTokenAndStdioBridge(t *testing.T) {
	root := t.TempDir()
	reports := filepath.Join(root, "reports")

	tok, err := loadServeToken(reports)
	if err != nil {
		t.Fatalf("loadServeToken: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, "token")); err != nil {
		t.Fatalf("el token no quedó en el padre del directorio de reportes: %v", err)
	}
	if again, err := loadServeToken(reports); err != nil || again != tok {
		t.Fatalf("serve debe reutilizar el token: %q vs %q (%v)", again, tok, err)
	}
	if got := localTokenFunc(reports)(); got != tok {
		t.Fatalf("localTokenFunc no lee el token de serve")
	}

	st, err := store.Open(reports)
	if err != nil {
		t.Fatalf("store.Open: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	ts := httptest.NewServer(server.New(server.Options{Store: st, BaseURL: "http://127.0.0.1:7474", Token: tok}))
	t.Cleanup(ts.Close)

	in := mcpserver.PublishReportInput{Title: "Puente", Project: "tok", Markdown: "# Puente"}
	noTok := &mcpserver.HTTPBridgeBackend{BaseURL: ts.URL}
	if _, err := noTok.PublishReport(context.Background(), in); err == nil {
		t.Fatalf("publicar sin token debió fallar con 401")
	}
	bridge := &mcpserver.HTTPBridgeBackend{BaseURL: ts.URL, Token: localTokenFunc(reports)}
	out, err := bridge.PublishReport(context.Background(), in)
	if err != nil || !out.OK {
		t.Fatalf("publicar con el token de serve: %v", err)
	}
}

// TestRestrictTokenFile: el endurecimiento de permisos deja el archivo legible
// para el usuario actual.
func TestRestrictTokenFile(t *testing.T) {
	p := filepath.Join(t.TempDir(), "token")
	if err := os.WriteFile(p, []byte("x\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := restrictTokenFile(p); err != nil {
		t.Fatalf("restrictTokenFile: %v", err)
	}
	if b, err := os.ReadFile(p); err != nil || string(b) != "x\n" {
		t.Fatalf("el usuario actual debe poder leer el token: %q %v", b, err)
	}
}
