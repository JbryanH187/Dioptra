package publishers

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net"
	"net/http"
	"net/textproto"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"dioptra/internal/export"
)

const (
	FileName              = "publishers.json"
	webhookTimeout        = 30 * time.Second
	commandTimeout        = 60 * time.Second
	maxWebhookRespBytes   = 256 << 10
	maxCommandOutputBytes = 64 << 10
)

var (
	stdoutURLRe = regexp.MustCompile(`https?://[^\s"'<>]+`)
	envVarToken = regexp.MustCompile(`\$\{([A-Za-z_][A-Za-z0-9_]*)\}`)
)

// Destination representa un transporte declarativo neutro configurado localmente por el
// usuario en ~/.dioptra/publishers.json (0 SDKs propietarios en el binario).
type Destination struct {
	ID              string            `json:"id"`
	Label           string            `json:"label"`
	Kind            string            `json:"kind"` // "folder" | "webhook" | "command"
	Enabled         *bool             `json:"enabled,omitempty"`
	DefaultFormat   string            `json:"defaultFormat,omitempty"`
	Dir             string            `json:"dir,omitempty"`
	SubpathTemplate string            `json:"subpathTemplate,omitempty"`
	URLTemplate     string            `json:"urlTemplate,omitempty"`
	URL             string            `json:"url,omitempty"`
	SecretEnv       string            `json:"secretEnv,omitempty"`
	AllowInternal   bool              `json:"allowInternal,omitempty"`
	Headers         map[string]string `json:"headers,omitempty"`
	Program         string            `json:"program,omitempty"`
	Args            []string          `json:"args,omitempty"`
}

// IsEnabled indica si el destino está activo (por defecto true si se omite "enabled").
func (d Destination) IsEnabled() bool {
	return d.Enabled == nil || *d.Enabled
}

// PublicDestination es la proyección redactada y segura para GET /api/publishers.
type PublicDestination struct {
	ID            string `json:"id"`
	Label         string `json:"label"`
	Kind          string `json:"kind"`
	DefaultFormat string `json:"defaultFormat"`
}

// Artifact contiene el archivo ya generado y redactado en memoria listo para enviarse.
type Artifact struct {
	TargetType  string // "report" | "canvas"
	ID          string
	Project     string
	Slug        string
	Title       string
	Format      string // "pptx" | "html" | "zip" | "md"
	Filename    string
	ContentType string
	Data        []byte
}

// SendResult resume el resultado de publicar un artefacto hacia un destino declarativo.
type SendResult struct {
	OK        bool   `json:"ok"`
	DestID    string `json:"destId"`
	Label     string `json:"label"`
	Kind      string `json:"kind"`
	Format    string `json:"format"`
	URL       string `json:"url,omitempty"`
	SavedPath string `json:"savedPath,omitempty"`
}

// FileConfig modela el esquema en disco de publishers.json.
type FileConfig struct {
	Destinations []Destination `json:"destinations"`
}

// FilePath devuelve la ubicación de publishers.json junto a roots.json (padre de reportsDir).
func FilePath(reportsDir string) string {
	abs, err := filepath.Abs(reportsDir)
	if err != nil {
		abs = filepath.Clean(reportsDir)
	}
	return filepath.Join(filepath.Dir(abs), FileName)
}

// LoadFile carga y valida publishers.json; si no existe devuelve lista vacía sin error.
func LoadFile(path string) ([]Destination, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("leyendo %s: %w", path, err)
	}
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 {
		return nil, nil
	}

	var list []Destination
	if trimmed[0] == '[' {
		if err := json.Unmarshal(trimmed, &list); err != nil {
			return nil, fmt.Errorf("publishers.json inválido (%s): %w", path, err)
		}
	} else {
		var cfg FileConfig
		if err := json.Unmarshal(trimmed, &cfg); err != nil {
			return nil, fmt.Errorf("publishers.json inválido (%s): %w", path, err)
		}
		list = cfg.Destinations
	}

	seen := map[string]bool{}
	out := make([]Destination, 0, len(list))
	for i, d := range list {
		norm, err := normalizeDestination(d)
		if err != nil {
			return nil, fmt.Errorf("destino #%d (%q) en %s: %w", i+1, d.ID, path, err)
		}
		if seen[norm.ID] {
			return nil, fmt.Errorf("id de destino duplicado %q en %s", norm.ID, path)
		}
		seen[norm.ID] = true
		out = append(out, norm)
	}
	return out, nil
}

