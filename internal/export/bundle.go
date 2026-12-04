package export

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io/fs"
	"path"
	"regexp"
	"strings"
	"sync"

	"dioptra/internal/contract"
	"dioptra/internal/e2e"
	"dioptra/internal/store"
	"dioptra/ui"
)

var (
	esmSideImportRe  = regexp.MustCompile(`(?m)^\s*import\s+['"][^'"]+['"]\s*;?\s*$`)
	esmNamedImportRe = regexp.MustCompile(`(?ms)^\s*import\s*\{([^}]+)\}\s*from\s*['"]([^'"]+)['"]\s*;?`)
	esmExportFnRe    = regexp.MustCompile(`(?m)^(\s*)export\s+(async\s+)?function\s+([A-Za-z0-9_$]+)`)
	esmExportClsRe   = regexp.MustCompile(`(?m)^(\s*)export\s+class\s+([A-Za-z0-9_$]+)`)
	esmExportVarRe   = regexp.MustCompile(`(?m)^(\s*)export\s+(const|let|var)\s+([A-Za-z0-9_$]+)`)

	uiBundleOnce sync.Once
	uiBundleJS   string
	uiBundleCSS  string
	uiBundleErr  error
)

var standaloneComponentOrder = []string{
	"shared.js",
	"dioptra-sigil.js",
	"kpi-grid.js",
	"severity-callout.js",
	"data-table.js",
	"collapsible-section.js",
	"code-view.js",
	"diagram-block.js",
	"action-checklist.js",
	"prose-block.js",
	"free-canvas.js",
	"dx-tooltip.js",
	"dx-evidence.js",
	"canvas-annotator.js",
	"dx-share-menu.js",
	"dx-edit-eye.js",
	"dx-design-canvas.js",
	"dx-sessions.js",
	"dx-timeline.js",
	"dx-report.js",
	"dx-app.js",
}

