package mcpserver

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"dioptra/internal/store"
)

// fakeHandoffCanvasBackend añade canvas_handoff y registra las entradas recibidas.
type fakeHandoffCanvasBackend struct {
	fakeCanvasBackend
	resolves []CanvasResolveInput
	feedback []CanvasFeedbackInput
	handoffs []CanvasHandoffInput
}

func (f *fakeHandoffCanvasBackend) CanvasGetFeedback(ctx context.Context, in CanvasFeedbackInput) (*CanvasFeedbackOutput, error) {
	f.feedback = append(f.feedback, in)
	return f.fakeCanvasBackend.CanvasGetFeedback(ctx, in)
}

func (f *fakeHandoffCanvasBackend) CanvasResolveFeedback(_ context.Context, in CanvasResolveInput) (*CanvasResolveOutput, error) {
	f.resolves = append(f.resolves, in)
	ann := store.CanvasAnnotation{ID: in.AllIDs()[0], Kind: "pin", Intent: "change", Geometry: map[string]any{}, Status: "applied"}
	return &CanvasResolveOutput{OK: true, Count: len(in.AllIDs()), Annotation: ann, Annotations: []store.CanvasAnnotation{ann}}, nil
}

func (f *fakeHandoffCanvasBackend) CanvasHandoff(_ context.Context, in CanvasHandoffInput) (*CanvasHandoffOutput, error) {
	f.handoffs = append(f.handoffs, in)
	return &CanvasHandoffOutput{OK: true, Handoff: store.CanvasHandoff{ProjectKey: in.Project, CanvasID: in.CanvasID, BoardFile: in.BoardFile, Status: in.Status, PartID: in.PartID}}, nil
}

func toolNames(t *testing.T, session *mcp.ClientSession) map[string]bool {
	t.Helper()
	res, err := session.ListTools(context.Background(), &mcp.ListToolsParams{})
	if err != nil {
		t.Fatalf("ListTools: %v", err)
	}
	out := map[string]bool{}
	for _, tl := range res.Tools {
		out[tl.Name] = true
	}
	return out
}

func TestCanvasTools_HandoffToolOnlyWithHandoffBackend(t *testing.T) {
	plain, cleanPlain := connectInMemory(t, &fakeCanvasBackend{})
	defer cleanPlain()
	if names := toolNames(t, plain); !names["canvas_resolve_feedback"] || names["canvas_handoff"] {
		t.Fatalf("backend sin entregas: canvas_handoff no debe registrarse: %v", names)
	}

	b := &fakeHandoffCanvasBackend{}
	session, cleanup := connectInMemory(t, b)
	defer cleanup()
	if names := toolNames(t, session); !names["canvas_handoff"] {
		t.Fatalf("falta canvas_handoff: %v", names)
	}
	ctx := context.Background()
	res, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "canvas_handoff", Arguments: map[string]any{
		"project": "tsugi", "canvas_id": "tsugi-mvp", "board_file": "Hero.dc.html", "status": "implemented",
		"note": "Listo", "preview_url": "http://localhost:5173/", "part_id": "cta1",
	}})
	if err != nil || res.IsError {
		t.Fatalf("canvas_handoff: err=%v res=%+v", err, res)
	}
	if len(b.handoffs) != 1 || b.handoffs[0].PreviewURL != "http://localhost:5173/" || b.handoffs[0].PartID != "cta1" || b.handoffs[0].Note != "Listo" {
		t.Fatalf("entrada de canvas_handoff inesperada: %+v", b.handoffs)
	}
	res, err = session.CallTool(ctx, &mcp.CallToolParams{Name: "canvas_handoff", Arguments: map[string]any{
		"project": "tsugi", "canvas_id": "tsugi-mvp", "board_file": "", "status": "sent",
	}})
	if err == nil && !res.IsError {
		t.Fatal("canvas_handoff sin board_file debe fallar")
	}
	if len(b.handoffs) != 1 {
		t.Fatal("una llamada rechazada no debe llegar al backend")
	}
}

