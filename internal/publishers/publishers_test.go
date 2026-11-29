package publishers

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPublishers_FolderWebhookHMACSSRFAndCommandNoShell(t *testing.T) {
	ctx := context.Background()
	tmp := t.TempDir()
	outDir := filepath.Join(tmp, "drive-sync")

	// Receptor HTTP local para probar: (a) bloqueo anti-SSRF por defecto, y (b) firma HMAC con allowInternal: true.
	const testSecret = "super-hmac-key-2026"
	t.Setenv("TEST_DIOPTRA_HMAC", testSecret)

	var gotSig string
	var gotFileBytes []byte
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rawBody, _ := io.ReadAll(r.Body)
		mac := hmac.New(sha256.New, []byte(testSecret))
		_, _ = mac.Write(rawBody)
		wantSig := "sha256=" + hex.EncodeToString(mac.Sum(nil))
		gotSig = r.Header.Get("X-Dioptra-Signature")
		if gotSig != wantSig {
			http.Error(w, "invalid signature", http.StatusUnauthorized)
			return
		}
		r.Body = io.NopCloser(strings.NewReader(string(rawBody)))
		if err := r.ParseMultipartForm(4 << 20); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		f, _, err := r.FormFile("file")
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		gotFileBytes, _ = io.ReadAll(f)
		_ = f.Close()
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":true,"url":"https://docs.google.com/presentation/d/abc123/edit"}`))
	}))
	defer ts.Close()

	// Script Node ligero para probar transporte command sin interpolación shell.
	scriptPath := filepath.Join(tmp, "mock-publish.mjs")
	scriptSrc := `
import { statSync } from 'node:fs';
const args = process.argv.slice(2);
const fileIdx = args.indexOf('--file');
const titleIdx = args.indexOf('--title');
const sz = statSync(args[fileIdx + 1]).size;
const title = args[titleIdx + 1];
if (!title.includes('$(whoami)') || sz <= 0) process.exit(2);
console.log('Subiendo artefacto...');
console.log('https://confluence.ejemplo.corp/pages/viewpage.action?pageId=998877');
`
	if err := os.WriteFile(scriptPath, []byte(scriptSrc), 0o644); err != nil {
		t.Fatal(err)
	}

	httpsLoopback := strings.Replace(ts.URL, "http://", "https://", 1)
	pubFile := filepath.Join(tmp, "publishers.json")
	cfg := FileConfig{
		Destinations: []Destination{
			{
				ID:              "local-drive",
				Label:           "Drive Local",
				Kind:            "folder",
				DefaultFormat:   "pptx",
				Dir:             outDir,
				SubpathTemplate: "{project}/decks",
			},
			{
				ID:            "ssrf-blocked",
				Label:         "Loopback Bloqueado",
				Kind:          "webhook",
				DefaultFormat: "pptx",
				URL:           httpsLoopback + "/hook",
				AllowInternal: false,
			},
			{
				ID:            "signed-hook",
				Label:         "Apps Script Firmado",
				Kind:          "webhook",
				DefaultFormat: "pptx",
				URL:           ts.URL + "/hook",
				SecretEnv:     "TEST_DIOPTRA_HMAC",
				AllowInternal: true,
			},
			{
				ID:            "cli-upload",
				Label:         "Confluence Script",
				Kind:          "command",
				DefaultFormat: "pptx",
				Program:       "node",
				Args:          []string{scriptPath, "--file", "{file}", "--title", "{title}"},
			},
		},
	}
	rawCfg, _ := json.MarshalIndent(cfg, "", "  ")
	if err := os.WriteFile(pubFile, rawCfg, 0o644); err != nil {
		t.Fatal(err)
	}

	mgr := NewManagerFromFile(pubFile)

	// 0. ListPublic no debe filtrar rutas ni secretos.
	pubList, err := mgr.ListPublic()
	if err != nil || len(pubList) != 4 {
		t.Fatalf("ListPublic: err=%v list=%+v", err, pubList)
	}
	pubJSON, _ := json.Marshal(pubList)
	if strings.Contains(string(pubJSON), outDir) || strings.Contains(string(pubJSON), "TEST_DIOPTRA_HMAC") || strings.Contains(string(pubJSON), scriptPath) {
		t.Fatalf("ListPublic filtró metadatos internos: %s", string(pubJSON))
	}

	art := Artifact{
		TargetType:  "report",
		ID:          "r_01",
		Project:     "genius-code-cli",
		Slug:        "auditoria-tui",
		Title:       "Auditoría $(whoami) & calc.exe",
		Format:      "pptx",
		Filename:    "auditoria-tui.pptx",
		ContentType: "application/vnd.openxmlformats-officedocument.presentationml.presentation",
		Data:        []byte("PK-FAKE-PPTX-DATA"),
	}

	// 1. Folder: copia atómica verificada.
	resFolder, err := mgr.Send(ctx, "local-drive", art, false)
	if err != nil || !resFolder.OK {
		t.Fatalf("folder Send falló: %v %+v", err, resFolder)
	}
	savedBytes, err := os.ReadFile(resFolder.SavedPath)
	if err != nil || string(savedBytes) != "PK-FAKE-PPTX-DATA" {
		t.Fatalf("archivo guardado inválido en %s: %v", resFolder.SavedPath, err)
	}

	// 2. Webhook sin allowInternal hacia 127.0.0.1 debe ser bloqueado por anti-SSRF.
	if _, err := mgr.Send(ctx, "ssrf-blocked", art, false); err == nil || !strings.Contains(err.Error(), "anti-SSRF") {
		t.Fatalf("esperaba bloqueo anti-SSRF hacia 127.0.0.1, obtuvo err=%v", err)
	}

	// 3. Webhook con allowInternal + HMAC-SHA256 válido devuelve URL de Google Slides.
	resHook, err := mgr.Send(ctx, "signed-hook", art, false)
	if err != nil || resHook.URL != "https://docs.google.com/presentation/d/abc123/edit" {
		t.Fatalf("signed-hook falló: err=%v res=%+v", err, resHook)
	}
	if string(gotFileBytes) != "PK-FAKE-PPTX-DATA" || !strings.HasPrefix(gotSig, "sha256=") {
		t.Fatalf("payload/firma recibidos inesperados: sig=%q bytes=%q", gotSig, string(gotFileBytes))
	}

	// 4. Command sin shell: caracteres $(whoami) llegan literales en argv y se extrae URL final de stdout.
	resCmd, err := mgr.Send(ctx, "cli-upload", art, false)
	if err != nil || resCmd.URL != "https://confluence.ejemplo.corp/pages/viewpage.action?pageId=998877" {
		t.Fatalf("command Send falló: err=%v res=%+v", err, resCmd)
	}

	// 5. Rechazar configuración insegura cmd /c o bash -c.
	badFile := filepath.Join(tmp, "bad-publishers.json")
	_ = os.WriteFile(badFile, []byte(`{"destinations":[{"id":"bad","kind":"command","program":"cmd.exe","args":["/c","echo hi"]}]}`), 0o644)
	if _, err := LoadFile(badFile); err == nil {
		t.Fatal("esperaba rechazo explícito para cmd.exe /c")
	}
}