// ExportReportStandaloneHTML empaqueta un reporte completo en un único archivo .html
// autónomo offline (<html data-dx-mode="preview">), rehidratando <dx-free-canvas> en
// modo srcdoc, redactando secretos y cargando mermaid.min.js solo si es necesario.
func ExportReportStandaloneHTML(
	ctx context.Context,
	env *contract.Envelope,
	lookupCanvas func(ctx context.Context, docID, blockID string) (string, bool),
) ([]byte, error) {
	if env == nil {
		return nil, errors.New("envelope nulo")
	}
	cloned, err := contract.CloneEnvelope(env)
	if err != nil {
		return nil, err
	}
	rehydrateCanvasBlocks(ctx, cloned.Report.Blocks, lookupCanvas)

	safeEnv, err := RedactEnvelope(cloned)
	if err != nil {
		return nil, err
	}
	if safeEnv.Report.ID == "" {
		safeEnv.Report.ID = "rep_standalone"
	}

	cssBundle, jsBundle, err := getStandaloneUIAssets()
	if err != nil {
		return nil, err
	}

	var mermaidScript string
	if envelopeHasMermaid(safeEnv.Report.Blocks) {
		if rawMermaid, err := fs.ReadFile(ui.Assets, "vendor/mermaid.min.js"); err == nil {
			mermaidScript = strings.ReplaceAll(string(rawMermaid), "</script", "<\\/script")
		}
	}

	envJSON, err := json.Marshal(safeEnv)
	if err != nil {
		return nil, err
	}
	safeEnvJSON := strings.ReplaceAll(string(envJSON), "</script", "<\\/script")
	safeTitle := html.EscapeString(safeEnv.Report.Title)
	if safeTitle == "" {
		safeTitle = "Reporte Técnico Dioptra"
	}

	var out strings.Builder
	out.Grow(len(cssBundle) + len(jsBundle) + len(mermaidScript) + len(safeEnvJSON) + 2048)
	out.WriteString("<!doctype html>\n")
	out.WriteString(`<html lang="es" data-theme="dark" data-dx-mode="preview">` + "\n<head>\n")
	out.WriteString(`  <meta charset="utf-8">` + "\n")
	out.WriteString(`  <meta name="viewport" content="width=device-width, initial-scale=1">` + "\n")
	fmt.Fprintf(&out, "  <title>%s — Dioptra Standalone</title>\n", safeTitle)
	if favBytes, ferr := fs.ReadFile(ui.Assets, "favicon.svg"); ferr == nil {
		favSVG := strings.TrimSpace(string(favBytes))
		favURI := "data:image/svg+xml," + strings.NewReplacer(
			"\r", "",
			"\n", "",
			"#", "%23",
			"\"", "'",
			"<", "%3C",
			">", "%3E",
			" ", "%20",
		).Replace(favSVG)
		fmt.Fprintf(&out, "  <link id=\"dx-favicon\" rel=\"icon\" type=\"image/svg+xml\" href=\"%s\">\n", favURI)
	}
	out.WriteString("  <style>\n")
	out.WriteString(strings.ReplaceAll(cssBundle, "</style", "<\\/style"))
	out.WriteString("\n    /* Ocultar barra lateral vacía cuando el bundle contiene un único reporte */\n")
	out.WriteString("    dx-app[data-standalone-single=\"true\"] .dx-shell { grid-template-columns: minmax(0, 1fr) !important; }\n")
	out.WriteString("    dx-app[data-standalone-single=\"true\"] dx-timeline,\n")
	out.WriteString("    dx-app[data-standalone-single=\"true\"] .dx-splitter,\n")
	out.WriteString("    dx-app[data-standalone-single=\"true\"] .dx-drawer-open { display: none !important; }\n")
	out.WriteString("    dx-app[data-standalone-single=\"true\"] .dx-shell > dx-report { grid-column: 1 !important; }\n")
	out.WriteString("  </style>\n</head>\n<body>\n")
	out.WriteString(`  <dx-app id="app" data-standalone-single="true"></dx-app>` + "\n")
	if mermaidScript != "" {
		out.WriteString("  <script>\n")
		out.WriteString(mermaidScript)
		out.WriteString("\n  </script>\n")
	}
	out.WriteString("  <script>\n")
	out.WriteString(strings.ReplaceAll(jsBundle, "</script", "<\\/script"))
	out.WriteString("\n(function(){\n")
	fmt.Fprintf(&out, "  const env = %s;\n", safeEnvJSON)
	out.WriteString("  const app = document.getElementById('app');\n")
	out.WriteString("  if (app && typeof app.loadReports === 'function') {\n")
	out.WriteString("    app.loadReports([env], env.report && env.report.id ? env.report.id : 'rep_standalone');\n")
	out.WriteString("  }\n")
	out.WriteString("})();\n  </script>\n</body>\n</html>\n")

	return []byte(out.String()), nil
}

func rehydrateCanvasBlocks(
	ctx context.Context,
	blocks []map[string]any,
	lookupCanvas func(ctx context.Context, docID, blockID string) (string, bool),
) {
	for _, b := range blocks {
		t, _ := b["t"].(string)
		if t == "canvas" {
			hasHTML := strings.TrimSpace(strVal(b["html"])) != ""
			if !hasHTML && lookupCanvas != nil {
				if docID, blockID, ok := parseCanvasSrcRoute(strVal(b["src"])); ok {
					if rawHTML, ok := lookupCanvas(ctx, docID, blockID); ok {
						b["html"] = rawHTML
					}
				}
			}
			delete(b, "src")
		}
		if sub := sliceOfMaps(b["blocks"]); len(sub) > 0 {
			rehydrateCanvasBlocks(ctx, sub, lookupCanvas)
		}
	}
}

func envelopeHasMermaid(blocks []map[string]any) bool {
	for _, b := range blocks {
		if strVal(b["t"]) == "diagram" && strVal(b["kind"]) == "mermaid" {
			return true
		}
		if sub := sliceOfMaps(b["blocks"]); len(sub) > 0 {
			if envelopeHasMermaid(sub) {
				return true
			}
		}
	}
	return false
}

