package server

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"fmt"
	"html"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
)

// Token local del demonio (S1 v1.4.0).
//
// `dioptra serve` crea (o reutiliza) un token aleatorio en ~/.dioptra/token,
// junto a publishers.json y roots.json (padre del directorio de reportes), antes
// de escuchar. Con token configurado:
//   - toda solicitud que modifica estado (todo salvo GET/HEAD/OPTIONS) y toda
//     solicitud a /mcp debe traerlo en X-Dioptra-Token o Authorization: Bearer;
//   - sin token o con token incorrecto → 401 sin ejecutar el manejador;
//   - las lecturas y GET /api/health siguen abiertas;
//   - la UI lo recibe en <meta name="dioptra-token"> (sin script inline).
//
// Con token vacío (servidores construidos en pruebas) no cambia nada.

const (
	// TokenHeader es la cabecera preferida para enviar el token local.
	TokenHeader = "X-Dioptra-Token"
	// TokenFileName es el nombre del archivo del token en ~/.dioptra/.
	TokenFileName = "token"
	tokenBytes    = 32
)

// TokenFilePath devuelve la ruta del token junto a publishers.json/roots.json
// (padre del directorio de reportes).
func TokenFilePath(reportsDir string) string {
	abs, err := filepath.Abs(reportsDir)
	if err != nil {
		abs = filepath.Clean(reportsDir)
	}
	return filepath.Join(filepath.Dir(abs), TokenFileName)
}

// ReadTokenFile lee el token existente; devuelve "" si no existe o no es válido.
func ReadTokenFile(path string) string {
	raw, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	tok := strings.TrimSpace(string(raw))
	if !validTokenFormat(tok) {
		return ""
	}
	return tok
}

func validTokenFormat(tok string) bool {
	if len(tok) != tokenBytes*2 {
		return false
	}
	_, err := hex.DecodeString(tok)
	return err == nil
}

// LoadOrCreateToken reutiliza el token de path o crea uno nuevo (32 bytes
// aleatorios en hex, modo 0600). restrict, si no es nil, endurece los permisos
// del archivo (ACL en Windows), tanto al crearlo como al reutilizarlo; sus
// errores son best-effort.
func LoadOrCreateToken(path string, restrict func(string) error) (string, error) {
	if tok := ReadTokenFile(path); tok != "" {
		// Reutilizado: se vuelve a aplicar la restricción solo-dueño por si el archivo
		// quedó con permisos amplios (copiado, restaurado o creado por otra versión).
		_ = os.Chmod(path, 0o600)
		if restrict != nil {
			_ = restrict(path)
		}
		return tok, nil
	}
	buf := make([]byte, tokenBytes)
	if _, err := rand.Read(buf); err != nil {
		return "", fmt.Errorf("generando token local: %w", err)
	}
	tok := hex.EncodeToString(buf)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return "", fmt.Errorf("creando directorio del token: %w", err)
	}
	// Escritura atómica: archivo temporal 0600 en el mismo directorio + rename.
	tmp, err := os.CreateTemp(filepath.Dir(path), ".token-*")
	if err != nil {
		return "", fmt.Errorf("creando token local: %w", err)
	}
	tmpName := tmp.Name()
	cleanup := func() { _ = os.Remove(tmpName) }
	// CreateTemp ya crea con 0600 en Unix; en Windows Chmod solo toca el bit
	// de solo lectura y la ACL la endurece restrict.
	_ = tmp.Chmod(0o600)
	if _, err := tmp.WriteString(tok + "\n"); err != nil {
		_ = tmp.Close()
		cleanup()
		return "", fmt.Errorf("escribiendo token local: %w", err)
	}
	if err := tmp.Close(); err != nil {
		cleanup()
		return "", fmt.Errorf("escribiendo token local: %w", err)
	}
	if restrict != nil {
		_ = restrict(tmpName)
	}
	if err := os.Rename(tmpName, path); err != nil {
		cleanup()
		return "", fmt.Errorf("guardando token local: %w", err)
	}
	_ = os.Chmod(path, 0o600)
	if restrict != nil {
		_ = restrict(path)
	}
	return tok, nil
}

// requestToken extrae el token de X-Dioptra-Token o Authorization: Bearer.
func requestToken(r *http.Request) string {
	if v := strings.TrimSpace(r.Header.Get(TokenHeader)); v != "" {
		return v
	}
	auth := strings.TrimSpace(r.Header.Get("Authorization"))
	if len(auth) > 7 && strings.EqualFold(auth[:7], "bearer ") {
		return strings.TrimSpace(auth[7:])
	}
	return ""
}

// tokenMatches compara en tiempo constante (sobre hashes, sin filtrar longitud).
func tokenMatches(got, want string) bool {
	if got == "" || want == "" {
		return false
	}
	a := sha256.Sum256([]byte(got))
	b := sha256.Sum256([]byte(want))
	return subtle.ConstantTimeCompare(a[:], b[:]) == 1
}

func isMCPPath(p string) bool {
	clean := path.Clean("/" + p)
	return clean == "/mcp" || strings.HasPrefix(clean, "/mcp/")
}

// tokenRequired indica si la solicitud debe traer el token configurado.
func tokenRequired(r *http.Request) bool {
	return !isSafeMethod(r.Method) || isMCPPath(r.URL.Path)
}

// injectTokenMeta añade <meta name="dioptra-token"> tras <meta charset> (o en <head>).
func injectTokenMeta(page []byte, token string) []byte {
	meta := `<meta name="dioptra-token" content="` + html.EscapeString(token) + `">`
	s := string(page)
	for _, anchor := range []string{`<meta charset="utf-8">`, "<head>"} {
		if i := strings.Index(s, anchor); i >= 0 {
			j := i + len(anchor)
			return []byte(s[:j] + "\n  " + meta + s[j:])
		}
	}
	return []byte(meta + s)
}
