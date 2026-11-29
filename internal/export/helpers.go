package export

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"unicode"

	"dioptra/internal/contract"
	"dioptra/internal/e2e"
	"dioptra/internal/store"
)

const (
	MaxStaticAssetBytes = 8 << 20  // 8 MiB por HTML/CSS/JS/PNG/SVG del lienzo
	MaxMediaAssetBytes  = 64 << 20 // 64 MiB por archivo multimedia (.mp4/.webm/.mp3/.wav)
)

// SafeSlug genera un identificador de archivo seguro y legible sin separadores de ruta.
func SafeSlug(raw string) string {
	s := strings.TrimSpace(strings.ToLower(raw))
	var b strings.Builder
	lastDash := false
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
			lastDash = false
		case unicode.IsLetter(r) || unicode.IsDigit(r):
			mapped := foldSpanishRune(r)
			if mapped != 0 {
				b.WriteRune(mapped)
				lastDash = false
			}
		default:
			if !lastDash && b.Len() > 0 {
				b.WriteByte('-')
				lastDash = true
			}
		}
	}
	out := strings.Trim(b.String(), "-")
	if out == "" {
		return "dioptra-export"
	}
	if len(out) > 72 {
		out = strings.Trim(out[:72], "-")
	}
	return out
}

func foldSpanishRune(r rune) rune {
	switch r {
	case 'á', 'à', 'ä', 'â':
		return 'a'
	case 'é', 'è', 'ë', 'ê':
		return 'e'
	case 'í', 'ì', 'ï', 'î':
		return 'i'
	case 'ó', 'ò', 'ö', 'ô':
		return 'o'
	case 'ú', 'ù', 'ü', 'û':
		return 'u'
	case 'ñ':
		return 'n'
	default:
		if r < 128 {
			return r
		}
		return 0
	}
}

// RedactEnvelope clona el sobre y aplica e2e.RedactText sobre el contenido textual
// sin corromper claves estructurales del Contrato B ni geometría SVG.
func RedactEnvelope(env *contract.Envelope) (*contract.Envelope, error) {
	if env == nil {
		return nil, errors.New("envelope nulo")
	}
	cloned, err := contract.CloneEnvelope(env)
	if err != nil {
		return nil, err
	}
	cloned.Report.Title = e2e.RedactText(cloned.Report.Title)
	cloned.Report.Excerpt = e2e.RedactText(cloned.Report.Excerpt)
	cloned.Report.LastChange = e2e.RedactText(cloned.Report.LastChange)
	redactBlockSlice(cloned.Report.Blocks)
	return cloned, nil
}

// ErrInvalidBlockPath indica una ruta de bloque mal formada o fuera de rango.
var ErrInvalidBlockPath = errors.New("ruta de bloque inválida o fuera de rango")

// ScopeEnvelopeToBlockPath recorta un sobre de reporte a una sección o bloque específico
// identificado por su ruta punteada (p. ej. "0", "2", "2.1").
// Cuando el destino es una sección colapsable (t="section"), exporta ÚNICAMENTE su contenido
// interno (blocks[]) usando el título de la sección como encabezado limpio, sin envolverlo
// en el resto del reporte ni en el cromo colapsable.
func ScopeEnvelopeToBlockPath(env *contract.Envelope, blockPath string) (*contract.Envelope, string, error) {
	if env == nil {
		return nil, "", errors.New("envelope nulo")
	}
	clean := strings.TrimSpace(blockPath)
	if clean == "" {
		cloned, err := contract.CloneEnvelope(env)
		return cloned, "", err
	}
	parts := strings.Split(clean, ".")
	if len(parts) > 8 {
		return nil, "", fmt.Errorf("%w: profundidad máxima 8 (%q)", ErrInvalidBlockPath, clean)
	}

	cloned, err := contract.CloneEnvelope(env)
	if err != nil {
		return nil, "", err
	}

	curList := cloned.Report.Blocks
	var target map[string]any
	nearestTitle := strings.TrimSpace(cloned.Report.Title)

	for i, p := range parts {
		if p == "" {
			return nil, "", fmt.Errorf("%w: segmento vacío en %q", ErrInvalidBlockPath, clean)
		}
		idx, convErr := strconv.Atoi(p)
		if convErr != nil || idx < 0 || idx >= len(curList) {
			return nil, "", fmt.Errorf("%w: índice %q fuera de rango en %q", ErrInvalidBlockPath, p, clean)
		}
		blk := curList[idx]
		if t := strings.TrimSpace(strVal(blk["title"])); t != "" {
			nearestTitle = t
		}
		if i == len(parts)-1 {
			target = blk
			break
		}
		if strVal(blk["t"]) != "section" {
			return nil, "", fmt.Errorf("%w: el bloque intermedio %q no es una sección", ErrInvalidBlockPath, p)
		}
		curList = sliceOfMaps(blk["blocks"])
	}

	if target == nil {
		return nil, "", fmt.Errorf("%w: bloque no encontrado (%q)", ErrInvalidBlockPath, clean)
	}

	cloned.Report.Excerpt = ""
	cloned.Report.LastChange = ""

	blockType := strVal(target["t"])
	var scopeSlug string
	if blockType == "section" {
		secTitle := strings.TrimSpace(strVal(target["title"]))
		if secTitle != "" {
			cloned.Report.Title = secTitle
			scopeSlug = SafeSlug(secTitle)
		} else {
			scopeSlug = "seccion-" + strings.ReplaceAll(clean, ".", "-")
		}
		inner := sliceOfMaps(target["blocks"])
		if inner == nil {
			inner = []map[string]any{}
		}
		cloned.Report.Blocks = inner
	} else {
		if nearestTitle != "" {
			cloned.Report.Title = nearestTitle
		}
		label := blockType
		switch blockType {
		case "diagram":
			label = "diagrama"
		case "canvas":
			label = "lienzo"
		case "table":
			label = "tabla"
		}
		scopeSlug = SafeSlug(cloned.Report.Title + "-" + label)
		cloned.Report.Blocks = []map[string]any{target}
	}

	return cloned, scopeSlug, nil
}