func getStandaloneUIAssets() (string, string, error) {
	uiBundleOnce.Do(func() {
		tokBytes, err := fs.ReadFile(ui.Assets, "styles/tokens.css")
		if err != nil {
			uiBundleErr = fmt.Errorf("leyendo tokens.css: %w", err)
			return
		}
		shellBytes, err := fs.ReadFile(ui.Assets, "styles/shell.css")
		if err != nil {
			uiBundleErr = fmt.Errorf("leyendo shell.css: %w", err)
			return
		}
		uiBundleCSS = string(tokBytes) + "\n" + string(shellBytes)

		var js strings.Builder
		js.WriteString("(function(){\n  const __dxMods = Object.create(null);\n")
		for _, name := range standaloneComponentOrder {
			raw, err := fs.ReadFile(ui.Assets, "components/"+name)
			if err != nil {
				// Permite compilar aunque algún módulo opcional aún no esté presente.
				continue
			}
			wrapped := transformESMModuleToIIFE("./"+name, string(raw))
			js.WriteString(wrapped)
			js.WriteByte('\n')
		}
		js.WriteString("})();")
		uiBundleJS = js.String()
	})
	return uiBundleCSS, uiBundleJS, uiBundleErr
}

func transformESMModuleToIIFE(modKey, src string) string {
	code := esmSideImportRe.ReplaceAllString(src, "")
	code = esmNamedImportRe.ReplaceAllStringFunc(code, func(m string) string {
		sub := esmNamedImportRe.FindStringSubmatch(m)
		if len(sub) != 3 {
			return m
		}
		var bindings []string
		for _, part := range strings.Split(sub[1], ",") {
			p := strings.TrimSpace(part)
			if p == "" {
				continue
			}
			if idx := strings.Index(p, " as "); idx > 0 {
				orig := strings.TrimSpace(p[:idx])
				alias := strings.TrimSpace(p[idx+4:])
				bindings = append(bindings, orig+": "+alias)
			} else {
				bindings = append(bindings, p)
			}
		}
		return fmt.Sprintf("const { %s } = __dxMods[%q] || {};", strings.Join(bindings, ", "), sub[2])
	})

	var exported []string
	seen := map[string]bool{}
	addExport := func(ident string) {
		if ident != "" && !seen[ident] {
			seen[ident] = true
			exported = append(exported, ident)
		}
	}

	code = esmExportFnRe.ReplaceAllStringFunc(code, func(m string) string {
		sub := esmExportFnRe.FindStringSubmatch(m)
		addExport(sub[3])
		return sub[1] + sub[2] + "function " + sub[3]
	})
	code = esmExportClsRe.ReplaceAllStringFunc(code, func(m string) string {
		sub := esmExportClsRe.FindStringSubmatch(m)
		addExport(sub[2])
		return sub[1] + "class " + sub[2]
	})
	code = esmExportVarRe.ReplaceAllStringFunc(code, func(m string) string {
		sub := esmExportVarRe.FindStringSubmatch(m)
		addExport(sub[3])
		return sub[1] + sub[2] + " " + sub[3]
	})

	var b strings.Builder
	fmt.Fprintf(&b, "  __dxMods[%q] = (() => {\n", modKey)
	b.WriteString(code)
	fmt.Fprintf(&b, "\n    return { %s };\n  })();", strings.Join(exported, ", "))
	return b.String()
}

