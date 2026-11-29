package server

import (
	"compress/gzip"
	"context"
	"encoding/json"
	"io"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"dioptra/internal/mcpserver"
	"dioptra/internal/store"
	"dioptra/ui"
)

func TestGzipFastPathAndCSPDiscipline(t *testing.T) {
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatalf("store.Open: %v", err)
	}
	defer st.Close()

	srv := New(Options{Store: st})
	pub, err := srv.PublishReport(context.Background(), mcpserver.PublishReportInput{
		Title:    "Prueba Gzip y GetEnvelopeJSON",
		Project:  "dioptra-perf",
		Markdown: "# Prueba\n\nContenido repetible " + strings.Repeat("bloque de prueba ", 40),
	})
	if err != nil {
		t.Fatalf("PublishReport: %v", err)
	}

	// 1. GET /api/reports/{id} con Accept-Encoding: gzip comprime y devuelve JSON íntegro.
	req := httptest.NewRequest(http.MethodGet, "/api/reports/"+pub.ID, nil)
	req.Host = "127.0.0.1:7474"
	req.Header.Set("Accept-Encoding", "gzip")
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status esperado 200, obtuvo %d", rec.Code)
	}
	if got := rec.Header().Get("Content-Encoding"); got != "gzip" {
		t.Fatalf("Content-Encoding esperado gzip, obtuvo %q", got)
	}
	if got := rec.Header().Get("Cache-Control"); got != "no-store" {
		t.Fatalf("Cache-Control esperado no-store, obtuvo %q", got)
	}
	gr, err := gzip.NewReader(rec.Body)
	if err != nil {
		t.Fatalf("gzip.NewReader: %v", err)
	}
	defer gr.Close()
	raw, err := io.ReadAll(gr)
	if err != nil {
		t.Fatalf("io.ReadAll gzip: %v", err)
	}
	var decoded map[string]any
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatalf("JSON descomprimido inválido: %v", err)
	}
	repMap, _ := decoded["report"].(map[string]any)
	if repMap["id"] != pub.ID {
		t.Fatalf("report.id esperado %q, obtuvo %v", pub.ID, repMap["id"])
	}

	// 2. GET /app.js con If-None-Match responde 304 SIN Content-Encoding: gzip.
	req1 := httptest.NewRequest(http.MethodGet, "/app.js", nil)
	req1.Host = "127.0.0.1:7474"
	req1.Header.Set("Accept-Encoding", "gzip")
	rec1 := httptest.NewRecorder()
	srv.ServeHTTP(rec1, req1)
	etag := rec1.Header().Get("ETag")
	if rec1.Code != http.StatusOK || etag == "" {
		t.Fatalf("app.js inicial: status=%d etag=%q", rec1.Code, etag)
	}

	req304 := httptest.NewRequest(http.MethodGet, "/app.js", nil)
	req304.Host = "127.0.0.1:7474"
	req304.Header.Set("Accept-Encoding", "gzip")
	req304.Header.Set("If-None-Match", etag)
	rec304 := httptest.NewRecorder()
	srv.ServeHTTP(rec304, req304)
	if rec304.Code != http.StatusNotModified {
		t.Fatalf("esperado 304, obtuvo %d", rec304.Code)
	}
	if ce := rec304.Header().Get("Content-Encoding"); ce != "" {
		t.Fatalf("304 no debe enviar Content-Encoding, obtuvo %q", ce)
	}
	if rec304.Body.Len() != 0 {
		t.Fatalf("304 debe tener cuerpo vacío, obtuvo %d bytes", rec304.Body.Len())
	}

	// 3. Guardián MainCSP: ningún módulo UI editado emite atributos style= inline.
	for _, f := range []string{"app.js", "components/dx-app.js", "components/dx-timeline.js", "components/dx-sessions.js"} {
		srcBytes, rerr := fs.ReadFile(ui.Assets, f)
		if rerr != nil {
			t.Fatalf("fs.ReadFile(%s): %v", f, rerr)
		}
		src := string(srcBytes)
		if strings.Contains(src, ".style.") {
			t.Fatalf("%s contiene asignación directa .style.* prohibida por MainCSP", f)
		}
	}
}