func normalizeDestination(d Destination) (Destination, error) {
	d.ID = export.SafeSlug(d.ID)
	if d.ID == "" {
		return d, errors.New("falta id válido")
	}
	d.Kind = strings.ToLower(strings.TrimSpace(d.Kind))
	if d.Label = strings.TrimSpace(d.Label); d.Label == "" {
		d.Label = d.ID
	}
	d.DefaultFormat = strings.ToLower(strings.TrimSpace(d.DefaultFormat))
	switch d.DefaultFormat {
	case "":
		d.DefaultFormat = "pptx"
	case "pptx", "html", "zip", "md":
	default:
		return d, fmt.Errorf("defaultFormat inválido %q (usa pptx, html, zip o md)", d.DefaultFormat)
	}

	switch d.Kind {
	case "folder":
		if strings.TrimSpace(d.Dir) == "" {
			return d, errors.New("kind 'folder' requiere 'dir'")
		}
	case "webhook":
		u, err := url.Parse(strings.TrimSpace(d.URL))
		if err != nil || u.Host == "" {
			return d, errors.New("kind 'webhook' requiere 'url' válida")
		}
		scheme := strings.ToLower(u.Scheme)
		if scheme != "https" && !(scheme == "http" && d.AllowInternal) {
			return d, errors.New("webhook exige https:// (o allowInternal: true para http:// local)")
		}
	case "command":
		prog := strings.TrimSpace(d.Program)
		if prog == "" {
			return d, errors.New("kind 'command' requiere 'program'")
		}
		if isInlineShellInvocation(prog, d.Args) {
			return d, errors.New("por seguridad no se permite invocar shells con flags inline (-c / /c / -Command); declara el ejecutable o script directamente")
		}
	default:
		return d, fmt.Errorf("kind desconocido %q (usa folder, webhook o command)", d.Kind)
	}
	return d, nil
}

func isInlineShellInvocation(program string, args []string) bool {
	base := strings.ToLower(strings.TrimSuffix(filepath.Base(program), ".exe"))
	isShell := base == "cmd" || base == "sh" || base == "bash" || base == "zsh" || base == "powershell" || base == "pwsh"
	if !isShell {
		return false
	}
	for _, a := range args {
		la := strings.ToLower(strings.TrimSpace(a))
		if la == "-c" || la == "/c" || la == "-command" || la == "-encodedcommand" {
			return true
		}
	}
	return false
}

// Manager gestiona la recarga en caliente (mtime + size) y el despacho seguro de publishers.json.
type Manager struct {
	filePath string

	mu      sync.Mutex
	dests   []Destination
	modTime time.Time
	size    int64
	loaded  bool
}

// NewManager crea un gestor apuntando al publishers.json hermano de reportsDir.
func NewManager(reportsDir string) *Manager {
	return NewManagerFromFile(FilePath(reportsDir))
}

// NewManagerFromFile crea un gestor sobre una ruta explícita de publishers.json.
func NewManagerFromFile(filePath string) *Manager {
	return &Manager{filePath: filePath}
}

// Path devuelve la ruta física de publishers.json.
func (m *Manager) Path() string {
	return m.filePath
}

