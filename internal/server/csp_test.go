package server_test

import (
	"net/http"
	"strings"
	"testing"

	"dioptra/internal/layoutagent"
	"dioptra/internal/server"
)

// cspDirectives separa una política CSP en directiva -> fuentes.
func cspDirectives(t *testing.T, policy string) map[string][]string {
	t.Helper()
	out := map[string][]string{}
	for _, part := range strings.Split(policy, ";") {
		fields := strings.Fields(part)
		if len(fields) == 0 {
			continue
		}
		if _, dup := out[fields[0]]; dup {
			t.Fatalf("directiva CSP duplicada %q en %q", fields[0], policy)
		}
		out[fields[0]] = fields[1:]
	}
	return out
}

// v1.4.0 S5: «Comparar» enmarca la app en preview_url; frame-src solo admite el propio
// origen y loopback, y el resto de MainCSP queda igual.
func TestMainCSP_FrameSrcLoopbackOnly(t *testing.T) {
	ts, _ := setupTestServer(t, layoutagent.Config{})
	resp, err := http.Get(ts.URL + "/")
	if err != nil {
		t.Fatalf("GET /: %v", err)
	}
	_ = resp.Body.Close()
	got := resp.Header.Get("Content-Security-Policy")
	if got != server.MainCSP {
		t.Fatalf("CSP servida %q, esperaba MainCSP %q", got, server.MainCSP)
	}

	d := cspDirectives(t, got)
	unchanged := map[string]string{
		"default-src": "'self'",
		"script-src":  "'self'",
		"style-src":   "'self'",
		"img-src":     "'self' data:",
		"connect-src": "'self'",
	}
	for name, want := range unchanged {
		if strings.Join(d[name], " ") != want {
			t.Fatalf("%s cambió: %q, esperaba %q", name, strings.Join(d[name], " "), want)
		}
	}
	if len(d) != len(unchanged)+1 {
		t.Fatalf("MainCSP con directivas inesperadas: %v", d)
	}

	wantFrame := []string{"'self'", "http://localhost:*", "http://127.0.0.1:*", "https://localhost:*", "https://127.0.0.1:*"}
	if strings.Join(d["frame-src"], " ") != strings.Join(wantFrame, " ") {
		t.Fatalf("frame-src = %q, esperaba %q", strings.Join(d["frame-src"], " "), strings.Join(wantFrame, " "))
	}

	// Ningún origen fuera de loopback: ni comodines, ni esquemas sueltos, ni otros hosts.
	for _, src := range d["frame-src"] {
		if src == "'self'" {
			continue
		}
		switch src {
		case "*", "http:", "https:", "data:", "blob:", "'unsafe-inline'":
			t.Fatalf("frame-src admite %q", src)
		}
		host := src
		if i := strings.Index(host, "://"); i >= 0 {
			host = host[i+3:]
		}
		host = strings.TrimSuffix(host, ":*")
		if host != "localhost" && host != "127.0.0.1" {
			t.Fatalf("frame-src admite un origen no loopback: %q", src)
		}
	}
	for _, bad := range []string{"https://example.com", "http://evil.test:*", "http://192.168.", "http://*.localhost", "http://0.0.0.0"} {
		if strings.Contains(got, bad) {
			t.Fatalf("MainCSP contiene %q", bad)
		}
	}
}
