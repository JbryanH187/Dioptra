package export

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"path"
	"regexp"
	"sort"
	"strings"
	"time"

	"dioptra/internal/contract"
	"dioptra/internal/e2e"
	"dioptra/internal/store"
)

const (
	pptxSlideW = 12192000 // 13.333 in (16:9 panorámico, 914400 EMU/in)
	pptxSlideH = 6858000  // 7.500 in
)

var (
	mp4RefRe   = regexp.MustCompile(`(?i)(?:src|href)\s*=\s*["']([^"']+\.mp4)(?:\?[^"']*)?["']|([A-Za-z0-9_./-]+\.mp4)`)
	imgAssetRe = regexp.MustCompile(`(?i)src\s*=\s*["']([^"']+\.(?:png|jpe?g))(?:\?[^"']*)?["']`)
	htmlTagRe  = regexp.MustCompile(`(?s)<script\b[^>]*>.*?</script>|<style\b[^>]*>.*?</style>|<[^>]+>`)
	wsCollapse = regexp.MustCompile(`\s+`)
)

// ReportPPTXOptions configura la resolución opcional y segura de medios locales al exportar un reporte.
type ReportPPTXOptions struct {
	LookupCanvasHTML func(ctx context.Context, docID, blockID string) (string, bool)
	ResolveMedia     func(ref string) (data []byte, filename string, ok bool)
}

type pptxRel struct {
	ID     string
	Type   string
	Target string
}

type pptxSlide struct {
	ShapesXML string
	Rels      []pptxRel
}

type pptxMediaItem struct {
	ZipName     string // ej. "media1.mp4" o "poster1.png"
	ContentType string
	Data        []byte
}

type pptxDeck struct {
	Title   string
	Project string
	Slides  []pptxSlide
	Media   []pptxMediaItem
	nextID  int
}

func newPPTXDeck(title, project string) *pptxDeck {
	return &pptxDeck{
		Title:   cleanXMLText(title),
		Project: cleanXMLText(project),
		nextID:  10,
	}
}

func (d *pptxDeck) allocID() int {
	d.nextID++
	return d.nextID
}

func (d *pptxDeck) addMedia(ext, contentType string, data []byte) string {
	idx := len(d.Media) + 1
	ext = strings.TrimPrefix(strings.ToLower(ext), ".")
	name := fmt.Sprintf("media%d.%s", idx, ext)
	d.Media = append(d.Media, pptxMediaItem{
		ZipName:     name,
		ContentType: contentType,
		Data:        data,
	})
	return name
}

func (d *pptxDeck) addSlide(shapesXML string, extraRels ...pptxRel) {
	rels := []pptxRel{{
		ID:     "rId1",
		Type:   "http://schemas.openxmlformats.org/officeDocument/2006/relationships/slideLayout",
		Target: "../slideLayouts/slideLayout1.xml",
	}}
	rels = append(rels, extraRels...)
	d.Slides = append(d.Slides, pptxSlide{
		ShapesXML: shapesXML,
		Rels:      rels,
	})
}

// ExportReportPPTX genera una presentación nativa OOXML (.pptx) 16:9 editable en
// PowerPoint, Google Slides y Confluence a partir de un reporte de Dioptra.
func ExportReportPPTX(ctx context.Context, env *contract.Envelope, opts ReportPPTXOptions) ([]byte, error) {
	safeEnv, err := RedactEnvelope(env)
	if err != nil {
		return nil, err
	}
	deck := newPPTXDeck(safeEnv.Report.Title, safeEnv.Report.Project)

	subtitle := safeEnv.Report.Project
	if safeEnv.Report.TS != "" {
		if subtitle != "" {
			subtitle += "  ·  "
		}
		subtitle += safeEnv.Report.TS
	}
	if safeEnv.Report.Revision > 1 {
		subtitle += fmt.Sprintf("  ·  rev %d", safeEnv.Report.Revision)
	}
	deck.addCoverSlide("REPORTE TÉCNICO DIOPTRA", safeEnv.Report.Title, subtitle)

	seenVideos := map[string]bool{}
	deck.appendReportBlocks(ctx, safeEnv.Report.ID, safeEnv.Report.Title, safeEnv.Report.Blocks, opts, seenVideos)
	return deck.encodeZIP()
}

// ExportCanvasPPTX genera un deck .pptx 16:9 desde un DesignCanvas multipantalla,
// incrustando videos .mp4 locales, imágenes y comentarios visuales abiertos/aplicados.
func ExportCanvasPPTX(ctx context.Context, canvas *store.DesignCanvas, annotations []store.CanvasAnnotation) ([]byte, error) {
	return ExportCanvasBoardPPTX(ctx, canvas, annotations, "")
}