// Destinations devuelve todos los destinos declarados (recargando si cambió el archivo).
func (m *Manager) Destinations() ([]Destination, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	fi, err := os.Stat(m.filePath)
	var mt time.Time
	var sz int64 = -1
	if err == nil {
		mt, sz = fi.ModTime(), fi.Size()
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	if m.loaded && mt.Equal(m.modTime) && sz == m.size {
		out := make([]Destination, len(m.dests))
		copy(out, m.dests)
		return out, nil
	}
	list, err := LoadFile(m.filePath)
	if err != nil {
		return nil, err
	}
	m.dests, m.modTime, m.size, m.loaded = list, mt, sz, true
	out := make([]Destination, len(list))
	copy(out, list)
	return out, nil
}

// ListPublic devuelve únicamente los destinos habilitados sin rutas locales ni secretos.
func (m *Manager) ListPublic() ([]PublicDestination, error) {
	list, err := m.Destinations()
	if err != nil {
		return nil, err
	}
	out := make([]PublicDestination, 0, len(list))
	for _, d := range list {
		if !d.IsEnabled() {
			continue
		}
		out = append(out, PublicDestination{
			ID:            d.ID,
			Label:         d.Label,
			Kind:          d.Kind,
			DefaultFormat: d.DefaultFormat,
		})
	}
	return out, nil
}

// Lookup obtiene un destino por ID; si includeDisabled es false, exige que esté habilitado.
func (m *Manager) Lookup(destID string, includeDisabled bool) (Destination, bool, error) {
	want := export.SafeSlug(destID)
	list, err := m.Destinations()
	if err != nil {
		return Destination{}, false, err
	}
	for _, d := range list {
		if d.ID == want {
			if !includeDisabled && !d.IsEnabled() {
				return Destination{}, false, nil
			}
			return d, true, nil
		}
	}
	return Destination{}, false, nil
}

// Send despacha el artefacto hacia el destino pre-declarado en publishers.json.
func (m *Manager) Send(ctx context.Context, destID string, art Artifact, includeDisabled bool) (*SendResult, error) {
	dest, ok, err := m.Lookup(destID, includeDisabled)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, fmt.Errorf("destino %q no encontrado o deshabilitado en publishers.json", destID)
	}
	if len(art.Data) == 0 {
		return nil, errors.New("artefacto vacío")
	}

	switch dest.Kind {
	case "folder":
		return sendToFolder(dest, art)
	case "webhook":
		return sendToWebhook(ctx, dest, art)
	case "command":
		return sendToCommand(ctx, dest, art)
	default:
		return nil, fmt.Errorf("transporte no soportado: %s", dest.Kind)
	}
}

func sendToFolder(dest Destination, art Artifact) (*SendResult, error) {
	baseDir := expandTilde(dest.Dir)
	absBase, err := filepath.Abs(baseDir)
	if err != nil {
		return nil, fmt.Errorf("directorio destino inválido: %w", err)
	}
	absBase = filepath.Clean(absBase)

	now := time.Now()
	targetDir := absBase
	if strings.TrimSpace(dest.SubpathTemplate) != "" {
		subRel := renderSafeSubpath(dest.SubpathTemplate, art, now)
		if subRel != "" {
			cand := filepath.Clean(filepath.Join(absBase, filepath.FromSlash(subRel)))
			rel, err := filepath.Rel(absBase, cand)
			if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
				return nil, errors.New("subpathTemplate escapa del directorio base")
			}
			targetDir = cand
		}
	}
	if err := os.MkdirAll(targetDir, 0o755); err != nil {
		return nil, fmt.Errorf("creando carpeta destino: %w", err)
	}

	safeFilename := filepath.Base(art.Filename)
	if safeFilename == "." || safeFilename == "/" || safeFilename == "" {
		safeFilename = export.SafeSlug(art.Slug) + "." + art.Format
	}
	finalPath := filepath.Join(targetDir, safeFilename)

	tmp, err := os.CreateTemp(targetDir, ".dioptra-pub-*.tmp")
	if err != nil {
		return nil, fmt.Errorf("creando archivo temporal en destino: %w", err)
	}
	tmpName := tmp.Name()
	cleanup := func() { _ = os.Remove(tmpName) }
	if _, err := tmp.Write(art.Data); err != nil {
		_ = tmp.Close()
		cleanup()
		return nil, err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		cleanup()
		return nil, err
	}
	if err := tmp.Close(); err != nil {
		cleanup()
		return nil, err
	}
	if err := os.Rename(tmpName, finalPath); err != nil {
		cleanup()
		return nil, fmt.Errorf("moviendo archivo final en destino: %w", err)
	}

	builtURL := ""
	if strings.TrimSpace(dest.URLTemplate) != "" {
		builtURL = replaceTemplateTokens(dest.URLTemplate, art, safeFilename, now)
	}
	return &SendResult{
		OK:        true,
		DestID:    dest.ID,
		Label:     dest.Label,
		Kind:      dest.Kind,
		Format:    art.Format,
		SavedPath: finalPath,
		URL:       builtURL,
	}, nil
}

