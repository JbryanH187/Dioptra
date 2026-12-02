package store

import (
	"context"
	"testing"
)

// Verificador de 67f43f7: preview_url solo loopback exacto (localhost, 127.0.0.1, [::1]) y puerto 1–65535.
func TestDesignPreviewURLProblem_Table(t *testing.T) {
	accept := []string{
		"http://localhost/",
		"http://localhost",
		"https://localhost:5173/app?x=1#h",
		"http://LOCALHOST:3000/",
		"http://127.0.0.1:8080/hero",
		"http://[::1]:5173/",
		"http://localhost:1/",
		"http://localhost:65535/",
	}
	for _, v := range accept {
		if p := DesignPreviewURLProblem(v); p != "" {
			t.Errorf("debía aceptar %q, rechazó: %s", v, p)
		}
	}
	reject := []string{
		"http://localhost@evil.com/",
		"http://@localhost/",
		"http://user:pw@localhost/",
		"http://127.0.0.1.evil.com/",
		"http://localhost./",
		"http://127.1/",
		"http://0x7f000001/",
		"http://2130706433/",
		"http://[::ffff:127.0.0.1]/",
		"http://xn--lcalhost-9ah/",
		"http://lоcalhost/", // o cirílica
		"http://ｌｏｃａｌｈｏｓｔ/",
		"http://0.0.0.0/",
		"http://127.0.0.2/",
		"http://localhost/ a",
		" http://localhost/",
		"http://localhost/\t",
		"ftp://localhost/",
		"javascript:alert(1)",
		"file:///etc/passwd",
		"//localhost/",
		"http://localhost:99999/",
		"http://localhost:0/",
		"http://127.0.0.1:65536/",
		"http://[::1]:0/",
		"",
	}
	for _, v := range reject {
		if p := DesignPreviewURLProblem(v); p == "" {
			t.Errorf("debía rechazar %q", v)
		}
	}
	if p := DesignPreviewURLProblem("http://localhost:99999/"); p != "previewUrl must use a port between 1 and 65535" {
		t.Errorf("mensaje de puerto inesperado: %q", p)
	}
}

// Un binario anterior (v1.3.x) puede registrar lienzos tras la migración 9 sin asset_key:
// GetDesignCanvas les asigna una clave una vez (estable) y Open rellena las vacías.
func TestDesignCanvas_LegacyEmptyAssetKeyIsAssigned(t *testing.T) {
	dir := t.TempDir()
	st, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	newCanvasFixture(t, st)
	clear := func(s *Store) {
		t.Helper()
		if _, err := s.db.Exec(`UPDATE design_canvases SET asset_key = '' WHERE project_key = 'tsugi'`); err != nil {
			t.Fatal(err)
		}
	}

	// Perezoso: al resolver el lienzo.
	clear(st)
	c, err := st.GetDesignCanvas(ctx, "tsugi", "tsugi-mvp")
	if err != nil || len(c.AssetKey) != 32 {
		_ = st.Close()
		t.Fatalf("GetDesignCanvas debe asignar asset_key: %+v err=%v", c, err)
	}
	again, err := st.GetDesignCanvas(ctx, "tsugi", "tsugi-mvp")
	if err != nil || again.AssetKey != c.AssetKey {
		_ = st.Close()
		t.Fatalf("la clave debe ser estable: %q vs %q err=%v", again.AssetKey, c.AssetKey, err)
	}
	byKey, err := st.GetDesignCanvasByAssetKey(ctx, c.AssetKey)
	if err != nil || byKey.CanvasID != "tsugi-mvp" {
		_ = st.Close()
		t.Fatalf("GetDesignCanvasByAssetKey con la clave asignada: %+v err=%v", byKey, err)
	}

	// Al abrir: backfill idempotente de claves vacías.
	clear(st)
	_ = st.Close()
	st2, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer st2.Close()
	var key string
	if err := st2.db.QueryRow(`SELECT asset_key FROM design_canvases WHERE project_key = 'tsugi' AND canvas_id = 'tsugi-mvp'`).Scan(&key); err != nil || len(key) != 32 {
		t.Fatalf("Open debe rellenar asset_key vacía: %q err=%v", key, err)
	}
}
