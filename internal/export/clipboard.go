package export

import (
	"encoding/base64"
	"fmt"
	"html"
	"regexp"
	"strings"

	"dioptra/internal/contract"
	"dioptra/internal/e2e"
)

// ClipboardPayload contiene la representación dual (HTML semántico con estilos inline +
// Markdown GFM limpio) lista para pegarse en Confluence, Google Docs o Notion.
type ClipboardPayload struct {
	OK       bool   `json:"ok"`
	Title    string `json:"title"`
	Project  string `json:"project"`
	HTML     string `json:"html"`
	Markdown string `json:"markdown"`
}

var (
	clipBoldRe   = regexp.MustCompile(`\*\*([^*]+)\*\*`)
	clipCodeRe   = regexp.MustCompile("`([^`]+)`")
	clipStrikeRe = regexp.MustCompile(`~~([^~]+)~~`)
	clipLinkRe   = regexp.MustCompile(`\[([^\]]+)\]\((https?://[^\s)]+)\)`)
)

// BuildClipboardPayload convierte un Envelope en HTML semántico con estilos inline
// (permitido únicamente para portapapeles de destino externo, nunca bajo MainCSP)
// y Markdown GFM, ambos redactados mediante e2e.RedactText.
func BuildClipboardPayload(env *contract.Envelope, rawMarkdown string) (*ClipboardPayload, error) {
	safeEnv, err := RedactEnvelope(env)
	if err != nil {
		return nil, err
	}
	md := strings.TrimSpace(rawMarkdown)
	if md == "" {
		md = SynthesizeMarkdown(safeEnv)
	} else {
		md = e2e.RedactText(md) + "\n"
	}

	var h strings.Builder
	h.WriteString(`<div style="font-family:-apple-system,BlinkMacSystemFont,'Segoe UI',Roboto,sans-serif;color:#0F172A;line-height:1.6;max-width:960px;">`)
	fmt.Fprintf(&h, `<h1 style="margin:0 0 6px 0;font-size:24px;font-weight:700;color:#0F172A;border-bottom:2px solid #D96B27;padding-bottom:8px;">%s</h1>`,
		html.EscapeString(safeEnv.Report.Title))
	if safeEnv.Report.Project != "" || safeEnv.Report.TS != "" {
		meta := strings.TrimSpace(safeEnv.Report.Project)
		if safeEnv.Report.TS != "" {
			if meta != "" {
				meta += " · "
			}
			meta += safeEnv.Report.TS
		}
		if safeEnv.Report.Revision > 1 {
			meta += fmt.Sprintf(" · rev %d", safeEnv.Report.Revision)
		}
		fmt.Fprintf(&h, `<p style="margin:0 0 16px 0;font-size:12px;color:#475569;font-family:Consolas,'JetBrains Mono',monospace;">%s</p>`,
			html.EscapeString(meta))
	}

	renderClipboardBlocks(&h, safeEnv.Report.Blocks, 2)
	h.WriteString(`</div>`)

	return &ClipboardPayload{
		OK:       true,
		Title:    safeEnv.Report.Title,
		Project:  safeEnv.Report.Project,
		HTML:     h.String(),
		Markdown: md,
	}, nil
}