func sendToWebhook(ctx context.Context, dest Destination, art Artifact) (*SendResult, error) {
	u, err := url.Parse(strings.TrimSpace(dest.URL))
	if err != nil || u.Host == "" {
		return nil, errors.New("URL de webhook inválida")
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "https" && !(scheme == "http" && dest.AllowInternal) {
		return nil, errors.New("webhook bloqueado: requiere https:// (salvo allowInternal: true)")
	}

	var body bytes.Buffer
	mw := multipart.NewWriter(&body)

	metaMap := map[string]any{
		"targetType":  art.TargetType,
		"id":          art.ID,
		"project":     art.Project,
		"slug":        art.Slug,
		"title":       art.Title,
		"format":      art.Format,
		"filename":    art.Filename,
		"contentType": art.ContentType,
		"sizeBytes":   len(art.Data),
		"sentAt":      time.Now().UTC().Format(time.RFC3339),
	}
	metaJSON, _ := json.Marshal(metaMap)
	_ = mw.WriteField("metadata", string(metaJSON))

	partHdr := make(textproto.MIMEHeader)
	partHdr.Set("Content-Disposition", fmt.Sprintf(`form-data; name="file"; filename=%q`, filepath.Base(art.Filename)))
	ct := art.ContentType
	if ct == "" {
		ct = "application/octet-stream"
	}
	partHdr.Set("Content-Type", ct)
	fw, err := mw.CreatePart(partHdr)
	if err != nil {
		return nil, err
	}
	if _, err := fw.Write(art.Data); err != nil {
		return nil, err
	}
	if err := mw.Close(); err != nil {
		return nil, err
	}

	payloadBytes := body.Bytes()
	reqCtx, cancel := context.WithTimeout(ctx, webhookTimeout)
	defer cancel()

	req, err := http.NewRequestWithContext(reqCtx, http.MethodPost, u.String(), bytes.NewReader(payloadBytes))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.Header.Set("User-Agent", "DioptraEngine-Publisher/1.3")

	for k, v := range dest.Headers {
		if strings.TrimSpace(k) == "" {
			continue
		}
		expanded := envVarToken.ReplaceAllStringFunc(v, func(m string) string {
			sub := envVarToken.FindStringSubmatch(m)
			return os.Getenv(sub[1])
		})
		req.Header.Set(k, expanded)
	}

	if envName := strings.TrimSpace(dest.SecretEnv); envName != "" {
		if secret := os.Getenv(envName); secret != "" {
			mac := hmac.New(sha256.New, []byte(secret))
			_, _ = mac.Write(payloadBytes)
			req.Header.Set("X-Dioptra-Signature", "sha256="+hex.EncodeToString(mac.Sum(nil)))
		}
	}

	client := newSafeWebhookClient(dest.AllowInternal)
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("enviando a webhook %s: %w", dest.ID, err)
	}
	defer resp.Body.Close()

	respBytes, _ := io.ReadAll(io.LimitReader(resp.Body, maxWebhookRespBytes))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("webhook %s devolvió HTTP %d: %s", dest.ID, resp.StatusCode, strings.TrimSpace(string(respBytes)))
	}

	returnedURL := ""
	var parsed map[string]any
	if json.Unmarshal(respBytes, &parsed) == nil {
		for _, key := range []string{"url", "webViewLink", "link"} {
			if s, ok := parsed[key].(string); ok && isSafeWebURL(s) {
				returnedURL = s
				break
			}
		}
	} else if m := stdoutURLRe.FindString(string(respBytes)); isSafeWebURL(m) {
		returnedURL = m
	}

	return &SendResult{
		OK:     true,
		DestID: dest.ID,
		Label:  dest.Label,
		Kind:   dest.Kind,
		Format: art.Format,
		URL:    returnedURL,
	}, nil
}