func redactBlockSlice(blocks []map[string]any) {
	preserveKeys := map[string]bool{
		"t": true, "sev": true, "kind": true, "lang": true, "svg": true,
		"id": true, "key": true, "type": true, "sort": true, "direction": true,
		"src_url": true, "c": true,
	}
	var walk func(k string, v any) any
	walk = func(k string, v any) any {
		switch x := v.(type) {
		case string:
			if preserveKeys[k] {
				return x
			}
			return e2e.RedactText(x)
		case map[string]any:
			for mk, mv := range x {
				x[mk] = walk(mk, mv)
			}
			return x
		case []map[string]any:
			for i := range x {
				for mk, mv := range x[i] {
					x[i][mk] = walk(mk, mv)
				}
			}
			return x
		case []any:
			for i, item := range x {
				x[i] = walk("", item)
			}
			return x
		default:
			return v
		}
	}
	for i := range blocks {
		for k, v := range blocks[i] {
			blocks[i][k] = walk(k, v)
		}
	}
}

// RedactAnnotations devuelve una copia redactada de las anotaciones de un lienzo.
func RedactAnnotations(list []store.CanvasAnnotation) []store.CanvasAnnotation {
	out := make([]store.CanvasAnnotation, len(list))
	for i, a := range list {
		cp := a
		cp.Comment = e2e.RedactText(a.Comment)
		cp.TargetText = e2e.RedactText(a.TargetText)
		cp.ResolutionNote = e2e.RedactText(a.ResolutionNote)
		cp.Author = e2e.RedactText(a.Author)
		if a.Geometry == nil {
			cp.Geometry = map[string]any{}
		}
		out[i] = cp
	}
	return out
}

