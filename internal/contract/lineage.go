package contract

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"
)

// Claves de linaje que el servidor añade a cada bloque al actualizar un reporte.
const (
	LineageKeyBID       = "bid"
	LineageKeyEdits     = "edits"
	LineageKeyEditedRev = "editedRev"
)

type lineageInfo struct {
	hash      string
	edits     int
	editedRev int
}

// ApplyBlockLineage MUTA next añadiendo a cada bloque (recursivo en section.blocks)
// las claves bid, edits y editedRev comparando contra prev.
//
// Reglas:
//   - revision <= 1: no añade nada (primera publicación sin ojos).
//   - mismo bid y contenido distinto: edits = prev.edits+1, editedRev = revision.
//   - mismo bid y contenido igual: hereda edits/editedRev del previo.
//   - bid nuevo: edits = 1, editedRev = revision.
//
// El bid se recalcula también para prev (no se confía en el almacenado), de modo
// que un reporte previo sin linaje se compara correctamente (heredan edits=0).
// Una section se compara solo por su contenido directo (title/open/sev); sus hijos
// llevan su propio contador y no propagan a la sección.
// Colisión conocida: dos secciones hermanas con el mismo título y tipo comparten
// ruta de hijos; en prev prevalece la primera aparición.
func ApplyBlockLineage(prev, next []map[string]any, revision int) {
	if revision <= 1 {
		return
	}
	index := map[string]lineageInfo{}
	indexPrev(prev, nil, index)
	applyLineage(next, nil, index, revision)
}

func indexPrev(blocks []map[string]any, path []string, out map[string]lineageInfo) {
	counters := map[string]int{}
	for _, b := range blocks {
		if b == nil {
			continue
		}
		t, _ := b["t"].(string)
		title, _ := b["title"].(string)
		bid := computeBID(path, t, counters[t], title)
		counters[t]++
		if _, dup := out[bid]; !dup {
			out[bid] = lineageInfo{
				hash:      lineageContentHash(b),
				edits:     lineageInt(b[LineageKeyEdits]),
				editedRev: lineageInt(b[LineageKeyEditedRev]),
			}
		}
		if t == "section" {
			indexPrev(childBlocks(b), append(append([]string{}, path...), title), out)
		}
	}
}

func applyLineage(blocks []map[string]any, path []string, prev map[string]lineageInfo, revision int) {
	counters := map[string]int{}
	for _, b := range blocks {
		if b == nil {
			continue
		}
		t, _ := b["t"].(string)
		title, _ := b["title"].(string)
		bid := computeBID(path, t, counters[t], title)
		counters[t]++
		hash := lineageContentHash(b)

		edits, editedRev := 1, revision
		if p, ok := prev[bid]; ok {
			if p.hash == hash {
				edits, editedRev = p.edits, p.editedRev
			} else {
				edits, editedRev = p.edits+1, revision
			}
		}
		b[LineageKeyBID] = bid
		b[LineageKeyEdits] = edits
		b[LineageKeyEditedRev] = editedRev

		if t == "section" {
			applyLineage(childBlocks(b), append(append([]string{}, path...), title), prev, revision)
		}
	}
}

// childBlocks devuelve los hijos de una section aceptando []map[string]any (recién
// normalizado) o []any (deserializado de JSON). Los mapas se comparten, así que mutar
// el resultado muta el bloque original.
func childBlocks(b map[string]any) []map[string]any {
	switch v := b["blocks"].(type) {
	case []map[string]any:
		return v
	case []any:
		out := make([]map[string]any, 0, len(v))
		for _, it := range v {
			if m, ok := it.(map[string]any); ok {
				out = append(out, m)
			}
		}
		return out
	}
	return nil
}

func computeBID(path []string, t string, idx int, title string) string {
	raw := strings.Join(path, "\x1e") + "\x1f" + t + "\x1f" + fmt.Sprint(idx) + "\x1f" + title
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])[:10]
}

// lineageContentHash hashea el contenido del bloque excluyendo las claves de linaje.
// section: solo contenido directo (sin blocks). checklist: sin done de los items.
// canvas: solo html o src.
func lineageContentHash(b map[string]any) string {
	t, _ := b["t"].(string)
	var payload any
	if t == "canvas" {
		field, val := "html", ""
		if s, ok := b["html"].(string); ok {
			val = s
		} else if s, ok := b["src"].(string); ok {
			field, val = "src", s
		}
		payload = map[string]any{field: val}
	} else {
		raw, err := json.Marshal(b)
		if err != nil {
			return ""
		}
		var m map[string]any
		if err := json.Unmarshal(raw, &m); err != nil {
			return ""
		}
		delete(m, LineageKeyBID)
		delete(m, LineageKeyEdits)
		delete(m, LineageKeyEditedRev)
		switch t {
		case "section":
			delete(m, "blocks")
		case "checklist":
			if items, ok := m["items"].([]any); ok {
				for _, it := range items {
					if im, ok := it.(map[string]any); ok {
						delete(im, "done")
					}
				}
			}
		}
		payload = m
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return ""
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

func lineageInt(v any) int {
	switch n := v.(type) {
	case int:
		return n
	case int64:
		return int(n)
	case float64:
		return int(n)
	}
	return 0
}