func TestCanvasTools_ResolveBatchIdsNoteLimitAndIntentFilter(t *testing.T) {
	b := &fakeHandoffCanvasBackend{}
	session, cleanup := connectInMemory(t, b)
	defer cleanup()
	ctx := context.Background()

	res, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "canvas_resolve_feedback", Arguments: map[string]any{
		"project": "tsugi", "canvas_id": "tsugi-mvp", "ids": []any{"ann_a", "ann_b"}, "status": "resolved", "note": "Hecho",
	}})
	if err != nil || res.IsError {
		t.Fatalf("resolver con ids[]: err=%v res=%+v", err, res)
	}
	if len(b.resolves) != 1 || strings.Join(b.resolves[0].AllIDs(), ",") != "ann_a,ann_b" {
		t.Fatalf("ids[] no llegó al backend: %+v", b.resolves)
	}

	rejects := []map[string]any{
		{"project": "tsugi", "canvas_id": "tsugi-mvp", "annotation_id": "ann_a", "note": strings.Repeat("x", 501)},
		{"project": "tsugi", "canvas_id": "tsugi-mvp"},
		{"project": "tsugi", "canvas_id": "tsugi-mvp", "ids": manyIDs(501)},
	}
	for _, args := range rejects {
		res, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "canvas_resolve_feedback", Arguments: args})
		if err == nil && !res.IsError {
			t.Fatalf("debía rechazarse: %v", args)
		}
	}
	if len(b.resolves) != 1 {
		t.Fatalf("las llamadas rechazadas no deben llegar al backend: %d", len(b.resolves))
	}
	// Exactamente 500 caracteres de nota se acepta (límite inclusivo); annotation_id sigue funcionando.
	res, err = session.CallTool(ctx, &mcp.CallToolParams{Name: "canvas_resolve_feedback", Arguments: map[string]any{
		"project": "tsugi", "canvas_id": "tsugi-mvp", "annotation_id": "ann_a", "note": strings.Repeat("x", 500),
	}})
	if err != nil || res.IsError || len(b.resolves) != 2 {
		t.Fatalf("nota de 500 con annotation_id: err=%v res=%+v", err, res)
	}

	res, err = session.CallTool(ctx, &mcp.CallToolParams{Name: "canvas_get_feedback", Arguments: map[string]any{
		"project": "tsugi", "canvas_id": "tsugi-mvp", "intent": "directive",
	}})
	if err != nil || res.IsError || len(b.feedback) != 1 || b.feedback[0].Intent != "directive" {
		t.Fatalf("canvas_get_feedback intent: err=%v feedback=%+v", err, b.feedback)
	}
}

func manyIDs(n int) []any {
	out := make([]any, n)
	for i := range out {
		out[i] = "ann_" + strings.Repeat("a", 1+i%30) + string(rune('a'+i%26)) + strings.Repeat("b", i/26)
	}
	return out
}

// Todas las llamadas HTTP del puente de lienzos pasan por el client() compartido (donde el
// transporte de autenticación agrega el token), nunca por un http.Client propio.
func TestCanvasBridge_UsesSharedClientForEveryCall(t *testing.T) {
	var mu sync.Mutex
	seen := map[string]string{}
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		mu.Lock()
		seen[r.Method+" "+r.URL.Path] = r.Header.Get("X-Shared-Client") + "|" + r.URL.RawQuery + "|" + string(body)
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"ok": true})
	}))
	defer ts.Close()
	client := &http.Client{Transport: headerTransport{base: http.DefaultTransport}}
	b := &HTTPBridgeBackend{BaseURL: ts.URL, Client: client}
	ctx := context.Background()

	if _, err := b.CanvasRegister(ctx, CanvasRegisterInput{Project: "tsugi", DirPath: "C:/x"}); err != nil {
		t.Fatal(err)
	}
	if _, err := b.CanvasList(ctx, CanvasListInput{Project: "tsugi"}); err != nil {
		t.Fatal(err)
	}
	if _, err := b.CanvasGetFeedback(ctx, CanvasFeedbackInput{Project: "tsugi", CanvasID: "c", Intent: "question"}); err != nil {
		t.Fatal(err)
	}
	if _, err := b.CanvasResolveFeedback(ctx, CanvasResolveInput{Project: "tsugi", CanvasID: "c", AnnotationID: "ann_a", IDs: []string{"ann_b", "ann_a"}, Note: "n"}); err != nil {
		t.Fatal(err)
	}
	if _, err := b.CanvasHandoff(ctx, CanvasHandoffInput{Project: "tsugi", CanvasID: "c", BoardFile: "Hero.dc.html", Status: "sent"}); err != nil {
		t.Fatal(err)
	}
	want := []string{
		"POST /api/canvases/register",
		"GET /api/canvases",
		"GET /api/canvases/tsugi/c/annotations",
		"POST /api/canvases/tsugi/c/annotations/resolve",
		"PUT /api/canvases/tsugi/c/handoffs",
	}
	for _, k := range want {
		v, ok := seen[k]
		if !ok || !strings.HasPrefix(v, "yes|") {
			t.Fatalf("%s no pasó por el client() compartido: %q (vistos %v)", k, v, seen)
		}
	}
	if v := seen["GET /api/canvases/tsugi/c/annotations"]; !strings.Contains(v, "intent=question") {
		t.Fatalf("el filtro intent no viajó: %q", v)
	}
	if v := seen["POST /api/canvases/tsugi/c/annotations/resolve"]; !strings.Contains(v, `"ids":["ann_a","ann_b"]`) || !strings.Contains(v, `"resolvedBy":"agente"`) {
		t.Fatalf("cuerpo del lote inesperado: %q", v)
	}
}

type headerTransport struct{ base http.RoundTripper }

func (h headerTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	c := r.Clone(r.Context())
	c.Header.Set("X-Shared-Client", "yes")
	return h.base.RoundTrip(c)
}