// CleanRelPath valida una ruta relativa con '/' sin '..', NUL ni prefijos de unidad.
func CleanRelPath(raw string) (string, bool) {
	if strings.TrimSpace(raw) == "" || strings.ContainsRune(raw, 0) || strings.Contains(raw, ":") {
		return "", false
	}
	p := strings.ReplaceAll(raw, `\`, "/")
	p = strings.TrimPrefix(p, "./")
	if strings.HasPrefix(p, "/") || filepath.IsAbs(raw) || filepath.VolumeName(raw) != "" {
		return "", false
	}
	for _, seg := range strings.Split(p, "/") {
		if seg == ".." {
			return "", false
		}
	}
	c := path.Clean(p)
	if c == "." || c == "" || c == "/" {
		return "", false
	}
	return c, true
}

// IsBlockedPath bloquea archivos sensibles (.git, .env*, llaves privadas y secretos).
func IsBlockedPath(rel string) bool {
	segs := strings.Split(strings.ToLower(strings.ReplaceAll(rel, `\`, "/")), "/")
	for _, s := range segs {
		if s == ".git" || s == "node_modules" {
			return true
		}
	}
	if len(segs) == 0 {
		return true
	}
	name := segs[len(segs)-1]
	switch {
	case strings.HasPrefix(name, ".env"),
		strings.HasPrefix(name, "id_rsa"),
		strings.HasPrefix(name, "secrets."):
		return true
	}
	for _, ext := range []string{".pem", ".key", ".pfx", ".p12", ".kdbx"} {
		if strings.HasSuffix(name, ext) {
			return true
		}
	}
	return false
}

// IsMediaExt indica si la extensión corresponde a video/audio local soportado.
func IsMediaExt(ext string) bool {
	switch strings.ToLower(ext) {
	case ".mp4", ".webm", ".ogg", ".ogv", ".mp3", ".wav", ".m4a":
		return true
	default:
		return false
	}
}

// OpenContainedFile abre un archivo regular contenido estrictamente dentro de rootDir
// resolviendo symlinks y aplicando el tope de tamaño indicado.
func OpenContainedFile(rootDir, rel string, maxBytes int64) (*os.File, os.FileInfo, error) {
	cleanRel, ok := CleanRelPath(rel)
	if !ok || IsBlockedPath(cleanRel) {
		return nil, nil, errors.New("ruta bloqueada o inválida")
	}
	realRoot, err := filepath.EvalSymlinks(rootDir)
	if err != nil {
		return nil, nil, err
	}
	realPath, err := filepath.EvalSymlinks(filepath.Join(realRoot, filepath.FromSlash(cleanRel)))
	if err != nil {
		return nil, nil, err
	}
	inner, err := filepath.Rel(realRoot, realPath)
	if err != nil || inner == ".." || strings.HasPrefix(inner, ".."+string(filepath.Separator)) || filepath.IsAbs(inner) {
		return nil, nil, errors.New("ruta fuera del directorio permitido")
	}
	if IsBlockedPath(filepath.ToSlash(inner)) {
		return nil, nil, errors.New("archivo bloqueado por política de seguridad")
	}
	fi, err := os.Stat(realPath)
	if err != nil {
		return nil, nil, err
	}
	if !fi.Mode().IsRegular() || fi.Size() > maxBytes {
		return nil, nil, fmt.Errorf("archivo no regular o excede límite (%d bytes)", maxBytes)
	}
	f, err := os.Open(realPath)
	if err != nil {
		return nil, nil, err
	}
	return f, fi, nil
}

// ReadContainedFile lee en memoria un archivo contenido dentro de rootDir con tope estricto.
func ReadContainedFile(rootDir, rel string, maxBytes int64) ([]byte, error) {
	if maxBytes <= 0 {
		maxBytes = MaxStaticAssetBytes
	}
	f, _, err := OpenContainedFile(rootDir, rel, maxBytes)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxBytes+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > maxBytes {
		return nil, errors.New("archivo excede límite")
	}
	return data, nil
}

// ListContainedCanvasFiles recorre rootDir de forma segura omitiendo symlinks externos
// y archivos bloqueados, devolviendo rutas relativas con '/'.
func ListContainedCanvasFiles(rootDir string) ([]string, error) {
	realRoot, err := filepath.EvalSymlinks(rootDir)
	if err != nil {
		return nil, err
	}
	var files []string
	err = filepath.WalkDir(realRoot, func(cur string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return nil
		}
		relOS, err := filepath.Rel(realRoot, cur)
		if err != nil || relOS == "." {
			return nil
		}
		rel := filepath.ToSlash(relOS)
		if d.IsDir() {
			if IsBlockedPath(rel) {
				return filepath.SkipDir
			}
			return nil
		}
		if IsBlockedPath(rel) {
			return nil
		}
		maxB := int64(MaxStaticAssetBytes)
		if IsMediaExt(path.Ext(rel)) {
			maxB = MaxMediaAssetBytes
		}
		f, _, err := OpenContainedFile(realRoot, rel, maxB)
		if err != nil {
			return nil
		}
		_ = f.Close()
		files = append(files, rel)
		return nil
	})
	return files, err
}

// SynthesizeMarkdown reconstruye Markdown GFM limpio desde un Envelope cuando no hay .md crudo.
func SynthesizeMarkdown(env *contract.Envelope) string {
	if env == nil {
		return ""
	}
	var b strings.Builder
	fmt.Fprintf(&b, "# %s\n\n", env.Report.Title)
	if env.Report.Project != "" || env.Report.TS != "" {
		fmt.Fprintf(&b, "_Proyecto: `%s` · Fecha: `%s`_\n\n", env.Report.Project, env.Report.TS)
	}
	writeBlocksMarkdown(&b, env.Report.Blocks, 2)
	return strings.TrimSpace(b.String()) + "\n"
}

func writeBlocksMarkdown(b *strings.Builder, blocks []map[string]any, headingLevel int) {
	for _, blk := range blocks {
		t, _ := blk["t"].(string)
		switch t {
		case "prose":
			if title, _ := blk["title"].(string); strings.TrimSpace(title) != "" {
				fmt.Fprintf(b, "%s %s\n\n", strings.Repeat("#", min(6, headingLevel)), strings.TrimSpace(title))
			}
			if md, _ := blk["md"].(string); strings.TrimSpace(md) != "" {
				b.WriteString(strings.TrimSpace(md))
				b.WriteString("\n\n")
			}
		case "kpi":
			for _, it := range sliceOfMaps(blk["items"]) {
				lbl := strVal(it["label"])
				val := strVal(it["value"])
				unit := strVal(it["unit"])
				delta := strVal(it["delta"])
				line := fmt.Sprintf("- **%s:** %s", lbl, strings.TrimSpace(val+" "+unit))
				if delta != "" {
					line += fmt.Sprintf(" (%s)", delta)
				}
				b.WriteString(line + "\n")
			}
			b.WriteByte('\n')
		case "callout":
			sev := strings.ToUpper(strVal(blk["sev"]))
			if sev == "" {
				sev = "INFO"
			}
			fmt.Fprintf(b, "> [!%s] %s\n", sev, strVal(blk["title"]))
			for _, line := range strings.Split(strVal(blk["body"]), "\n") {
				fmt.Fprintf(b, "> %s\n", line)
			}
			b.WriteByte('\n')
		case "table":
			cols := sliceOfMaps(blk["cols"])
			rows := sliceOfMaps(blk["rows"])
			if len(cols) > 0 {
				var hdrs, sep []string
				for _, c := range cols {
					hdrs = append(hdrs, strVal(c["label"]))
					sep = append(sep, "---")
				}
				fmt.Fprintf(b, "| %s |\n| %s |\n", strings.Join(hdrs, " | "), strings.Join(sep, " | "))
				for _, r := range rows {
					var cells []string
					for _, c := range cols {
						cells = append(cells, strings.ReplaceAll(strVal(r[strVal(c["key"])]), "\n", " "))
					}
					fmt.Fprintf(b, "| %s |\n", strings.Join(cells, " | "))
				}
				b.WriteByte('\n')
			}
		case "code":
			lang := strVal(blk["lang"])
			fmt.Fprintf(b, "```%s\n%s\n```\n\n", lang, strVal(blk["src"]))
		case "checklist":
			for _, it := range sliceOfMaps(blk["items"]) {
				mark := " "
				if done, _ := it["done"].(bool); done {
					mark = "x"
				}
				owner := strVal(it["owner"])
				if owner != "" {
					owner = " " + owner
				}
				fmt.Fprintf(b, "- [%s] %s%s\n", mark, strVal(it["text"]), owner)
			}
			b.WriteByte('\n')
		case "section":
			title := strVal(blk["title"])
			if title != "" {
				fmt.Fprintf(b, "%s %s\n\n", strings.Repeat("#", min(6, headingLevel)), title)
			}
			writeBlocksMarkdown(b, sliceOfMaps(blk["blocks"]), min(6, headingLevel+1))
		case "diagram":
			if strVal(blk["kind"]) == "mermaid" && strings.TrimSpace(strVal(blk["src"])) != "" {
				fmt.Fprintf(b, "```mermaid\n%s\n```\n\n", strings.TrimSpace(strVal(blk["src"])))
			} else if nodes := sliceOfMaps(blk["nodes"]); len(nodes) > 0 {
				b.WriteString("**Diagrama:** ")
				var names []string
				for _, n := range nodes {
					names = append(names, strVal(n["label"]))
				}
				b.WriteString(strings.Join(names, " → ") + "\n\n")
			}
		}
	}
}

func sliceOfMaps(v any) []map[string]any {
	switch x := v.(type) {
	case []map[string]any:
		return x
	case []any:
		out := make([]map[string]any, 0, len(x))
		for _, item := range x {
			if m, ok := item.(map[string]any); ok {
				out = append(out, m)
			}
		}
		return out
	default:
		return nil
	}
}

func strVal(v any) string {
	if v == nil {
		return ""
	}
	switch x := v.(type) {
	case string:
		return x
	default:
		return fmt.Sprintf("%v", x)
	}
}