func renderClipboardBlocks(h *strings.Builder, blocks []map[string]any, headingLvl int) {
	for _, blk := range blocks {
		t, _ := blk["t"].(string)
		switch t {
		case "kpi":
			renderClipboardKPI(h, sliceOfMaps(blk["items"]))
		case "callout":
			renderClipboardCallout(h, blk)
		case "table":
			renderClipboardTable(h, blk)
		case "code":
			renderClipboardCode(h, blk)
		case "checklist":
			renderClipboardChecklist(h, sliceOfMaps(blk["items"]))
		case "diagram":
			renderClipboardDiagram(h, blk)
		case "section":
			title := strings.TrimSpace(strVal(blk["title"]))
			lvl := min(4, max(2, headingLvl))
			if title != "" {
				fmt.Fprintf(h, `<h%d style="margin:20px 0 8px 0;font-size:%dpx;font-weight:600;color:#0F172A;">%s</h%d>`,
					lvl, 22-lvl*2, html.EscapeString(title), lvl)
			}
			renderClipboardBlocks(h, sliceOfMaps(blk["blocks"]), lvl+1)
		case "canvas":
			h.WriteString(`<div style="margin:12px 0;padding:10px 14px;border:1px solid #CBD5E1;border-radius:6px;background:#F8FAFC;color:#334155;font-size:13px;">`)
			h.WriteString(`<strong>Vista interactiva (Free Canvas):</strong> abrir el reporte en Dioptra o en el Bundle HTML autónomo para interactuar.`)
			h.WriteString(`</div>`)
		default: // prose
			renderClipboardProse(h, blk, headingLvl)
		}
	}
}

func renderClipboardKPI(h *strings.Builder, items []map[string]any) {
	if len(items) == 0 {
		return
	}
	h.WriteString(`<table border="1" cellpadding="10" cellspacing="0" style="border-collapse:collapse;width:100%;margin:14px 0;border:1px solid #CBD5E1;"><tr>`)
	for _, it := range items {
		sev := strings.ToLower(strVal(it["sev"]))
		accent := clipSevBorder(sev)
		fmt.Fprintf(h, `<td style="border:1px solid #CBD5E1;border-top:3px solid %s;background:#F8FAFC;padding:10px 12px;vertical-align:top;">`, accent)
		fmt.Fprintf(h, `<div style="font-size:11px;font-weight:600;text-transform:uppercase;letter-spacing:0.05em;color:#64748B;">%s</div>`,
			html.EscapeString(strVal(it["label"])))
		val := html.EscapeString(strVal(it["value"]))
		unit := strings.TrimSpace(strVal(it["unit"]))
		if unit != "" {
			val += fmt.Sprintf(` <span style="font-size:12px;font-weight:400;color:#475569;">%s</span>`, html.EscapeString(unit))
		}
		fmt.Fprintf(h, `<div style="margin-top:4px;font-size:20px;font-weight:700;color:#0F172A;font-family:Consolas,'JetBrains Mono',monospace;">%s</div>`, val)
		if delta := strings.TrimSpace(strVal(it["delta"])); delta != "" {
			fmt.Fprintf(h, `<div style="margin-top:4px;font-size:11px;font-weight:600;color:%s;">%s</div>`, accent, html.EscapeString(delta))
		}
		h.WriteString(`</td>`)
	}
	h.WriteString(`</tr></table>`)
}

func renderClipboardCallout(h *strings.Builder, blk map[string]any) {
	sev := strings.ToLower(strVal(blk["sev"]))
	border := clipSevBorder(sev)
	bg := clipSevBg(sev)
	label := clipSevLabel(sev)
	title := strings.TrimSpace(strVal(blk["title"]))
	body := strings.TrimSpace(strVal(blk["body"]))
	ref := strings.TrimSpace(strVal(blk["ref"]))

	fmt.Fprintf(h, `<blockquote style="margin:14px 0;padding:12px 16px;border-left:4px solid %s;background:%s;color:#0F172A;border-radius:0 6px 6px 0;">`, border, bg)
	fmt.Fprintf(h, `<div style="font-weight:700;font-size:14px;margin-bottom:4px;color:%s;">[%s] %s</div>`,
		border, html.EscapeString(label), html.EscapeString(title))
	if body != "" {
		fmt.Fprintf(h, `<div style="font-size:13.5px;color:#1E293B;">%s</div>`, formatInlineHTML(body))
	}
	if ref != "" {
		fmt.Fprintf(h, `<div style="margin-top:6px;font-size:12px;font-family:Consolas,'JetBrains Mono',monospace;color:#9A3412;">Ubicación: <code>%s</code></div>`,
			html.EscapeString(ref))
	}
	h.WriteString(`</blockquote>`)
}