func newSafeWebhookClient(allowInternal bool) *http.Client {
	dialer := &net.Dialer{Timeout: 10 * time.Second}
	tr := &http.Transport{
		DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			if allowInternal {
				return dialer.DialContext(ctx, network, addr)
			}
			host, port, err := net.SplitHostPort(addr)
			if err != nil {
				return nil, err
			}
			ips, err := net.DefaultResolver.LookupIPAddr(ctx, host)
			if err != nil {
				return nil, err
			}
			if len(ips) == 0 {
				return nil, errors.New("sin dirección IP resuelta")
			}
			for _, ipAddr := range ips {
				if isDisallowedWebhookIP(ipAddr.IP) {
					return nil, fmt.Errorf("bloqueo anti-SSRF: IP privada/interna %s no permitida sin allowInternal: true", ipAddr.IP.String())
				}
			}
			return dialer.DialContext(ctx, network, net.JoinHostPort(ips[0].IP.String(), port))
		},
	}
	return &http.Client{
		Transport: tr,
		Timeout:   webhookTimeout,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 3 {
				return errors.New("demasiadas redirecciones")
			}
			if !allowInternal && strings.ToLower(req.URL.Scheme) != "https" {
				return errors.New("redirección hacia esquema no HTTPS bloqueada")
			}
			return nil
		},
	}
}

func isDisallowedWebhookIP(ip net.IP) bool {
	if ip == nil {
		return true
	}
	if ip.IsLoopback() || ip.IsPrivate() || ip.IsUnspecified() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsMulticast() {
		return true
	}
	// CGNAT 100.64.0.0/10 (RFC 6598 / Tailscale) bloqueado salvo allowInternal: true
	if ip4 := ip.To4(); ip4 != nil {
		if ip4[0] == 100 && ip4[1] >= 64 && ip4[1] <= 127 {
			return true
		}
		if ip4[0] == 169 && ip4[1] == 254 {
			return true
		}
	}
	return false
}

func sendToCommand(ctx context.Context, dest Destination, art Artifact) (*SendResult, error) {
	ext := "." + strings.TrimPrefix(art.Format, ".")
	tmp, err := os.CreateTemp("", "dioptra-share-*"+ext)
	if err != nil {
		return nil, fmt.Errorf("creando archivo temporal para command: %w", err)
	}
	tmpPath := tmp.Name()
	defer func() { _ = os.Remove(tmpPath) }()

	if _, err := tmp.Write(art.Data); err != nil {
		_ = tmp.Close()
		return nil, err
	}
	if err := tmp.Close(); err != nil {
		return nil, err
	}

	replacer := strings.NewReplacer(
		"{file}", tmpPath,
		"{format}", art.Format,
		"{project}", art.Project,
		"{slug}", art.Slug,
		"{title}", art.Title,
		"{id}", art.ID,
		"{targetType}", art.TargetType,
		"{filename}", art.Filename,
	)
	resolvedArgs := make([]string, len(dest.Args))
	for i, a := range dest.Args {
		resolvedArgs[i] = replacer.Replace(a)
	}

	cmdCtx, cancel := context.WithTimeout(ctx, commandTimeout)
	defer cancel()

	// Invocación directa de proceso sin shell (cero interpolación de comandos).
	cmd := exec.CommandContext(cmdCtx, expandTilde(dest.Program), resolvedArgs...)
	var stdout, stderr cappedBuffer
	stdout.max = maxCommandOutputBytes
	stderr.max = maxCommandOutputBytes
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	if err := cmd.Run(); err != nil {
		errMsg := strings.TrimSpace(stderr.String())
		if errMsg == "" {
			errMsg = strings.TrimSpace(stdout.String())
		}
		return nil, fmt.Errorf("comando %q falló (%v): %s", dest.ID, err, errMsg)
	}

	matches := stdoutURLRe.FindAllString(stdout.String(), -1)
	returnedURL := ""
	for i := len(matches) - 1; i >= 0; i-- {
		if isSafeWebURL(matches[i]) {
			returnedURL = matches[i]
			break
		}
	}

	return &SendResult{
		OK:     true,
		DestID: dest.ID,
		Label:  dest.Label,
		Kind:   dest.Kind,
		Format: art.Format,
		URL:    returnedURL,
	}, nil
}