// ExportCanvasStandaloneZIP construye un archivo .zip portátil y seguro (con validación
// de symlinks/contención) que incluye un visor index.html offline (Lienzo + Prototipo +
// notas de solo lectura), annotations.json redactado y todos los assets locales (.dc.html/.mp4).
func ExportCanvasStandaloneZIP(_ context.Context, canvas *store.DesignCanvas, annotations []store.CanvasAnnotation) ([]byte, error) {
	if canvas == nil {
		return nil, errors.New("lienzo nulo")
	}
	rawManifest, err := ReadContainedFile(canvas.DirPath, canvas.EntryJSON, MaxStaticAssetBytes)
	if err != nil {
		return nil, fmt.Errorf("leyendo manifiesto %s: %w", canvas.EntryJSON, err)
	}
	var manifestCheck map[string]any
	if err := json.Unmarshal(rawManifest, &manifestCheck); err != nil {
		return nil, fmt.Errorf("canvas.json inválido: %w", err)
	}

	files, err := ListContainedCanvasFiles(canvas.DirPath)
	if err != nil {
		return nil, err
	}

	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)

	for _, rel := range files {
		maxB := int64(MaxStaticAssetBytes)
		if IsMediaExt(path.Ext(rel)) {
			maxB = MaxMediaAssetBytes
		}
		data, err := ReadContainedFile(canvas.DirPath, rel, maxB)
		if err != nil {
			continue
		}
		w, err := zw.Create("canvas/" + rel)
		if err != nil {
			return nil, err
		}
		if _, err := w.Write(data); err != nil {
			return nil, err
		}
	}

	safeAnns := RedactAnnotations(annotations)
	annsJSON, err := json.MarshalIndent(safeAnns, "", "  ")
	if err != nil {
		return nil, err
	}
	if aw, err := zw.Create("annotations.json"); err == nil {
		_, _ = aw.Write(annsJSON)
	}

	assetDir := path.Dir(strings.ReplaceAll(canvas.EntryJSON, `\`, "/"))
	basePrefix := "canvas/"
	if assetDir != "." && assetDir != "" && assetDir != "/" {
		basePrefix += strings.Trim(assetDir, "/") + "/"
	}

	viewerHTML := buildOfflineCanvasViewerHTML(canvas, rawManifest, safeAnns, basePrefix)
	vw, err := zw.Create("index.html")
	if err != nil {
		return nil, err
	}
	if _, err := vw.Write([]byte(viewerHTML)); err != nil {
		return nil, err
	}

	if err := zw.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// ExportCanvasSingleBoardHTML devuelve el HTML autónomo redactado de un único tablero del lienzo.
func ExportCanvasSingleBoardHTML(canvas *store.DesignCanvas, boardFile string) ([]byte, string, error) {
	if canvas == nil {
		return nil, "", errors.New("lienzo nulo")
	}
	bf := strings.TrimSpace(boardFile)
	if bf == "" {
		return nil, "", fmt.Errorf("%w: falta boardFile", ErrInvalidBlockPath)
	}
	rawManifest, err := ReadContainedFile(canvas.DirPath, canvas.EntryJSON, MaxStaticAssetBytes)
	if err != nil {
		return nil, "", fmt.Errorf("leyendo manifiesto del lienzo: %w", err)
	}
	var manifest struct {
		Boards map[string]struct {
			Title string `json:"title"`
		} `json:"boards"`
	}
	if err := json.Unmarshal(rawManifest, &manifest); err != nil {
		return nil, "", fmt.Errorf("manifiesto canvas.json inválido: %w", err)
	}
	bm, ok := manifest.Boards[bf]
	if !ok {
		return nil, "", fmt.Errorf("%w: tablero %q no registrado en canvas.json", ErrInvalidBlockPath, bf)
	}

	assetBaseDir := path.Dir(strings.ReplaceAll(canvas.EntryJSON, `\`, "/"))
	clean := strings.TrimPrefix(strings.ReplaceAll(bf, `\`, "/"), "./")
	if assetBaseDir != "." && assetBaseDir != "" && assetBaseDir != "/" && !strings.HasPrefix(clean, assetBaseDir+"/") {
		if f, _, oErr := OpenContainedFile(canvas.DirPath, path.Join(assetBaseDir, clean), MaxStaticAssetBytes); oErr == nil {
			_ = f.Close()
			clean = path.Join(assetBaseDir, clean)
		}
	}
	rawHTML, err := ReadContainedFile(canvas.DirPath, clean, MaxStaticAssetBytes)
	if err != nil {
		return nil, "", err
	}
	label := strings.TrimSpace(bm.Title)
	if label == "" {
		label = strings.TrimSuffix(path.Base(bf), path.Ext(bf))
	}
	return []byte(e2e.RedactText(string(rawHTML))), label, nil
}

func buildOfflineCanvasViewerHTML(
	canvas *store.DesignCanvas,
	rawManifest []byte,
	anns []store.CanvasAnnotation,
	basePrefix string,
) string {
	annsBytes, _ := json.Marshal(anns)
	safeManifest := strings.ReplaceAll(string(rawManifest), "</script", "<\\/script")
	safeAnns := strings.ReplaceAll(string(annsBytes), "</script", "<\\/script")
	safeTitle := html.EscapeString(e2e.RedactText(canvas.Title))
	if safeTitle == "" {
		safeTitle = html.EscapeString(canvas.CanvasID)
	}
	prefixJSON, _ := json.Marshal(basePrefix)

	return fmt.Sprintf(`<!doctype html>
<html lang="es">
<head>
  <meta charset="utf-8">
  <meta name="viewport" content="width=device-width, initial-scale=1">
  <title>%s — Lienzo Offline Dioptra</title>
  <style>
    *, *::before, *::after { box-sizing: border-box; }
    html, body { margin: 0; height: 100vh; overflow: hidden; font-family: system-ui, -apple-system, 'Segoe UI', sans-serif; background: #0B1017; color: #F1E9D8; }
    .shell { display: flex; flex-direction: column; height: 100vh; }
    header { display: flex; align-items: center; justify-content: space-between; gap: 12px; padding: 10px 16px; background: #172230; border-bottom: 1px solid rgba(214,203,182,0.18); flex-wrap: wrap; }
    .brand { display: flex; align-items: center; gap: 10px; font-weight: 600; font-size: 14px; }
    .sub { font-family: ui-monospace, Consolas, monospace; font-size: 11px; color: #ADA390; }
    .tabs, .controls { display: flex; align-items: center; gap: 6px; flex-wrap: wrap; }
    button { height: 28px; padding: 0 10px; border-radius: 4px; border: 1px solid rgba(214,203,182,0.22); background: #121A24; color: #F1E9D8; font: 600 12px/1 inherit; cursor: pointer; }
    button:hover { background: #1E2C3D; }
    button[aria-pressed="true"], button.primary { background: #D96B27; border-color: #D96B27; color: #06080C; }
    .body { flex: 1 1 auto; min-height: 0; display: flex; overflow: hidden; }
    .stage-wrap { flex: 1 1 auto; overflow: auto; position: relative; background-color: #0B1017; background-image: radial-gradient(circle at 1px 1px, rgba(214,203,182,0.16) 1px, transparent 1.5px); background-size: 20px 20px; }
    .stage-wrap[hidden], .proto-wrap[hidden], .comments[hidden] { display: none; }
    .stage-canvas { position: relative; transform-origin: 0 0; }
    .board { position: absolute; display: flex; flex-direction: column; gap: 6px; }
    .board-head { display: flex; justify-content: space-between; font-size: 12px; font-weight: 600; color: #D6CBB6; }
    .board-head a { color: #EE823A; text-decoration: none; font-size: 11px; }
    .board-frame { background: #FFF; border-radius: 10px; overflow: hidden; border: 1px solid rgba(214,203,182,0.25); box-shadow: 0 12px 28px rgba(0,0,0,0.35); }
    .board-frame iframe { display: block; width: 100%%; height: 100%%; border: 0; }
    .note { position: absolute; padding: 14px 16px; border-radius: 10px; background: #172230; border: 1px solid rgba(214,203,182,0.22); font-size: 13px; line-height: 1.5; white-space: pre-wrap; }
    .note.title1 { background: transparent; border: 0; font-size: 26px; font-weight: 700; padding: 0; }
    .proto-wrap { flex: 1 1 auto; display: flex; gap: 16px; padding: 16px; overflow: hidden; }
    .proto-list { width: 240px; overflow-y: auto; background: #121A24; border: 1px solid rgba(214,203,182,0.18); border-radius: 6px; padding: 10px; display: flex; flex-direction: column; gap: 4px; }
    .proto-stage { flex: 1 1 auto; display: flex; align-items: center; justify-content: center; overflow: auto; }
    .device { padding: 12px; border-radius: 30px; background: #14181F; border: 2px solid #825F2E; }
    .device iframe { display: block; border: 0; border-radius: 18px; background: #FFF; }
    .comments { width: 320px; overflow-y: auto; background: #121A24; border-left: 1px solid rgba(214,203,182,0.18); padding: 12px; display: flex; flex-direction: column; gap: 8px; }
    .ann { padding: 10px; border-radius: 6px; background: #172230; border: 1px solid rgba(214,203,182,0.18); font-size: 12px; }
    .ann-meta { font-family: ui-monospace, Consolas, monospace; font-size: 11px; color: #EE823A; margin-bottom: 4px; }
  </style>
</head>
<body>
  <div class="shell">
    <header>
      <div class="brand"><span>%s</span><span class="sub" id="sub"></span></div>
      <div class="tabs" id="tabs"></div>
      <div class="controls">
        <button type="button" id="zOut">-</button>
        <span class="sub" id="zVal">45%%</span>
        <button type="button" id="zIn">+</button>
        <button type="button" class="primary" id="modeBtn">Prototipo</button>
        <button type="button" id="commBtn">Comentarios</button>
      </div>
    </header>
    <div class="body">
      <div class="stage-wrap" id="stageWrap"><div id="sizer"><div class="stage-canvas" id="stage"></div></div></div>
      <div class="proto-wrap" id="protoWrap" hidden>
        <aside class="proto-list" id="protoList"></aside>
        <div class="proto-stage"><div class="device"><iframe id="protoFrame" sandbox="allow-scripts" title="Prototipo"></iframe></div></div>
      </div>
      <aside class="comments" id="comments"></aside>
    </div>
  </div>
  <script>
  (function(){
    const manifest = %s;
    const annotations = %s;
    const basePrefix = %s;
    const pages = Array.isArray(manifest.pages) ? manifest.pages : [];
    let curPage = (manifest.launch && manifest.launch.page) || (pages[0] && pages[0].id) || '';
    let zoom = 0.45;
    let mode = 'canvas';
    let protoFile = '';
    let rawW = 1200, rawH = 900;

    const tabsEl = document.getElementById('tabs');
    const stageEl = document.getElementById('stage');
    const sizerEl = document.getElementById('sizer');
    const stageWrap = document.getElementById('stageWrap');
    const protoWrap = document.getElementById('protoWrap');
    const protoList = document.getElementById('protoList');
    const protoFrame = document.getElementById('protoFrame');
    const commentsEl = document.getElementById('comments');

    function boardsForPage() {
      const bm = manifest.boards || {};
      const order = Array.isArray(manifest.order) ? manifest.order : Object.keys(bm);
      return order.filter(f => bm[f] && (!curPage || bm[f].page === curPage)).map(f => Object.assign({ file: f }, bm[f]));
    }

    function applyZoom() {
      document.getElementById('zVal').textContent = Math.round(zoom * 100) + '%%';
      stageEl.style.transform = 'scale(' + zoom + ')';
      sizerEl.style.width = Math.ceil(rawW * zoom) + 'px';
      sizerEl.style.height = Math.ceil(rawH * zoom) + 'px';
    }

    function renderTabs() {
      tabsEl.replaceChildren();
      pages.forEach(p => {
        const b = document.createElement('button');
        b.type = 'button';
        b.textContent = p.name || p.id;
        b.setAttribute('aria-pressed', p.id === curPage ? 'true' : 'false');
        b.onclick = () => { curPage = p.id; renderTabs(); renderStage(); };
        tabsEl.appendChild(b);
      });
    }

    function openProto(file) {
      if (!file) return;
      protoFile = file;
      mode = 'proto';
      stageWrap.hidden = true;
      protoWrap.hidden = false;
      document.getElementById('modeBtn').textContent = 'Ver lienzo';
      const meta = (manifest.boards && manifest.boards[file]) || { w: 390, h: 844 };
      protoFrame.style.width = (meta.w || 390) + 'px';
      protoFrame.style.height = (meta.h || 844) + 'px';
      protoFrame.src = basePrefix + encodeURI(file);
    }

    function renderStage() {
      const boards = boardsForPage();
      const notes = Object.entries(manifest.notes || {}).filter(([,n]) => !curPage || n.page === curPage).map(([,n]) => n);
      document.getElementById('sub').textContent = boards.length + ' tableros';
      stageEl.replaceChildren();
      protoList.replaceChildren();
      if (!boards.length) return;

      let minX = Infinity, minY = Infinity, maxX = -Infinity, maxY = -Infinity;
      boards.forEach(b => {
        minX = Math.min(minX, b.x || 0); minY = Math.min(minY, (b.y || 0) - 40);
        maxX = Math.max(maxX, (b.x || 0) + (b.w || 390)); maxY = Math.max(maxY, (b.y || 0) + (b.h || 844));
      });
      notes.forEach(n => {
        minX = Math.min(minX, n.x || 0); minY = Math.min(minY, n.y || 0);
        maxX = Math.max(maxX, (n.x || 0) + (n.w || 400)); maxY = Math.max(maxY, (n.y || 0) + 180);
      });
      const ox = -minX + 80, oy = -minY + 80;
      rawW = maxX - minX + 160; rawH = maxY - minY + 160;
      stageEl.style.width = rawW + 'px'; stageEl.style.height = rawH + 'px';

      notes.forEach(n => {
        const d = document.createElement('div');
        d.className = n.kind === 'title1' ? 'note title1' : 'note';
        d.style.left = ((n.x || 0) + ox) + 'px';
        d.style.top = ((n.y || 0) + oy) + 'px';
        if (n.w) d.style.width = n.w + 'px';
        d.textContent = n.text || '';
        stageEl.appendChild(d);
      });

      boards.forEach(b => {
        const wrap = document.createElement('div');
        wrap.className = 'board';
        wrap.style.left = ((b.x || 0) + ox) + 'px';
        wrap.style.top = ((b.y || 0) + oy - 30) + 'px';
        wrap.style.width = (b.w || 390) + 'px';

        const head = document.createElement('div');
        head.className = 'board-head';
        const ttl = document.createElement('span');
        ttl.textContent = b.title || b.file;
        const lnk = document.createElement('a');
        lnk.href = basePrefix + encodeURI(b.file);
        lnk.target = '_blank';
        lnk.rel = 'noopener';
        lnk.textContent = 'Abrir';
        head.append(ttl, lnk);

        const frame = document.createElement('div');
        frame.className = 'board-frame';
        frame.style.width = (b.w || 390) + 'px';
        frame.style.height = (b.h || 844) + 'px';
        const ifr = document.createElement('iframe');
        ifr.sandbox = 'allow-scripts';
        ifr.loading = 'lazy';
        ifr.src = basePrefix + encodeURI(b.file);
        frame.appendChild(ifr);

        wrap.append(head, frame);
        stageEl.appendChild(wrap);

        const pb = document.createElement('button');
        pb.type = 'button';
        pb.textContent = b.title || b.file;
        pb.onclick = () => openProto(b.file);
        protoList.appendChild(pb);
      });
      if (!protoFile && boards[0]) protoFile = boards[0].file;
      applyZoom();
    }

    function renderComments() {
      commentsEl.replaceChildren();
      if (!annotations.length) {
        const p = document.createElement('div');
        p.className = 'sub';
        p.textContent = 'Sin comentarios registrados.';
        commentsEl.appendChild(p);
        return;
      }
      annotations.forEach((a, idx) => {
        const card = document.createElement('div');
        card.className = 'ann';
        const meta = document.createElement('div');
        meta.className = 'ann-meta';
        meta.textContent = '#' + (idx + 1) + ' · ' + a.boardFile + ' · ' + a.kind + ' (' + a.status + ')';
        const body = document.createElement('div');
        body.textContent = a.comment || '';
        card.append(meta, body);
        commentsEl.appendChild(card);
      });
    }

    document.getElementById('zOut').onclick = () => { zoom = Math.max(0.2, +(zoom - 0.1).toFixed(2)); applyZoom(); };
    document.getElementById('zIn').onclick = () => { zoom = Math.min(1.4, +(zoom + 0.1).toFixed(2)); applyZoom(); };
    document.getElementById('modeBtn').onclick = () => {
      if (mode === 'canvas') openProto(protoFile);
      else { mode = 'canvas'; protoWrap.hidden = true; stageWrap.hidden = false; document.getElementById('modeBtn').textContent = 'Prototipo'; }
    };
    document.getElementById('commBtn').onclick = () => { commentsEl.hidden = !commentsEl.hidden; };

    renderTabs();
    renderStage();
    renderComments();
  })();
  </script>
</body>
</html>
`, safeTitle, safeTitle, safeManifest, safeAnns, string(prefixJSON))
}