func renderClipboardTable(h *strings.Builder, blk map[string]any) {
	cols := sliceOfMaps(blk["cols"])
	rows := sliceOfMaps(blk["rows"])
	if len(cols) == 0 {
		return
	}
	h.WriteString(`<table border="1" cellpadding="8" cellspacing="0" style="border-collapse:collapse;width:100%;margin:14px 0;border:1px solid #CBD5E1;font-size:13px;">`)
	h.WriteString(`<thead><tr style="background:#F1F5F9;">`)
	for _, c := range cols {
		align := "left"
		if strVal(c["type"]) == "num" {
			align = "right"
		}
		fmt.Fprintf(h, `<th style="border:1px solid #CBD5E1;padding:8px 10px;text-align:%s;font-weight:700;color:#0F172A;background:#F1F5F9;">%s</th>`,
			align, html.EscapeString(strVal(c["label"])))
	}
	h.WriteString(`</tr></thead><tbody>`)
	for ri, r := range rows {
		rowBg := "#FFFFFF"
		if ri%2 == 1 {
			rowBg = "#F8FAFC"
		}
		fmt.Fprintf(h, `<tr style="background:%s;">`, rowBg)
		for _, c := range cols {
			key := strVal(c["key"])
			colType := strVal(c["type"])
			val := strVal(r[key])
			align := "left"
			if colType == "num" {
				align = "right"
			}
			fmt.Fprintf(h, `<td style="border:1px solid #CBD5E1;padding:7px 10px;text-align:%s;vertical-align:top;color:#1E293B;">`, align)
			switch colType {
			case "sev":
				sev := strings.ToLower(strings.TrimSpace(val))
				fmt.Fprintf(h, `<strong style="color:%s;">%s</strong>`, clipSevBorder(sev), html.EscapeString(clipSevLabel(sev)))
			case "ref":
				fmt.Fprintf(h, `<code style="font-family:Consolas,'JetBrains Mono',monospace;font-size:12px;background:#F1F5F9;padding:1px 5px;border-radius:3px;color:#9A3412;">%s</code>`,
					html.EscapeString(val))
			default:
				h.WriteString(formatInlineHTML(val))
			}
			h.WriteString(`</td>`)
		}
		h.WriteString(`</tr>`)
	}
	h.WriteString(`</tbody></table>`)
}

func renderClipboardChecklist(h *strings.Builder, items []map[string]any) {
	if len(items) == 0 {
		return
	}
	h.WriteString(`<table border="1" cellpadding="7" cellspacing="0" style="border-collapse:collapse;width:100%;margin:14px 0;border:1px solid #CBD5E1;font-size:13px;"><tbody>`)
	for _, it := range items {
		done, _ := it["done"].(bool)
		mark := "☐"
		textStyle := "color:#0F172A;"
		if done {
			mark = "☑"
			textStyle = "color:#64748B;text-decoration:line-through;"
		}
		owner := strings.TrimSpace(strVal(it["owner"]))
		h.WriteString(`<tr>`)
		fmt.Fprintf(h, `<td style="border:1px solid #CBD5E1;width:28px;text-align:center;font-size:15px;">%s</td>`, mark)
		fmt.Fprintf(h, `<td style="border:1px solid #CBD5E1;%s">%s</td>`, textStyle, formatInlineHTML(strVal(it["text"])))
		fmt.Fprintf(h, `<td style="border:1px solid #CBD5E1;width:110px;font-family:Consolas,monospace;font-size:12px;color:#475569;">%s</td>`, html.EscapeString(owner))
		h.WriteString(`</tr>`)
	}
	h.WriteString(`</tbody></table>`)
}