// ExportCanvasBoardPPTX genera un deck .pptx del lienzo completo o filtrado a un único tablero (`boardFilter`).
func ExportCanvasBoardPPTX(_ context.Context, canvas *store.DesignCanvas, annotations []store.CanvasAnnotation, boardFilter string) ([]byte, error) {
	if canvas == nil {
		return nil, errors.New("lienzo nulo")
	}
	rawManifest, err := ReadContainedFile(canvas.DirPath, canvas.EntryJSON, MaxStaticAssetBytes)
	if err != nil {
		return nil, fmt.Errorf("leyendo manifiesto del lienzo: %w", err)
	}
	var manifest struct {
		Title string   `json:"title"`
		Order []string `json:"order"`
		Pages []struct {
			ID   string `json:"id"`
			Name string `json:"name"`
		} `json:"pages"`
		Boards map[string]struct {
			Title         string `json:"title"`
			Page          string `json:"page"`
			W             int    `json:"w"`
			H             int    `json:"h"`
			IsInteractive bool   `json:"is_interactive"`
		} `json:"boards"`
	}
	if err := json.Unmarshal(rawManifest, &manifest); err != nil {
		return nil, fmt.Errorf("manifiesto canvas.json inválido: %w", err)
	}

	safeAnns := RedactAnnotations(annotations)
	title := strings.TrimSpace(manifest.Title)
	if title == "" {
		title = canvas.Title
	}
	if title == "" {
		title = canvas.CanvasID
	}
	title = e2e.RedactText(title)

	deck := newPPTXDeck(title, canvas.ProjectKey)
	openCount := 0
	annsByBoard := map[string][]store.CanvasAnnotation{}
	for _, a := range safeAnns {
		if a.Status == "open" {
			openCount++
		}
		annsByBoard[a.BoardFile] = append(annsByBoard[a.BoardFile], a)
	}

	boardOrder := manifest.Order
	if len(boardOrder) == 0 {
		for k := range manifest.Boards {
			boardOrder = append(boardOrder, k)
		}
		sort.Strings(boardOrder)
	}
	if bf := strings.TrimSpace(boardFilter); bf != "" {
		bm, ok := manifest.Boards[bf]
		if !ok {
			return nil, fmt.Errorf("%w: tablero %q no existe en el lienzo", ErrInvalidBlockPath, bf)
		}
		boardOrder = []string{bf}
		if strings.TrimSpace(bm.Title) != "" {
			title = e2e.RedactText(strings.TrimSpace(bm.Title))
		}
		openCount = 0
		for _, a := range annsByBoard[bf] {
			if a.Status == "open" {
				openCount++
			}
		}
	}

	sub := fmt.Sprintf("%s  ·  %d pantallas  ·  %d comentarios abiertos", canvas.ProjectKey, len(boardOrder), openCount)
	deck.addCoverSlide("LIENZO UX MULTIPANTALLA", title, sub)

	assetBaseDir := path.Dir(strings.ReplaceAll(canvas.EntryJSON, `\`, "/"))
	if assetBaseDir == "." || assetBaseDir == "/" {
		assetBaseDir = ""
	}
	resolveRel := func(relRef string) string {
		clean := strings.TrimPrefix(strings.TrimSpace(strings.ReplaceAll(relRef, `\`, "/")), "./")
		if idx := strings.IndexByte(clean, '?'); idx >= 0 {
			clean = clean[:idx]
		}
		if assetBaseDir != "" && !strings.HasPrefix(clean, assetBaseDir+"/") {
			if f, _, err := OpenContainedFile(canvas.DirPath, path.Join(assetBaseDir, clean), MaxMediaAssetBytes); err == nil {
				_ = f.Close()
				return path.Join(assetBaseDir, clean)
			}
		}
		return clean
	}

	embeddedMP4s := map[string]bool{}
	for _, bf := range boardOrder {
		bm, ok := manifest.Boards[bf]
		if !ok {
			continue
		}
		boardRel := resolveRel(bf)
		htmlBytes, _ := ReadContainedFile(canvas.DirPath, boardRel, MaxStaticAssetBytes)
		htmlStr := string(htmlBytes)
		excerpt := extractReadableExcerpt(htmlStr, 420)

		var mp4Data []byte
		var mp4Label string
		for _, m := range mp4RefRe.FindAllStringSubmatch(htmlStr, -1) {
			cand := m[1]
			if cand == "" {
				cand = m[2]
			}
			if cand == "" {
				continue
			}
			candRel := resolveRel(cand)
			if data, err := ReadContainedFile(canvas.DirPath, candRel, MaxMediaAssetBytes); err == nil && len(data) > 0 {
				mp4Data = data
				mp4Label = path.Base(candRel)
				embeddedMP4s[candRel] = true
				break
			}
		}

		var imgData []byte
		var imgExt string
		if len(mp4Data) == 0 {
			for _, m := range imgAssetRe.FindAllStringSubmatch(htmlStr, -1) {
				if m[1] == "" {
					continue
				}
				candRel := resolveRel(m[1])
				if data, err := ReadContainedFile(canvas.DirPath, candRel, MaxStaticAssetBytes); err == nil && len(data) > 0 {
					imgData = data
					imgExt = strings.ToLower(path.Ext(candRel))
					break
				}
			}
		}

		bTitle := bm.Title
		if strings.TrimSpace(bTitle) == "" {
			bTitle = bf
		}
		metaLine := fmt.Sprintf("Archivo: %s  ·  %dx%d px", bf, max(bm.W, 390), max(bm.H, 844))
		if bm.Page != "" {
			metaLine = fmt.Sprintf("Página %s  ·  %s", bm.Page, metaLine)
		}
		if bm.IsInteractive {
			metaLine += "  ·  Prototipo interactivo"
		}

		var bullets []string
		if excerpt != "" {
			bullets = append(bullets, "Contenido visible: "+e2e.RedactText(excerpt))
		}
		for idx, ann := range annsByBoard[bf] {
			if idx >= 5 {
				bullets = append(bullets, fmt.Sprintf("… +%d anotaciones adicionales", len(annsByBoard[bf])-5))
				break
			}
			bullets = append(bullets, fmt.Sprintf("[%s · %s] %s", strings.ToUpper(ann.Kind), ann.Status, ann.Comment))
		}
		if len(bullets) == 0 {
			bullets = append(bullets, "Pantalla sin observaciones pendientes.")
		}

		if len(mp4Data) > 0 {
			deck.addSplitVideoSlide(e2e.RedactText(bTitle), metaLine, bullets, mp4Data, mp4Label)
		} else if len(imgData) > 0 {
			deck.addSplitImageSlide(e2e.RedactText(bTitle), metaLine, bullets, imgData, imgExt)
		} else {
			deck.addBulletsSlide(e2e.RedactText(bTitle), metaLine, bullets, false)
		}
	}

	// Si el directorio del lienzo contiene archivos .mp4 autónomos no referenciados directamente
	// en el HTML (p. ej. renders MP4 de motion design), añadirles una lámina multimedia dedicada.
	if allFiles, err := ListContainedCanvasFiles(canvas.DirPath); err == nil {
		for _, rel := range allFiles {
			if strings.EqualFold(path.Ext(rel), ".mp4") && !embeddedMP4s[rel] {
				if data, err := ReadContainedFile(canvas.DirPath, rel, MaxMediaAssetBytes); err == nil && len(data) > 0 {
					embeddedMP4s[rel] = true
					deck.addSplitVideoSlide(
						"Demo Multimedia · "+path.Base(rel),
						"Video .mp4 incrustado del lienzo "+canvas.CanvasID,
						[]string{
							"Archivo multimedia local empaquetado nativamente dentro del paquete OOXML (.pptx).",
							"Reproducible directamente en PowerPoint, Google Slides (vía Google Drive) y Confluence.",
						},
						data,
						path.Base(rel),
					)
				}
			}
		}
	}

	return deck.encodeZIP()
}

func (d *pptxDeck) appendReportBlocks(
	ctx context.Context,
	reportID string,
	sectionTitle string,
	blocks []map[string]any,
	opts ReportPPTXOptions,
	seenVideos map[string]bool,
) {
	curHeading := sectionTitle
	for _, blk := range blocks {
		t, _ := blk["t"].(string)
		switch t {
		case "section":
			secTitle := strings.TrimSpace(strVal(blk["title"]))
			if secTitle == "" {
				secTitle = curHeading
			}
			d.appendReportBlocks(ctx, reportID, secTitle, sliceOfMaps(blk["blocks"]), opts, seenVideos)

		case "kpi":
			items := sliceOfMaps(blk["items"])
			for start := 0; start < len(items); start += 6 {
				end := min(len(items), start+6)
				d.addKPISlide(curHeading, items[start:end])
			}

		case "callout":
			d.addCalloutSlide(curHeading, blk)

		case "table":
			cols := sliceOfMaps(blk["cols"])
			rows := sliceOfMaps(blk["rows"])
			if len(cols) > 0 {
				const maxRowsPerSlide = 8
				if len(rows) == 0 {
					d.addTableSlide(curHeading, cols, nil, "")
				} else {
					for start := 0; start < len(rows); start += maxRowsPerSlide {
						end := min(len(rows), start+maxRowsPerSlide)
						sub := ""
						if len(rows) > maxRowsPerSlide {
							sub = fmt.Sprintf("Filas %d–%d de %d", start+1, end, len(rows))
						}
						d.addTableSlide(curHeading, cols, rows[start:end], sub)
					}
				}
			}

		case "checklist":
			items := sliceOfMaps(blk["items"])
			if len(items) > 0 {
				cols := []map[string]any{
					{"key": "done", "label": "Estado", "type": "text"},
					{"key": "text", "label": "Acción / Entregable", "type": "text"},
					{"key": "owner", "label": "Responsable", "type": "text"},
				}
				rows := make([]map[string]any, 0, len(items))
				for _, it := range items {
					st := "☐ Pendiente"
					if done, _ := it["done"].(bool); done {
						st = "☑ Completado"
					}
					rows = append(rows, map[string]any{
						"done":  st,
						"text":  stripMarkdownInline(strVal(it["text"])),
						"owner": strVal(it["owner"]),
					})
				}
				const maxChk = 8
				for start := 0; start < len(rows); start += maxChk {
					end := min(len(rows), start+maxChk)
					d.addTableSlide(curHeading+" · Checklist", cols, rows[start:end], "")
				}
			}

		case "diagram":
			d.addDiagramSlide(curHeading, blk)

		case "code":
			lang := strVal(blk["lang"])
			ref := strVal(blk["ref"])
			hdr := curHeading
			if lang != "" {
				hdr = fmt.Sprintf("%s · Código (%s)", curHeading, lang)
			}
			lines := strings.Split(strings.ReplaceAll(strVal(blk["src"]), "\r\n", "\n"), "\n")
			const maxCodeLines = 16
			for start := 0; start < len(lines); start += maxCodeLines {
				end := min(len(lines), start+maxCodeLines)
				d.addBulletsSlide(hdr, ref, lines[start:end], true)
			}

		case "canvas":
			rawHTML := strVal(blk["html"])
			if rawHTML == "" && opts.LookupCanvasHTML != nil {
				if docID, blockID, ok := parseCanvasSrcRoute(strVal(blk["src"])); ok {
					if lookedUp, ok := opts.LookupCanvasHTML(ctx, docID, blockID); ok {
						rawHTML = e2e.RedactText(lookedUp)
					}
				}
			}
			embedded := false
			if opts.ResolveMedia != nil && rawHTML != "" {
				for _, m := range mp4RefRe.FindAllStringSubmatch(rawHTML, -1) {
					cand := m[1]
					if cand == "" {
						cand = m[2]
					}
					if cand == "" || seenVideos[cand] {
						continue
					}
					if data, name, ok := opts.ResolveMedia(cand); ok && len(data) > 0 {
						seenVideos[cand] = true
						excerpt := extractReadableExcerpt(rawHTML, 320)
						bullets := []string{"Vista interactiva con demostración en video (.mp4) embebida."}
						if excerpt != "" {
							bullets = append(bullets, excerpt)
						}
						d.addSplitVideoSlide(curHeading+" · Demo Interactiva", name, bullets, data, name)
						embedded = true
						break
					}
				}
			}
			if !embedded {
				excerpt := extractReadableExcerpt(rawHTML, 520)
				bullets := []string{"Componente interactivo aislado (<dx-free-canvas>)."}
				if excerpt != "" {
					bullets = append(bullets, excerpt)
				}
				d.addBulletsSlide(curHeading+" · Vista Interactiva", "", bullets, false)
			}

		default: // prose
			pTitle := strings.TrimSpace(strVal(blk["title"]))
			md := strings.TrimSpace(strVal(blk["md"]))
			if pTitle == "" && strings.HasPrefix(md, "#") && !strings.Contains(md, "\n") {
				curHeading = strings.TrimSpace(strings.TrimLeft(md, "#"))
				continue
			}
			slideTitle := curHeading
			if pTitle != "" {
				slideTitle = pTitle
				curHeading = pTitle
			}
			if opts.ResolveMedia != nil {
				for _, m := range mp4RefRe.FindAllStringSubmatch(md, -1) {
					cand := m[1]
					if cand == "" {
						cand = m[2]
					}
					if cand != "" && !seenVideos[cand] {
						if data, name, ok := opts.ResolveMedia(cand); ok && len(data) > 0 {
							seenVideos[cand] = true
							d.addSplitVideoSlide(slideTitle, name, splitProseLines(md), data, name)
							md = ""
							break
						}
					}
				}
			}
			if md == "" {
				continue
			}
			bullets := splitProseLines(md)
			const maxBullets = 9
			for start := 0; start < len(bullets); start += maxBullets {
				end := min(len(bullets), start+maxBullets)
				d.addBulletsSlide(slideTitle, "", bullets[start:end], false)
			}
		}
	}
}

func (d *pptxDeck) addCoverSlide(eyebrow, title, subtitle string) {
	var sb strings.Builder
	// Franja superior de cobre
	sb.WriteString(d.rectShape(0, 0, pptxSlideW, 91440, "D96B27", "", "", 0, false, ""))
	// Tarjeta central de obsidiana
	sb.WriteString(d.rectShape(731520, 1188720, pptxSlideW-1463040, 4480560, "121A24", "825F2E", "", 0, false, ""))
	// Eyebrow
	sb.WriteString(d.textBox(1188720, 1645920, pptxSlideW-2377440, 411480, eyebrow, 1200, true, "EE823A", false))
	// Título principal
	sb.WriteString(d.textBox(1188720, 2148840, pptxSlideW-2377440, 2011680, title, 3200, true, "F1E9D8", false))
	// Subtítulo / metadatos
	if subtitle != "" {
		sb.WriteString(d.textBox(1188720, 4389120, pptxSlideW-2377440, 640080, subtitle, 1400, false, "ADA390", true))
	}
	d.addSlide(sb.String())
}

func (d *pptxDeck) slideHeaderXML(title, subtitle string) string {
	var sb strings.Builder
	sb.WriteString(d.rectShape(0, 0, pptxSlideW, 54864, "D96B27", "", "", 0, false, ""))
	sb.WriteString(d.textBox(640080, 320040, pptxSlideW-1280160, 548640, title, 2100, true, "F1E9D8", false))
	if strings.TrimSpace(subtitle) != "" {
		sb.WriteString(d.textBox(640080, 868680, pptxSlideW-1280160, 320040, subtitle, 1100, false, "ADA390", true))
	}
	return sb.String()
}

func (d *pptxDeck) addKPISlide(title string, items []map[string]any) {
	var sb strings.Builder
	sb.WriteString(d.slideHeaderXML(title, "Indicadores Clave (KPIs)"))

	cols := min(3, max(1, len(items)))
	marginX := 640080
	gapX := 274320
	gapY := 274320
	availW := pptxSlideW - marginX*2 - gapX*(cols-1)
	cardW := availW / cols
	cardH := 2103120
	startY := 1371600

	for i, it := range items {
		col := i % cols
		row := i / cols
		x := marginX + col*(cardW+gapX)
		y := startY + row*(cardH+gapY)
		accent := pptxSevHex(strVal(it["sev"]))

		sb.WriteString(d.rectShape(x, y, cardW, cardH, "121A24", "2A394C", "", 0, false, ""))
		sb.WriteString(d.rectShape(x, y, cardW, 45720, accent, "", "", 0, false, ""))
		sb.WriteString(d.textBox(x+228600, y+182880, cardW-457200, 365760, strings.ToUpper(strVal(it["label"])), 1100, true, "EE823A", false))

		val := strings.TrimSpace(strVal(it["value"]) + " " + strVal(it["unit"]))
		sb.WriteString(d.textBox(x+228600, y+640080, cardW-457200, 731520, val, 2600, true, "F4C430", true))

		if delta := strings.TrimSpace(strVal(it["delta"])); delta != "" {
			sb.WriteString(d.textBox(x+228600, y+1463040, cardW-457200, 411480, delta, 1150, false, accent, true))
		}
	}
	d.addSlide(sb.String())
}

func (d *pptxDeck) addCalloutSlide(sectionTitle string, blk map[string]any) {
	var sb strings.Builder
	sev := strings.ToLower(strVal(blk["sev"]))
	accent := pptxSevHex(sev)
	sb.WriteString(d.slideHeaderXML(sectionTitle, strings.ToUpper(clipSevLabel(sev))))

	x, y, w, h := 640080, 1463040, pptxSlideW-1280160, 4480560
	sb.WriteString(d.rectShape(x, y, w, h, "172230", accent, "", 0, false, ""))
	sb.WriteString(d.rectShape(x, y, 91440, h, accent, "", "", 0, false, ""))

	cTitle := stripMarkdownInline(strVal(blk["title"]))
	body := stripMarkdownInline(strVal(blk["body"]))
	if ref := strings.TrimSpace(strVal(blk["ref"])); ref != "" {
		body += "\n\nUbicación: " + ref
	}
	sb.WriteString(d.textBox(x+320040, y+274320, w-548640, 640080, cTitle, 1900, true, accent, false))
	sb.WriteString(d.textBox(x+320040, y+1005840, w-548640, h-1280160, body, 1400, false, "F1E9D8", false))
	d.addSlide(sb.String())
}

func (d *pptxDeck) addTableSlide(title string, cols []map[string]any, rows []map[string]any, subtitle string) {
	var sb strings.Builder
	sb.WriteString(d.slideHeaderXML(title, subtitle))

	x := 640080
	y := 1325880
	totalW := pptxSlideW - 1280160
	colCount := len(cols)
	colW := totalW / max(1, colCount)
	rowH := 411480
	totalH := rowH * (len(rows) + 1)

	id := d.allocID()
	fmt.Fprintf(&sb, `<p:graphicFrame><p:nvGraphicFramePr><p:cNvPr id="%d" name="Table %d"/><p:cNvGraphicFramePr><a:graphicFrameLocks noGrp="1"/></p:cNvGraphicFramePr><p:nvPr/></p:nvGraphicFramePr>`, id, id)
	fmt.Fprintf(&sb, `<p:xfrm><a:off x="%d" y="%d"/><a:ext cx="%d" cy="%d"/></p:xfrm>`, x, y, totalW, totalH)
	sb.WriteString(`<a:graphic><a:graphicData uri="http://schemas.openxmlformats.org/drawingml/2006/table"><a:tbl>`)
	sb.WriteString(`<a:tblPr firstRow="1" bandRow="1"/>`)
	sb.WriteString(`<a:tblGrid>`)
	for i := range cols {
		w := colW
		if i == colCount-1 {
			w = totalW - colW*(colCount-1)
		}
		fmt.Fprintf(&sb, `<a:gridCol w="%d"/>`, w)
	}
	sb.WriteString(`</a:tblGrid>`)

	// Fila de encabezado
	fmt.Fprintf(&sb, `<a:tr h="%d">`, rowH)
	for _, c := range cols {
		sb.WriteString(pptxTableCellXML(stripMarkdownInline(strVal(c["label"])), "172230", "EE823A", 1150, true, false))
	}
	sb.WriteString(`</a:tr>`)

	// Filas de datos
	for ri, r := range rows {
		bg := "121A24"
		if ri%2 == 1 {
			bg = "16202C"
		}
		fmt.Fprintf(&sb, `<a:tr h="%d">`, rowH)
		for _, c := range cols {
			key := strVal(c["key"])
			cType := strVal(c["type"])
			val := stripMarkdownInline(strVal(r[key]))
			fg := "F1E9D8"
			mono := cType == "num" || cType == "ref"
			if cType == "sev" {
				fg = pptxSevHex(strings.ToLower(strings.TrimSpace(val)))
				val = strings.ToUpper(val)
			} else if cType == "ref" {
				fg = "EE823A"
			}
			sb.WriteString(pptxTableCellXML(val, bg, fg, 1050, cType == "sev", mono))
		}
		sb.WriteString(`</a:tr>`)
	}

	sb.WriteString(`</a:tbl></a:graphicData></a:graphic></p:graphicFrame>`)
	d.addSlide(sb.String())
}

func pptxTableCellXML(text, bgHex, fgHex string, fontPtHundredths int, bold, mono bool) string {
	fontFace := "Poppins"
	if mono {
		fontFace = "Consolas"
	}
	boldAttr := ""
	if bold {
		boldAttr = ` b="1"`
	}
	var b strings.Builder
	b.WriteString(`<a:tc><a:txBody><a:bodyPr/><a:lstStyle/><a:p><a:r>`)
	fmt.Fprintf(&b, `<a:rPr lang="es-MX" sz="%d"%s dirty="0"><a:solidFill><a:srgbClr val="%s"/></a:solidFill><a:latin typeface="%s"/><a:cs typeface="%s"/></a:rPr>`,
		fontPtHundredths, boldAttr, fgHex, fontFace, fontFace)
	fmt.Fprintf(&b, `<a:t>%s</a:t></a:r></a:p></a:txBody>`, xmlEscape(cleanXMLText(text)))
	b.WriteString(`<a:tcPr marL="91440" marR="91440" marT="45720" marB="45720" anchor="ctr">`)
	for _, ln := range []string{"lnL", "lnR", "lnT", "lnB"} {
		fmt.Fprintf(&b, `<a:%s w="12700" cap="flat" cmpd="sng" algn="ctr"><a:solidFill><a:srgbClr val="2A394C"/></a:solidFill></a:%s>`, ln, ln)
	}
	fmt.Fprintf(&b, `<a:solidFill><a:srgbClr val="%s"/></a:solidFill></a:tcPr></a:tc>`, bgHex)
	return b.String()
}

func (d *pptxDeck) addDiagramSlide(title string, blk map[string]any) {
	var sb strings.Builder
	kind := strVal(blk["kind"])
	sb.WriteString(d.slideHeaderXML(title, "Diagrama Técnico ("+kind+")"))

	nodes := sliceOfMaps(blk["nodes"])
	if len(nodes) == 0 {
		src := strings.TrimSpace(strVal(blk["src"]))
		if src != "" {
			lines := strings.Split(src, "\n")
			if len(lines) > 16 {
				lines = lines[:16]
			}
			sb.WriteString(d.multiLineBox(640080, 1371600, pptxSlideW-1280160, 4800600, lines, 1100, "F1E9D8", "121A24", "2A394C", true))
		}
		d.addSlide(sb.String())
		return
	}

	limit := min(12, len(nodes))
	cols := min(4, max(1, limit))
	marginX := 640080
	gapX := 228600
	gapY := 274320
	boxW := (pptxSlideW - marginX*2 - gapX*(cols-1)) / cols
	boxH := 1097280
	startY := 1463040

	for i := 0; i < limit; i++ {
		n := nodes[i]
		col := i % cols
		row := i / cols
		x := marginX + col*(boxW+gapX)
		y := startY + row*(boxH+gapY)
		border := pptxSevHex(strVal(n["sev"]))
		lbl := strVal(n["label"])
		if lbl == "" {
			lbl = strVal(n["id"])
		}
		sb.WriteString(d.rectShape(x, y, boxW, boxH, "172230", border, lbl, 1250, true, "F1E9D8"))
	}

	var edgeTexts []string
	if rawEdges, ok := blk["edges"].([]any); ok {
		for _, e := range rawEdges {
			if arr, ok := e.([]any); ok && len(arr) >= 2 {
				line := fmt.Sprintf("%s → %s", strVal(arr[0]), strVal(arr[1]))
				if len(arr) >= 3 && strVal(arr[2]) != "" {
					line += " (" + strVal(arr[2]) + ")"
				}
				edgeTexts = append(edgeTexts, line)
			}
		}
	}
	if len(edgeTexts) > 0 {
		summary := "Flujo: " + strings.Join(edgeTexts[:min(8, len(edgeTexts))], "   ·   ")
		sb.WriteString(d.textBox(640080, 5577840, pptxSlideW-1280160, 822960, summary, 1100, false, "D6CBB6", true))
	}
	d.addSlide(sb.String())
}

func (d *pptxDeck) addBulletsSlide(title, subtitle string, lines []string, mono bool) {
	var sb strings.Builder
	sb.WriteString(d.slideHeaderXML(title, subtitle))
	bg := "121A24"
	if mono {
		bg = "0D141D"
	}
	sz := 1400
	if mono {
		sz = 1100
	}
	sb.WriteString(d.multiLineBox(640080, 1325880, pptxSlideW-1280160, 4937760, lines, sz, "F1E9D8", bg, "2A394C", mono))
	d.addSlide(sb.String())
}

func (d *pptxDeck) addSplitVideoSlide(title, subtitle string, bullets []string, mp4Data []byte, videoLabel string) {
	var sb strings.Builder
	sb.WriteString(d.slideHeaderXML(title, subtitle))

	leftW := 5212080
	sb.WriteString(d.multiLineBox(640080, 1325880, leftW, 4937760, bullets, 1250, "F1E9D8", "121A24", "2A394C", false))

	mp4Name := d.addMedia("mp4", "video/mp4", mp4Data)
	posterPNG := buildVideoPosterPNG(videoLabel)
	posterName := d.addMedia("png", "image/png", posterPNG)

	rels := []pptxRel{
		{
			ID:     "rId2",
			Type:   "http://schemas.openxmlformats.org/officeDocument/2006/relationships/image",
			Target: "../media/" + posterName,
		},
		{
			ID:     "rId3",
			Type:   "http://schemas.openxmlformats.org/officeDocument/2006/relationships/video",
			Target: "../media/" + mp4Name,
		},
		{
			ID:     "rId4",
			Type:   "http://schemas.microsoft.com/office/2007/relationships/media",
			Target: "../media/" + mp4Name,
		},
	}

	vx := 6126480
	vy := 1508760
	vw := 5425440
	vh := 3051810 // 16:9 exacto
	picID := d.allocID()

	fmt.Fprintf(&sb, `<p:pic><p:nvPicPr><p:cNvPr id="%d" name="%s"><a:hlinkClick action="ppaction://media"/></p:cNvPr>`,
		picID, xmlEscape(cleanXMLText(videoLabel)))
	sb.WriteString(`<p:cNvPicPr><a:picLocks noChangeAspect="1"/></p:cNvPicPr>`)
	sb.WriteString(`<p:nvPr><a:videoFile r:link="rId3"/><p:extLst><p:ext uri="{DAA4B4D4-6D71-4841-9C94-3DE7FCFB9230}">`)
	sb.WriteString(`<p14:media xmlns:p14="http://schemas.microsoft.com/office/powerpoint/2010/main" r:embed="rId4"/>`)
	sb.WriteString(`</p:ext></p:extLst></p:nvPr></p:nvPicPr>`)
	sb.WriteString(`<p:blipFill><a:blip r:embed="rId2"/><a:stretch><a:fillRect/></a:stretch></p:blipFill>`)
	fmt.Fprintf(&sb, `<p:spPr><a:xfrm><a:off x="%d" y="%d"/><a:ext cx="%d" cy="%d"/></a:xfrm><a:prstGeom prst="rect"><a:avLst/></a:prstGeom><a:ln w="19050"><a:solidFill><a:srgbClr val="D96B27"/></a:solidFill></a:ln></p:spPr></p:pic>`,
		vx, vy, vw, vh)

	sb.WriteString(d.textBox(vx, vy+vh+137160, vw, 457200, "▶ Video MP4 embebido: "+videoLabel, 1100, true, "EE823A", true))
	d.addSlide(sb.String(), rels...)
}

func (d *pptxDeck) addSplitImageSlide(title, subtitle string, bullets []string, imgData []byte, ext string) {
	var sb strings.Builder
	sb.WriteString(d.slideHeaderXML(title, subtitle))

	leftW := 5212080
	sb.WriteString(d.multiLineBox(640080, 1325880, leftW, 4937760, bullets, 1250, "F1E9D8", "121A24", "2A394C", false))

	ct := "image/png"
	cleanExt := strings.TrimPrefix(strings.ToLower(ext), ".")
	if cleanExt == "jpg" || cleanExt == "jpeg" {
		ct = "image/jpeg"
		cleanExt = "jpeg"
	} else {
		cleanExt = "png"
	}
	imgName := d.addMedia(cleanExt, ct, imgData)
	picID := d.allocID()
	ix, iy, iw, ih := 6126480, 1417320, 5425440, 4572000

	fmt.Fprintf(&sb, `<p:pic><p:nvPicPr><p:cNvPr id="%d" name="Imagen %d"/><p:cNvPicPr><a:picLocks noChangeAspect="1"/></p:cNvPicPr><p:nvPr/></p:nvPicPr>`, picID, picID)
	sb.WriteString(`<p:blipFill><a:blip r:embed="rId2"/><a:stretch><a:fillRect/></a:stretch></p:blipFill>`)
	fmt.Fprintf(&sb, `<p:spPr><a:xfrm><a:off x="%d" y="%d"/><a:ext cx="%d" cy="%d"/></a:xfrm><a:prstGeom prst="rect"><a:avLst/></a:prstGeom></p:spPr></p:pic>`,
		ix, iy, iw, ih)

	d.addSlide(sb.String(), pptxRel{
		ID:     "rId2",
		Type:   "http://schemas.openxmlformats.org/officeDocument/2006/relationships/image",
		Target: "../media/" + imgName,
	})
}

func (d *pptxDeck) rectShape(x, y, w, h int, fillHex, lineHex, label string, fontSz int, bold bool, textHex string) string {
	id := d.allocID()
	var b strings.Builder
	fmt.Fprintf(&b, `<p:sp><p:nvSpPr><p:cNvPr id="%d" name="Rect %d"/><p:cNvSpPr/><p:nvPr/></p:nvSpPr>`, id, id)
	fmt.Fprintf(&b, `<p:spPr><a:xfrm><a:off x="%d" y="%d"/><a:ext cx="%d" cy="%d"/></a:xfrm><a:prstGeom prst="rect"><a:avLst/></a:prstGeom>`, x, y, w, h)
	if fillHex != "" {
		fmt.Fprintf(&b, `<a:solidFill><a:srgbClr val="%s"/></a:solidFill>`, fillHex)
	} else {
		b.WriteString(`<a:noFill/>`)
	}
	if lineHex != "" {
		fmt.Fprintf(&b, `<a:ln w="19050"><a:solidFill><a:srgbClr val="%s"/></a:solidFill></a:ln>`, lineHex)
	} else {
		b.WriteString(`<a:ln><a:noFill/></a:ln>`)
	}
	b.WriteString(`</p:spPr>`)
	if label != "" {
		boldAttr := ""
		if bold {
			boldAttr = ` b="1"`
		}
		fmt.Fprintf(&b, `<p:txBody><a:bodyPr wrap="square" anchor="ctr" lIns="137160" rIns="137160" tIns="91440" bIns="91440"/><a:lstStyle/><a:p><a:pPr algn="ctr"/><a:r><a:rPr lang="es-MX" sz="%d"%s dirty="0"><a:solidFill><a:srgbClr val="%s"/></a:solidFill><a:latin typeface="Poppins"/></a:rPr><a:t>%s</a:t></a:r></a:p></p:txBody>`,
			fontSz, boldAttr, textHex, xmlEscape(cleanXMLText(label)))
	} else {
		b.WriteString(`<p:txBody><a:bodyPr/><a:lstStyle/><a:p/></p:txBody>`)
	}
	b.WriteString(`</p:sp>`)
	return b.String()
}

func (d *pptxDeck) textBox(x, y, w, h int, text string, fontSz int, bold bool, textHex string, mono bool) string {
	id := d.allocID()
	fontFace := "Poppins"
	if mono {
		fontFace = "Consolas"
	}
	boldAttr := ""
	if bold {
		boldAttr = ` b="1"`
	}
	var b strings.Builder
	fmt.Fprintf(&b, `<p:sp><p:nvSpPr><p:cNvPr id="%d" name="TextBox %d"/><p:cNvSpPr txBox="1"/><p:nvPr/></p:nvSpPr>`, id, id)
	fmt.Fprintf(&b, `<p:spPr><a:xfrm><a:off x="%d" y="%d"/><a:ext cx="%d" cy="%d"/></a:xfrm><a:prstGeom prst="rect"><a:avLst/></a:prstGeom><a:noFill/></p:spPr>`, x, y, w, h)
	b.WriteString(`<p:txBody><a:bodyPr wrap="square" lIns="0" rIns="0" tIns="0" bIns="0"/><a:lstStyle/>`)
	paras := strings.Split(strings.ReplaceAll(cleanXMLText(text), "\r\n", "\n"), "\n")
	for _, p := range paras {
		fmt.Fprintf(&b, `<a:p><a:r><a:rPr lang="es-MX" sz="%d"%s dirty="0"><a:solidFill><a:srgbClr val="%s"/></a:solidFill><a:latin typeface="%s"/><a:cs typeface="%s"/></a:rPr><a:t>%s</a:t></a:r></a:p>`,
			fontSz, boldAttr, textHex, fontFace, fontFace, xmlEscape(p))
	}
	b.WriteString(`</p:txBody></p:sp>`)
	return b.String()
}

func (d *pptxDeck) multiLineBox(x, y, w, h int, lines []string, fontSz int, textHex, fillHex, borderHex string, mono bool) string {
	id := d.allocID()
	fontFace := "Poppins"
	if mono {
		fontFace = "Consolas"
	}
	var b strings.Builder
	fmt.Fprintf(&b, `<p:sp><p:nvSpPr><p:cNvPr id="%d" name="Content %d"/><p:cNvSpPr/><p:nvPr/></p:nvSpPr>`, id, id)
	fmt.Fprintf(&b, `<p:spPr><a:xfrm><a:off x="%d" y="%d"/><a:ext cx="%d" cy="%d"/></a:xfrm><a:prstGeom prst="rect"><a:avLst/></a:prstGeom>`, x, y, w, h)
	fmt.Fprintf(&b, `<a:solidFill><a:srgbClr val="%s"/></a:solidFill><a:ln w="12700"><a:solidFill><a:srgbClr val="%s"/></a:solidFill></a:ln></p:spPr>`, fillHex, borderHex)
	b.WriteString(`<p:txBody><a:bodyPr wrap="square" lIns="228600" rIns="228600" tIns="182880" bIns="182880"/><a:lstStyle/>`)
	if len(lines) == 0 {
		b.WriteString(`<a:p/>`)
	}
	for _, line := range lines {
		clean := cleanXMLText(line)
		prefix := ""
		if !mono && strings.TrimSpace(clean) != "" {
			prefix = "•  "
		}
		fmt.Fprintf(&b, `<a:p><a:pPr spcAft="600"/><a:r><a:rPr lang="es-MX" sz="%d" dirty="0"><a:solidFill><a:srgbClr val="%s"/></a:solidFill><a:latin typeface="%s"/><a:cs typeface="%s"/></a:rPr><a:t>%s</a:t></a:r></a:p>`,
			fontSz, textHex, fontFace, fontFace, xmlEscape(prefix+clean))
	}
	b.WriteString(`</p:txBody></p:sp>`)
	return b.String()
}

func (d *pptxDeck) encodeZIP() ([]byte, error) {
	if len(d.Slides) == 0 {
		d.addCoverSlide("DIOPTRA", d.Title, d.Project)
	}

	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)

	writePart := func(name, body string) error {
		w, err := zw.Create(name)
		if err != nil {
			return err
		}
		_, err = w.Write([]byte(body))
		return err
	}
	writeBytes := func(name string, data []byte) error {
		w, err := zw.Create(name)
		if err != nil {
			return err
		}
		_, err = w.Write(data)
		return err
	}

	// 1. [Content_Types].xml
	extSeen := map[string]string{
		"rels": "application/vnd.openxmlformats-package.relationships+xml",
		"xml":  "application/xml",
	}
	for _, m := range d.Media {
		ext := strings.TrimPrefix(strings.ToLower(path.Ext(m.ZipName)), ".")
		if ext != "" {
			extSeen[ext] = m.ContentType
		}
	}
	var ct strings.Builder
	ct.WriteString(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>`)
	ct.WriteString(`<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">`)
	var extKeys []string
	for k := range extSeen {
		extKeys = append(extKeys, k)
	}
	sort.Strings(extKeys)
	for _, k := range extKeys {
		fmt.Fprintf(&ct, `<Default Extension="%s" ContentType="%s"/>`, k, extSeen[k])
	}
	ct.WriteString(`<Override PartName="/ppt/presentation.xml" ContentType="application/vnd.openxmlformats-officedocument.presentationml.presentation.main+xml"/>`)
	ct.WriteString(`<Override PartName="/ppt/slideMasters/slideMaster1.xml" ContentType="application/vnd.openxmlformats-officedocument.presentationml.slideMaster+xml"/>`)
	ct.WriteString(`<Override PartName="/ppt/slideLayouts/slideLayout1.xml" ContentType="application/vnd.openxmlformats-officedocument.presentationml.slideLayout+xml"/>`)
	ct.WriteString(`<Override PartName="/ppt/theme/theme1.xml" ContentType="application/vnd.openxmlformats-officedocument.theme+xml"/>`)
	ct.WriteString(`<Override PartName="/ppt/presProps.xml" ContentType="application/vnd.openxmlformats-officedocument.presentationml.presProps+xml"/>`)
	ct.WriteString(`<Override PartName="/ppt/viewProps.xml" ContentType="application/vnd.openxmlformats-officedocument.presentationml.viewProps+xml"/>`)
	ct.WriteString(`<Override PartName="/ppt/tableStyles.xml" ContentType="application/vnd.openxmlformats-officedocument.presentationml.tableStyles+xml"/>`)
	ct.WriteString(`<Override PartName="/docProps/core.xml" ContentType="application/vnd.openxmlformats-package.core-properties+xml"/>`)
	ct.WriteString(`<Override PartName="/docProps/app.xml" ContentType="application/vnd.openxmlformats-officedocument.extended-properties+xml"/>`)
	for i := range d.Slides {
		fmt.Fprintf(&ct, `<Override PartName="/ppt/slides/slide%d.xml" ContentType="application/vnd.openxmlformats-officedocument.presentationml.slide+xml"/>`, i+1)
	}
	ct.WriteString(`</Types>`)
	if err := writePart("[Content_Types].xml", ct.String()); err != nil {
		return nil, err
	}

	// 2. _rels/.rels
	rootRels := `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` +
		`<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">` +
		`<Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="ppt/presentation.xml"/>` +
		`<Relationship Id="rId2" Type="http://schemas.openxmlformats.org/package/2006/relationships/metadata/core-properties" Target="docProps/core.xml"/>` +
		`<Relationship Id="rId3" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/extended-properties" Target="docProps/app.xml"/>` +
		`</Relationships>`
	if err := writePart("_rels/.rels", rootRels); err != nil {
		return nil, err
	}

	// 3. docProps/core.xml y docProps/app.xml
	nowISO := time.Now().UTC().Format(time.RFC3339)
	coreXML := fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>`+
		`<cp:coreProperties xmlns:cp="http://schemas.openxmlformats.org/package/2006/metadata/core-properties" `+
		`xmlns:dc="http://purl.org/dc/elements/1.1/" xmlns:dcterms="http://purl.org/dc/terms/" `+
		`xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance">`+
		`<dc:title>%s</dc:title><dc:creator>DioptraEngine</dc:creator>`+
		`<dcterms:created xsi:type="dcterms:W3CDTF">%s</dcterms:created>`+
		`<dcterms:modified xsi:type="dcterms:W3CDTF">%s</dcterms:modified>`+
		`</cp:coreProperties>`, xmlEscape(d.Title), nowISO, nowISO)
	if err := writePart("docProps/core.xml", coreXML); err != nil {
		return nil, err
	}
	appXML := fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>`+
		`<Properties xmlns="http://schemas.openxmlformats.org/officeDocument/2006/extended-properties">`+
		`<Application>DioptraEngine</Application><Slides>%d</Slides></Properties>`, len(d.Slides))
	if err := writePart("docProps/app.xml", appXML); err != nil {
		return nil, err
	}

	// 4. ppt/presentation.xml + ppt/_rels/presentation.xml.rels
	var presRels strings.Builder
	presRels.WriteString(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>`)
	presRels.WriteString(`<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">`)
	presRels.WriteString(`<Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/slideMaster" Target="slideMasters/slideMaster1.xml"/>`)
	presRels.WriteString(`<Relationship Id="rId2" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/theme" Target="theme/theme1.xml"/>`)
	presRels.WriteString(`<Relationship Id="rId3" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/presProps" Target="presProps.xml"/>`)
	presRels.WriteString(`<Relationship Id="rId4" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/viewProps" Target="viewProps.xml"/>`)
	presRels.WriteString(`<Relationship Id="rId5" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/tableStyles" Target="tableStyles.xml"/>`)

	var sldIdLst strings.Builder
	sldIdLst.WriteString(`<p:sldIdLst>`)
	for i := range d.Slides {
		rID := fmt.Sprintf("rId%d", i+6)
		fmt.Fprintf(&presRels, `<Relationship Id="%s" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/slide" Target="slides/slide%d.xml"/>`, rID, i+1)
		fmt.Fprintf(&sldIdLst, `<p:sldId id="%d" r:id="%s"/>`, 256+i, rID)
	}
	sldIdLst.WriteString(`</p:sldIdLst>`)
	presRels.WriteString(`</Relationships>`)

	if err := writePart("ppt/_rels/presentation.xml.rels", presRels.String()); err != nil {
		return nil, err
	}

	presXML := fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>`+
		`<p:presentation xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main" `+
		`xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships" `+
		`xmlns:p="http://schemas.openxmlformats.org/presentationml/2006/main" saveSubsetFonts="1">`+
		`<p:sldMasterIdLst><p:sldMasterId id="2147483648" r:id="rId1"/></p:sldMasterIdLst>`+
		`%s`+
		`<p:sldSz cx="%d" cy="%d"/>`+
		`<p:notesSz cx="6858000" cy="9144000"/>`+
		`<p:defaultTextStyle><a:defPPr><a:defRPr lang="es-MX"/></a:defPPr></p:defaultTextStyle>`+
		`</p:presentation>`, sldIdLst.String(), pptxSlideW, pptxSlideH)
	if err := writePart("ppt/presentation.xml", presXML); err != nil {
		return nil, err
	}

	// 5. Master, Layout, Theme y propiedades auxiliares mínimas
	if err := writePart("ppt/presProps.xml", `<?xml version="1.0" encoding="UTF-8" standalone="yes"?><p:presentationPr xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships" xmlns:p="http://schemas.openxmlformats.org/presentationml/2006/main"/>`); err != nil {
		return nil, err
	}
	if err := writePart("ppt/viewProps.xml", `<?xml version="1.0" encoding="UTF-8" standalone="yes"?><p:viewPr xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships" xmlns:p="http://schemas.openxmlformats.org/presentationml/2006/main"/>`); err != nil {
		return nil, err
	}
	if err := writePart("ppt/tableStyles.xml", `<?xml version="1.0" encoding="UTF-8" standalone="yes"?><a:tblStyleLst xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main" def="{5C22544A-7EE6-4342-B048-85BDC9FD1C3A}"/>`); err != nil {
		return nil, err
	}
	if err := writePart("ppt/slideMasters/_rels/slideMaster1.xml.rels",
		`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>`+
			`<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">`+
			`<Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/slideLayout" Target="../slideLayouts/slideLayout1.xml"/>`+
			`<Relationship Id="rId2" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/theme" Target="../theme/theme1.xml"/>`+
			`</Relationships>`); err != nil {
		return nil, err
	}
	if err := writePart("ppt/slideMasters/slideMaster1.xml", pptxSlideMasterXML); err != nil {
		return nil, err
	}
	if err := writePart("ppt/slideLayouts/_rels/slideLayout1.xml.rels",
		`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>`+
			`<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">`+
			`<Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/slideMaster" Target="../slideMasters/slideMaster1.xml"/>`+
			`</Relationships>`); err != nil {
		return nil, err
	}
	if err := writePart("ppt/slideLayouts/slideLayout1.xml", pptxSlideLayoutXML); err != nil {
		return nil, err
	}
	if err := writePart("ppt/theme/theme1.xml", pptxThemeXML); err != nil {
		return nil, err
	}

	// 6. Media binaria (ppt/media/*)
	for _, m := range d.Media {
		if err := writeBytes("ppt/media/"+m.ZipName, m.Data); err != nil {
			return nil, err
		}
	}

	// 7. Slides + relaciones individuales
	for i, sld := range d.Slides {
		slideNum := i + 1
		var relBuf strings.Builder
		relBuf.WriteString(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>`)
		relBuf.WriteString(`<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">`)
		for _, rel := range sld.Rels {
			fmt.Fprintf(&relBuf, `<Relationship Id="%s" Type="%s" Target="%s"/>`, rel.ID, rel.Type, xmlEscape(rel.Target))
		}
		relBuf.WriteString(`</Relationships>`)
		if err := writePart(fmt.Sprintf("ppt/slides/_rels/slide%d.xml.rels", slideNum), relBuf.String()); err != nil {
			return nil, err
		}

		slideXML := fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>`+
			`<p:sld xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main" `+
			`xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships" `+
			`xmlns:p="http://schemas.openxmlformats.org/presentationml/2006/main">`+
			`<p:cSld>`+
			`<p:bg><p:bgPr><a:solidFill><a:srgbClr val="0B1017"/></a:solidFill><a:effectLst/></p:bgPr></p:bg>`+
			`<p:spTree>`+
			`<p:nvGrpSpPr><p:cNvPr id="1" name=""/><p:cNvGrpSpPr/><p:nvPr/></p:nvGrpSpPr>`+
			`<p:grpSpPr><a:xfrm><a:off x="0" y="0"/><a:ext cx="0" cy="0"/><a:chOff x="0" y="0"/><a:chExt cx="0" cy="0"/></a:xfrm></p:grpSpPr>`+
			`%s`+
			`</p:spTree></p:cSld>`+
			`<p:clrMapOvr><a:masterClrMapping/></p:clrMapOvr>`+
			`</p:sld>`, sld.ShapesXML)
		if err := writePart(fmt.Sprintf("ppt/slides/slide%d.xml", slideNum), slideXML); err != nil {
			return nil, err
		}
	}

	if err := zw.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// buildVideoPosterPNG genera en Go puro (CGO_ENABLED=0) un fotograma poster 16:9
