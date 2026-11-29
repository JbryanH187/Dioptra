package server

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"dioptra/internal/mcpserver"
	"dioptra/internal/store"
)

func TestShareRoutes_ReportExportCanvasExportAndPublishersSend(t *testing.T) {
	base := t.TempDir()
	reportsDir := filepath.Join(base, "reports")
	syncFolder := filepath.Join(base, "synced-drive")

	pubCfg := `{"destinations":[{"id":"drive-sync","label":"Drive Sync","kind":"folder","defaultFormat":"pptx","dir":` +
		strconvQuote(syncFolder) + `,"subpathTemplate":"{project}"}]}`
	if err := os.WriteFile(filepath.Join(base, "publishers.json"), []byte(pubCfg), 0o644); err != nil {
		t.Fatal(err)
	}

	st, err := store.Open(reportsDir)
	if err != nil {
		t.Fatalf("store.Open: %v", err)
	}
	defer st.Close()

	srv := New(Options{Store: st, BaseURL: "http://127.0.0.1:7474"})
	ctx := context.Background()

	pubOut, err := srv.PublishReport(ctx, mcpserver.PublishReportInput{
		Title:    "Arquitectura Share Hub",
		Project:  "dioptra",
		Markdown: "# Arquitectura Share Hub\n\nSecreto password=ocultar123.\n\n| Sev | Mod |\n| --- | --- |\n| success | Export |\n",
	})
	if err != nil {
		t.Fatalf("PublishReport: %v", err)
	}

	canvasDir := filepath.Join(base, "canvas")
	if err := os.MkdirAll(canvasDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(canvasDir, "canvas.json"), []byte(`{"title":"UX","boards":{"A.dc.html":{"x":0,"y":0,"w":390,"h":844}}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(canvasDir, "A.dc.html"), []byte(`<!doctype html><html><body>Hola</body></html>`), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := srv.CanvasRegister(ctx, mcpserver.CanvasRegisterInput{
		Project:  "dioptra",
		CanvasID: "ux-share",
		Title:    "UX Share",
		DirPath:  canvasDir,
	}); err != nil {
		t.Fatalf("CanvasRegister: %v", err)
	}

	// 1. Report export: pptx, html, clipboard y md
	for _, fmtName := range []string{"pptx", "html", "clipboard", "md"} {
		req := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:7474/api/reports/"+pubOut.ID+"/export?format="+fmtName, nil)
		rec := httptest.NewRecorder()
		srv.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK || rec.Body.Len() == 0 {
			t.Fatalf("export format=%s code=%d body=%s", fmtName, rec.Code, rec.Body.String())
		}
		if strings.Contains(rec.Body.String(), "ocultar123") {
			t.Fatalf("export format=%s filtró secreto sin redactar", fmtName)
		}
	}

	// 2. Canvas export: pptx y zip
	for _, fmtName := range []string{"pptx", "zip"} {
		req := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:7474/api/canvases/dioptra/ux-share/export?format="+fmtName, nil)
		rec := httptest.NewRecorder()
		srv.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK || rec.Body.Len() < 64 {
			t.Fatalf("canvas export format=%s code=%d len=%d", fmtName, rec.Code, rec.Body.Len())
		}
	}

	// 3. GET /api/publishers redacta rutas físicas
	reqPub := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:7474/api/publishers", nil)
	recPub := httptest.NewRecorder()
	srv.ServeHTTP(recPub, reqPub)
	if recPub.Code != http.StatusOK || strings.Contains(recPub.Body.String(), syncFolder) {
		t.Fatalf("GET /api/publishers inesperado: code=%d body=%s", recPub.Code, recPub.Body.String())
	}

	// 4. POST /api/publishers/drive-sync/send rechaza Origin foráneo (CSRF) y acepta mismo origen
	sendBody := []byte(`{"targetType":"report","id":"` + pubOut.ID + `","project":"dioptra","format":"pptx"}`)
	badReq := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:7474/api/publishers/drive-sync/send", bytes.NewReader(sendBody))
	badReq.Header.Set("Content-Type", "application/json")
	badReq.Header.Set("Origin", "https://evil.example")
	badRec := httptest.NewRecorder()
	srv.ServeHTTP(badRec, badReq)
	if badRec.Code != http.StatusForbidden {
		t.Fatalf("Origin externo debía bloquearse con 403, obtuvo %d", badRec.Code)
	}

	okReq := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:7474/api/publishers/drive-sync/send", bytes.NewReader(sendBody))
	okReq.Header.Set("Content-Type", "application/json")
	okReq.Header.Set("Origin", "http://127.0.0.1:7474")
	okRec := httptest.NewRecorder()
	srv.ServeHTTP(okRec, okReq)
	if okRec.Code != http.StatusOK {
		t.Fatalf("POST send falló: code=%d body=%s", okRec.Code, okRec.Body.String())
	}
	var sendRes map[string]any
	_ = json.Unmarshal(okRec.Body.Bytes(), &sendRes)
	savedPath, _ := sendRes["savedPath"].(string)
	if savedPath == "" {
		t.Fatalf("esperaba savedPath en respuesta: %v", sendRes)
	}
	if _, err := os.Stat(savedPath); err != nil {
		t.Fatalf("archivo enviado no existe en disco (%s): %v", savedPath, err)
	}

	// 5. Compartir selectivo (?block=<path> y blockPath en publishers):
	//    Exporta ÚNICAMENTE el contenido interno de la sección elegida o el diagrama anidado,
	//    sin filtrar el resto del reporte.
	scopedOut, err := srv.PublishReport(ctx, mcpserver.PublishReportInput{
		Title:   "Reporte Multi-Sección",
		Project: "dioptra",
		Markdown: "# Reporte Multi-Sección\n\nIntro global que NO debe salir.\n\n" +
			"## Sección Alfa\n\nContenido exclusivo de Alfa.\n\n" +
			"## Sección Beta (Diagrama y Tabla)\n\n" +
			"```mermaid\nflowchart LR\n  A[\"Nodo Uno\"] --> B[\"Nodo Dos\"]\n```\n\n" +
			"| Col | Valor |\n| --- | --- |\n| ok | SoloBeta123 |\n",
	})
	if err != nil {
		t.Fatalf("PublishReport scoped: %v", err)
	}

	// En este reporte: blocks[0]=prose(Intro), blocks[1]=section(Alfa), blocks[2]=section(Beta), blocks[2.0]=diagram
	clipBetaReq := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:7474/api/reports/"+scopedOut.ID+"/export?format=clipboard&block=2", nil)
	clipBetaRec := httptest.NewRecorder()
	srv.ServeHTTP(clipBetaRec, clipBetaReq)
	if clipBetaRec.Code != http.StatusOK {
		t.Fatalf("clipboard block=2 code=%d body=%s", clipBetaRec.Code, clipBetaRec.Body.String())
	}
	betaBody := clipBetaRec.Body.String()
	if !strings.Contains(betaBody, "SoloBeta123") || !strings.Contains(betaBody, "Nodo Uno") {
		t.Fatalf("clipboard block=2 no incluyó el contenido interno de Sección Beta: %s", betaBody)
	}
	if strings.Contains(betaBody, "Contenido exclusivo de Alfa") || strings.Contains(betaBody, "Intro global") {
		t.Fatalf("clipboard block=2 filtró contenido de otras secciones: %s", betaBody)
	}

	for _, fmtName := range []string{"pptx", "html", "md"} {
		for _, blkPath := range []string{"2", "2.0"} {
			sReq := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:7474/api/reports/"+scopedOut.ID+"/export?format="+fmtName+"&block="+blkPath, nil)
			sRec := httptest.NewRecorder()
			srv.ServeHTTP(sRec, sReq)
			if sRec.Code != http.StatusOK || sRec.Body.Len() == 0 {
				t.Fatalf("scoped export format=%s block=%s code=%d body=%s", fmtName, blkPath, sRec.Code, sRec.Body.String())
			}
		}
	}

	// Ruta fuera de rango devuelve 400 limpio
	badBlkReq := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:7474/api/reports/"+scopedOut.ID+"/export?format=html&block=99", nil)
	badBlkRec := httptest.NewRecorder()
	srv.ServeHTTP(badBlkRec, badBlkReq)
	if badBlkRec.Code != http.StatusBadRequest {
		t.Fatalf("block=99 debía devolver 400, obtuvo %d", badBlkRec.Code)
	}

	// POST /api/publishers/drive-sync/send con blockPath="2.0" envía únicamente ese diagrama
	scopedSend := []byte(`{"targetType":"report","id":"` + scopedOut.ID + `","project":"dioptra","format":"pptx","blockPath":"2.0"}`)
	scopedSendReq := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:7474/api/publishers/drive-sync/send", bytes.NewReader(scopedSend))
	scopedSendReq.Header.Set("Content-Type", "application/json")
	scopedSendReq.Header.Set("Origin", "http://127.0.0.1:7474")
	scopedSendRec := httptest.NewRecorder()
	srv.ServeHTTP(scopedSendRec, scopedSendReq)
	if scopedSendRec.Code != http.StatusOK {
		t.Fatalf("POST send scoped blockPath=2.0 falló: code=%d body=%s", scopedSendRec.Code, scopedSendRec.Body.String())
	}
}

func strconvQuote(s string) string {
	b, _ := json.Marshal(s)
	return string(b)
}