func renderClipboardCode(h *strings.Builder, blk map[string]any) {
	lang := strings.TrimSpace(strVal(blk["lang"]))
	ref := strings.TrimSpace(strVal(blk["ref"]))
	src := strVal(blk["src"])
	if lang != "" || ref != "" {
		hdr := lang
		if ref != "" {
			if hdr != "" {
				hdr += " · "
			}
			hdr += ref
		}
		fmt.Fprintf(h, `<div style="margin:14px 0 0 0;padding:5px 12px;background:#1E293B;color:#E2E8F0;font-family:Consolas,'JetBrains Mono',monospace;font-size:11.5px;font-weight:600;border-radius:6px 6px 0 0;">%s</div>`,
			html.EscapeString(hdr))
	}
	radius := "6px"
	marginTop := "14px"
	if lang != "" || ref != "" {
		radius = "0 0 6px 6px"
		marginTop = "0"
	}
	fmt.Fprintf(h, `<pre style="margin:%s 0 14px 0;padding:12px 14px;background:#0F172A;color:#F8FAFC;border-radius:%s;font-family:Consolas,'JetBrains Mono',monospace;font-size:12.5px;line-height:1.5;overflow-x:auto;white-space:pre-wrap;"><code>%s</code></pre>`,
		marginTop, radius, html.EscapeString(src))
}

func renderClipboardDiagram(h *strings.Builder, blk map[string]any) {
	svgStr := strings.TrimSpace(strVal(blk["svg"]))
	if svgStr != "" {
		resolved := InlineThemeSVG(svgStr)
		b64 := base64.StdEncoding.EncodeToString([]byte(resolved))
		fmt.Fprintf(h, `<div style="margin:14px 0;padding:12px;border:1px solid #CBD5E1;border-radius:6px;background:#F8FAFC;text-align:center;"><img src="data:image/svg+xml;base64,%s" alt="Diagrama técnico" style="max-width:100%%;height:auto;"/></div>`, b64)
		return
	}
	nodes := sliceOfMaps(blk["nodes"])
	if len(nodes) == 0 {
		return
	}
	var labels []string
	for _, n := range nodes {
		lbl := strVal(n["label"])
		if lbl == "" {
			lbl = strVal(n["id"])
		}
		labels = append(labels, html.EscapeString(lbl))
	}
	fmt.Fprintf(h, `<p style="margin:12px 0;padding:10px 14px;border:1px solid #CBD5E1;border-radius:6px;background:#F8FAFC;font-family:Consolas,monospace;font-size:12.5px;color:#0F172A;"><strong>Diagrama:</strong> %s</p>`,
		strings.Join(labels, " &#8594; "))
}

func renderClipboardProse(h *strings.Builder, blk map[string]any, headingLvl int) {
	if title := strings.TrimSpace(strVal(blk["title"])); title != "" {
		lvl := min(4, max(2, headingLvl))
		fmt.Fprintf(h, `<h%d style="margin:18px 0 8px 0;font-size:%dpx;font-weight:600;color:#0F172A;">%s</h%d>`,
			lvl, 22-lvl*2, html.EscapeString(title), lvl)
	}
	md := strings.ReplaceAll(strVal(blk["md"]), "\r\n", "\n")
	if strings.TrimSpace(md) == "" {
		return
	}
	lines := strings.Split(md, "\n")
	inList := false
	var para []string
	flushPara := func() {
		if len(para) > 0 {
			fmt.Fprintf(h, `<p style="margin:0 0 10px 0;font-size:14px;color:#1E293B;">%s</p>`,
				formatInlineHTML(strings.Join(para, " ")))
			para = nil
		}
	}
	closeList := func() {
		if inList {
			h.WriteString(`</ul>`)
			inList = false
		}
	}

	for _, raw := range lines {
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" {
			flushPara()
			closeList()
			continue
		}
		if strings.HasPrefix(trimmed, "### ") {
			flushPara()
			closeList()
			fmt.Fprintf(h, `<h3 style="margin:14px 0 6px 0;font-size:16px;font-weight:600;color:#0F172A;">%s</h3>`,
				formatInlineHTML(strings.TrimSpace(trimmed[4:])))
			continue
		}
		if strings.HasPrefix(trimmed, "## ") {
			flushPara()
			closeList()
			fmt.Fprintf(h, `<h2 style="margin:16px 0 8px 0;font-size:18px;font-weight:600;color:#0F172A;">%s</h2>`,
				formatInlineHTML(strings.TrimSpace(trimmed[3:])))
			continue
		}
		if strings.HasPrefix(trimmed, "- ") || strings.HasPrefix(trimmed, "* ") {
			flushPara()
			if !inList {
				h.WriteString(`<ul style="margin:0 0 12px 0;padding-left:22px;color:#1E293B;font-size:14px;">`)
				inList = true
			}
			fmt.Fprintf(h, `<li style="margin-bottom:4px;">%s</li>`, formatInlineHTML(strings.TrimSpace(trimmed[2:])))
			continue
		}
		closeList()
		para = append(para, trimmed)
	}
	flushPara()
	closeList()
}