// con botón de reproducción cobre/oro para el contenedor <p:pic> de videos .mp4.
func buildVideoPosterPNG(_ string) []byte {
	const w, h = 640, 360
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	bg := color.RGBA{R: 18, G: 26, B: 36, A: 255}
	border := color.RGBA{R: 217, G: 107, B: 39, A: 255}
	playFill := color.RGBA{R: 244, G: 196, B: 48, A: 255}
	discFill := color.RGBA{R: 11, G: 16, B: 23, A: 255}

	cx, cy := w/2, h/2
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			if x < 4 || x >= w-4 || y < 4 || y >= h-4 {
				img.SetRGBA(x, y, border)
				continue
			}
			dx, dy := x-cx, y-cy
			distSq := dx*dx + dy*dy
			if distSq <= 44*44 && distSq >= 40*40 {
				img.SetRGBA(x, y, border)
				continue
			}
			if distSq < 40*40 {
				// Triángulo de play centrado (cx-12..cx+18)
				if x >= cx-10 && x <= cx+18 {
					halfH := (cx + 18 - x) * 16 / 28
					if y >= cy-halfH && y <= cy+halfH {
						img.SetRGBA(x, y, playFill)
						continue
					}
				}
				img.SetRGBA(x, y, discFill)
				continue
			}
			img.SetRGBA(x, y, bg)
		}
	}
	var out bytes.Buffer
	_ = png.Encode(&out, img)
	return out.Bytes()
}