type cappedBuffer struct {
	buf bytes.Buffer
	max int
}

func (c *cappedBuffer) Write(p []byte) (int, error) {
	origLen := len(p)
	rem := c.max - c.buf.Len()
	if rem > 0 {
		if len(p) > rem {
			p = p[:rem]
		}
		_, _ = c.buf.Write(p)
	}
	return origLen, nil
}

func (c *cappedBuffer) String() string {
	return c.buf.String()
}

func expandTilde(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "~" || strings.HasPrefix(trimmed, "~/") || strings.HasPrefix(trimmed, `~\`) {
		if home, err := os.UserHomeDir(); err == nil && home != "" {
			return filepath.Join(home, trimmed[1:])
		}
	}
	return trimmed
}

func renderSafeSubpath(tpl string, art Artifact, now time.Time) string {
	norm := strings.ReplaceAll(strings.TrimSpace(tpl), `\`, "/")
	var segs []string
	for _, seg := range strings.Split(norm, "/") {
		s := replaceTemplateTokens(seg, art, art.Filename, now)
		s = export.SafeSlug(s)
		if s != "" {
			segs = append(segs, s)
		}
	}
	return strings.Join(segs, "/")
}

func replaceTemplateTokens(tpl string, art Artifact, filename string, now time.Time) string {
	r := strings.NewReplacer(
		"{project}", export.SafeSlug(art.Project),
		"{slug}", export.SafeSlug(art.Slug),
		"{format}", export.SafeSlug(art.Format),
		"{YYYY}", now.Format("2006"),
		"{MM}", now.Format("01"),
		"{DD}", now.Format("02"),
		"{filename}", url.PathEscape(filename),
	)
	return r.Replace(tpl)
}

func isSafeWebURL(raw string) bool {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Host == "" {
		return false
	}
	s := strings.ToLower(u.Scheme)
	return s == "https" || s == "http"
}

// StarterTemplateJSON devuelve una plantilla inicial comentada/deshabilitada para `dioptra publishers init`.
func StarterTemplateJSON() []byte {
	disabled := false
	cfg := FileConfig{
		Destinations: []Destination{
			{
				ID:              "drive-folder",
				Label:           "Google Drive Desktop (Carpeta Sincronizada)",
				Kind:            "folder",
				Enabled:         &disabled,
				DefaultFormat:   "pptx",
				Dir:             "~/Google Drive/Mi unidad/Dioptra",
				SubpathTemplate: "{project}/{YYYY}-{MM}",
			},
			{
				ID:            "slides-webhook",
				Label:         "Google Slides / Apps Script Webhook",
				Kind:          "webhook",
				Enabled:       &disabled,
				DefaultFormat: "pptx",
				URL:           "https://script.google.com/macros/s/REEMPLAZAR_DEPLOYMENT_ID/exec",
				SecretEnv:     "DIOPTRA_WEBHOOK_SECRET",
			},
			{
				ID:            "confluence-cli",
				Label:         "Confluence (Adjuntar Deck .pptx)",
				Kind:          "command",
				Enabled:       &disabled,
				DefaultFormat: "pptx",
				Program:       "node",
				Args:          []string{"integrations/publishers/confluence-attach.mjs", "--file", "{file}", "--project", "{project}", "--title", "{title}"},
			},
		},
	}
	out, _ := json.MarshalIndent(cfg, "", "  ")
	return append(out, '\n')
}