// InlineThemeSVG inyecta una hoja <style> autónoma dentro de un SVG con clases dg-*
// para que data-URIs en Confluence / Google Docs conserven colores legibles sin CSS externo.
func InlineThemeSVG(svgStr string) string {
	styleTag := `<style>` +
		`.dg-node rect,rect.dg-node{fill:#F8FAFC;stroke:#1E293B;stroke-width:2px}` +
		`.dg-sev-info rect,rect.dg-sev-info{stroke:#2563EB}` +
		`.dg-sev-success rect,rect.dg-sev-success{stroke:#15803D}` +
		`.dg-sev-warning rect,rect.dg-sev-warning{stroke:#B45309}` +
		`.dg-sev-error rect,rect.dg-sev-error{stroke:#B91C1C}` +
		`.dg-node text,text.dg-node-label{fill:#0F172A;font-family:Segoe UI,Arial,sans-serif;font-size:13px;font-weight:600}` +
		`.dg-edge path,.dg-edge line{fill:none;stroke:#B4531A;stroke-width:2.2px}` +
		`.dg-arrow{fill:#B4531A;stroke:#1E293B;stroke-width:0.8px}` +
		`.dg-label-bg{fill:#FFFFFF;stroke:#CBD5E1;stroke-width:1px}` +
		`.dg-label,text.dg-label{fill:#334155;font-family:Consolas,monospace;font-size:11px}` +
		`</style>`
	idx := strings.Index(svgStr, ">")
	if idx < 0 {
		return svgStr
	}
	return svgStr[:idx+1] + styleTag + svgStr[idx+1:]
}

func formatInlineHTML(raw string) string {
	s := html.EscapeString(raw)
	s = clipCodeRe.ReplaceAllString(s, `<code style="font-family:Consolas,'JetBrains Mono',monospace;font-size:12px;background:#F1F5F9;padding:1px 5px;border-radius:3px;color:#0F172A;">$1</code>`)
	s = clipBoldRe.ReplaceAllString(s, `<strong>$1</strong>`)
	s = clipStrikeRe.ReplaceAllString(s, `<del>$1</del>`)
	s = clipLinkRe.ReplaceAllString(s, `<a href="$2" style="color:#B4531A;text-decoration:underline;">$1</a>`)
	return s
}

func clipSevBorder(sev string) string {
	switch sev {
	case "error":
		return "#B91C1C"
	case "warning":
		return "#B45309"
	case "success":
		return "#15803D"
	default:
		return "#2563EB"
	}
}

func clipSevBg(sev string) string {
	switch sev {
	case "error":
		return "#FEF2F2"
	case "warning":
		return "#FFFBEB"
	case "success":
		return "#F0FDF4"
	default:
		return "#EFF6FF"
	}
}

func clipSevLabel(sev string) string {
	switch sev {
	case "error":
		return "Error"
	case "warning":
		return "Advertencia"
	case "success":
		return "Correcto"
	default:
		return "Info"
	}
}