func parseCanvasSrcRoute(src string) (docID, blockID string, ok bool) {
	trimmed := strings.TrimSpace(src)
	if idx := strings.IndexByte(trimmed, '?'); idx >= 0 {
		trimmed = trimmed[:idx]
	}
	parts := strings.Split(strings.Trim(trimmed, "/"), "/")
	if len(parts) == 3 && parts[0] == "canvas" && parts[1] != "" && parts[2] != "" {
		return parts[1], parts[2], true
	}
	return "", "", false
}

func extractReadableExcerpt(rawHTML string, maxLen int) string {
	if strings.TrimSpace(rawHTML) == "" {
		return ""
	}
	stripped := htmlTagRe.ReplaceAllString(rawHTML, " ")
	stripped = wsCollapse.ReplaceAllString(stripped, " ")
	stripped = strings.TrimSpace(stripped)
	runes := []rune(stripped)
	if len(runes) > maxLen {
		return string(runes[:maxLen-1]) + "…"
	}
	return stripped
}

func splitProseLines(md string) []string {
	var out []string
	for _, raw := range strings.Split(strings.ReplaceAll(md, "\r\n", "\n"), "\n") {
		line := strings.TrimSpace(raw)
		if line == "" {
			continue
		}
		line = strings.TrimPrefix(line, "- ")
		line = strings.TrimPrefix(line, "* ")
		line = strings.TrimLeft(line, "# ")
		out = append(out, stripMarkdownInline(line))
	}
	return out
}

func stripMarkdownInline(s string) string {
	s = strings.ReplaceAll(s, "**", "")
	s = strings.ReplaceAll(s, "~~", "")
	s = strings.ReplaceAll(s, "`", "")
	s = clipLinkRe.ReplaceAllString(s, "$1 ($2)")
	return s
}

func pptxSevHex(sev string) string {
	switch strings.ToLower(strings.TrimSpace(sev)) {
	case "error":
		return "D94A38"
	case "warning":
		return "F4C430"
	case "success":
		return "3BA676"
	default:
		return "D96B27"
	}
}

func cleanXMLText(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		if r == '\t' || r == '\n' || r == '\r' || (r >= 0x20 && r <= 0xD7FF) || (r >= 0xE000 && r <= 0xFFFD) || r >= 0x10000 {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func xmlEscape(s string) string {
	var buf bytes.Buffer
	_ = xml.EscapeText(&buf, []byte(s))
	return buf.String()
}

const pptxSlideMasterXML = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` +
	`<p:sldMaster xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main" ` +
	`xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships" ` +
	`xmlns:p="http://schemas.openxmlformats.org/presentationml/2006/main">` +
	`<p:cSld><p:spTree>` +
	`<p:nvGrpSpPr><p:cNvPr id="1" name=""/><p:cNvGrpSpPr/><p:nvPr/></p:nvGrpSpPr>` +
	`<p:grpSpPr><a:xfrm><a:off x="0" y="0"/><a:ext cx="0" cy="0"/><a:chOff x="0" y="0"/><a:chExt cx="0" cy="0"/></a:xfrm></p:grpSpPr>` +
	`</p:spTree></p:cSld>` +
	`<p:clrMap bg1="dk1" tx1="lt1" bg2="dk2" tx2="lt2" accent1="accent1" accent2="accent2" accent3="accent3" accent4="accent4" accent5="accent5" accent6="accent6" hlink="hlink" folHlink="folHlink"/>` +
	`<p:sldLayoutIdLst><p:sldLayoutId id="2147483649" r:id="rId1"/></p:sldLayoutIdLst>` +
	`<p:txStyles><p:titleStyle/><p:bodyStyle/><p:otherStyle/></p:txStyles>` +
	`</p:sldMaster>`

const pptxSlideLayoutXML = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` +
	`<p:sldLayout xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main" ` +
	`xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships" ` +
	`xmlns:p="http://schemas.openxmlformats.org/presentationml/2006/main" type="blank" preserve="1">` +
	`<p:cSld name="Blank"><p:spTree>` +
	`<p:nvGrpSpPr><p:cNvPr id="1" name=""/><p:cNvGrpSpPr/><p:nvPr/></p:nvGrpSpPr>` +
	`<p:grpSpPr><a:xfrm><a:off x="0" y="0"/><a:ext cx="0" cy="0"/><a:chOff x="0" y="0"/><a:chExt cx="0" cy="0"/></a:xfrm></p:grpSpPr>` +
	`</p:spTree></p:cSld>` +
	`<p:clrMapOvr><a:masterClrMapping/></p:clrMapOvr>` +
	`</p:sldLayout>`

const pptxThemeXML = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` +
	`<a:theme xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main" name="Dioptra Reliquia">` +
	`<a:themeElements>` +
	`<a:clrScheme name="Reliquia">` +
	`<a:dk1><a:srgbClr val="0B1017"/></a:dk1>` +
	`<a:lt1><a:srgbClr val="F1E9D8"/></a:lt1>` +
	`<a:dk2><a:srgbClr val="121A24"/></a:dk2>` +
	`<a:lt2><a:srgbClr val="D6CBB6"/></a:lt2>` +
	`<a:accent1><a:srgbClr val="D96B27"/></a:accent1>` +
	`<a:accent2><a:srgbClr val="F4C430"/></a:accent2>` +
	`<a:accent3><a:srgbClr val="3BA676"/></a:accent3>` +
	`<a:accent4><a:srgbClr val="A8B3C2"/></a:accent4>` +
	`<a:accent5><a:srgbClr val="C88A36"/></a:accent5>` +
	`<a:accent6><a:srgbClr val="D94A38"/></a:accent6>` +
	`<a:hlink><a:srgbClr val="EE823A"/></a:hlink>` +
	`<a:folHlink><a:srgbClr val="C88A36"/></a:folHlink>` +
	`</a:clrScheme>` +
	`<a:fontScheme name="ReliquiaFonts">` +
	`<a:majorFont><a:latin typeface="Poppins"/><a:ea typeface=""/><a:cs typeface=""/></a:majorFont>` +
	`<a:minorFont><a:latin typeface="Poppins"/><a:ea typeface=""/><a:cs typeface=""/></a:minorFont>` +
	`</a:fontScheme>` +
	`<a:fmtScheme name="ReliquiaFmt">` +
	`<a:fillStyleLst><a:solidFill><a:schemeClr val="phClr"/></a:solidFill><a:solidFill><a:schemeClr val="phClr"/></a:solidFill><a:solidFill><a:schemeClr val="phClr"/></a:solidFill></a:fillStyleLst>` +
	`<a:lnStyleLst><a:ln w="9525"><a:solidFill><a:schemeClr val="phClr"/></a:solidFill></a:ln><a:ln w="19050"><a:solidFill><a:schemeClr val="phClr"/></a:solidFill></a:ln><a:ln w="25400"><a:solidFill><a:schemeClr val="phClr"/></a:solidFill></a:ln></a:lnStyleLst>` +
	`<a:effectStyleLst><a:effectStyle><a:effectLst/></a:effectStyle><a:effectStyle><a:effectLst/></a:effectStyle><a:effectStyle><a:effectLst/></a:effectStyle></a:effectStyleLst>` +
	`<a:bgFillStyleLst><a:solidFill><a:schemeClr val="phClr"/></a:solidFill><a:solidFill><a:schemeClr val="phClr"/></a:solidFill><a:solidFill><a:schemeClr val="phClr"/></a:solidFill></a:bgFillStyleLst>` +
	`</a:fmtScheme>` +
	`</a:themeElements>` +
	`</a:theme>`
