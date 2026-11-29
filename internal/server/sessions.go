package server

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"dioptra/internal/roots"
	"dioptra/internal/store"
)

// Vista "Sesiones" (adaptación de Gentle Tower): lista las sesiones abiertas de
// Genius Shell / Gentle Shell leyendo sus archivos de estado universales
// `gentle-shell.agent-status/v1` (<home>/agent-status/<sha256(sesión)>.json).
// Solo lectura, local, acotada y con caché por (mtime, size) para 0 I/O redundante en sondeos.

const (
	agentStatusSchema   = "gentle-shell.agent-status/v1"
	maxStatusFileBytes  = 64 * 1024
	maxSessionTitleRead = 512 * 1024
	maxSessionsReturned = 200
	maxActivityItems    = 6
	staleAfter          = 10 * time.Minute // sin actualizaciones: probablemente cerrada o colgada
	dropAfter           = 24 * time.Hour   // demasiado vieja para mostrarse
)

// AgentActivity resume un subagente o proceso en segundo plano activo/reciente (acotado, v4.9+).
type AgentActivity struct {
	Kind   string `json:"kind"` // subagent | job
	Name   string `json:"name"`
	State  string `json:"state"` // running | done | failed
	Model  string `json:"model,omitempty"`
	Detail string `json:"detail,omitempty"`
}

// AgentSession es lo que la UI necesita de cada sesión.
type AgentSession struct {
	Agent            string          `json:"agent"`
	Session          string          `json:"session"`
	Project          string          `json:"project"`
	CanonicalProject string          `json:"canonicalProject,omitempty"`
	ParentWorkspace  string          `json:"parentWorkspace,omitempty"`
	Cwd              string          `json:"cwd"`
	State            string          `json:"state"` // working | blocked | idle
	Task             string          `json:"task,omitempty"`
	SessionTitle     string          `json:"sessionTitle,omitempty"`
	Activity         []AgentActivity `json:"activity,omitempty"`
	UpdatedAt        string          `json:"updatedAt"`
	Stale            bool            `json:"stale"`
}

type agentStatusFile struct {
	Schema  string `json:"schema"`
	Agent   string `json:"agent"`
	Session string `json:"session"`
	Cwd     string `json:"cwd"`
	State   string `json:"state"`
	Task    *struct {
		Title string `json:"title"`
	} `json:"task"`
	Activity  []AgentActivity `json:"activity,omitempty"`
	UpdatedAt string          `json:"updatedAt"`
}

type cachedStatusEntry struct {
	modNano int64
	size    int64
	valid   bool
	parsed  agentStatusFile
}

type cachedTitleEntry struct {
	modNano int64
	size    int64
	title   string
}

var (
	sessionFileCacheMu sync.Mutex
	statusFileCache    = make(map[string]cachedStatusEntry, 64)
	sessionTitleCache  = make(map[string]cachedTitleEntry, 128)

	rootsCacheMu   sync.Mutex
	rootsCachePath string
	rootsCacheMod  int64
	rootsCacheSize int64
	rootsCacheReg  *roots.Registry
)

func loadCachedStatusFile(fullPath string, info os.FileInfo) (agentStatusFile, bool) {
	modNano := info.ModTime().UnixNano()
	size := info.Size()

	sessionFileCacheMu.Lock()
	if hit, ok := statusFileCache[fullPath]; ok && hit.modNano == modNano && hit.size == size {
		sessionFileCacheMu.Unlock()
		return hit.parsed, hit.valid
	}
	sessionFileCacheMu.Unlock()

	raw, err := os.ReadFile(fullPath)
	if err != nil {
		return agentStatusFile{}, false
	}
	var f agentStatusFile
	valid := json.Unmarshal(raw, &f) == nil && f.Schema == agentStatusSchema && f.Session != ""

	sessionFileCacheMu.Lock()
	if len(statusFileCache) > 512 {
		statusFileCache = make(map[string]cachedStatusEntry, 64)
	}
	statusFileCache[fullPath] = cachedStatusEntry{
		modNano: modNano,
		size:    size,
		valid:   valid,
		parsed:  f,
	}
	sessionFileCacheMu.Unlock()
	return f, valid
}

func loadCachedRoots(baseDir string) *roots.Registry {
	rPath := roots.FilePath(baseDir)
	info, err := os.Stat(rPath)
	if err != nil {
		return nil
	}
	modNano := info.ModTime().UnixNano()
	size := info.Size()

	rootsCacheMu.Lock()
	if rootsCacheReg != nil && rootsCachePath == rPath && rootsCacheMod == modNano && rootsCacheSize == size {
		reg := rootsCacheReg
		rootsCacheMu.Unlock()
		return reg
	}
	rootsCacheMu.Unlock()

	loaded, err := roots.Load(baseDir)
	if err != nil {
		return nil
	}
	rootsCacheMu.Lock()
	rootsCachePath = rPath
	rootsCacheMod = modNano
	rootsCacheSize = size
	rootsCacheReg = loaded
	rootsCacheMu.Unlock()
	return loaded
}

// sessionStatusDirs: directorios donde buscar estados. DIOPTRA_SESSION_DIRS
// (separados por el separador de rutas del SO) reemplaza los predeterminados.
func sessionStatusDirs() []string {
	if v := strings.TrimSpace(os.Getenv("DIOPTRA_SESSION_DIRS")); v != "" {
		return filepath.SplitList(v)
	}
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return nil
	}
	return []string{
		filepath.Join(home, ".genius_code", "data", "agent-status"),
		filepath.Join(home, ".gentle-pi", "agent-status"),
	}
}

// ReadAgentSessions lee y normaliza los estados de sesión de los directorios dados.
func ReadAgentSessions(dirs []string, now time.Time) []AgentSession {
	var out []AgentSession
	for _, dir := range dirs {
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, e := range entries {
			if e.IsDir() || !strings.HasSuffix(e.Name(), ".json") {
				continue
			}
			info, err := e.Info()
			if err != nil || !info.Mode().IsRegular() || info.Size() > maxStatusFileBytes {
				continue
			}
			fullPath := filepath.Join(dir, e.Name())
			f, ok := loadCachedStatusFile(fullPath, info)
			if !ok {
				continue
			}
			updated, err := time.Parse(time.RFC3339, f.UpdatedAt)
			if err != nil {
				updated = info.ModTime()
			}
			age := now.Sub(updated)
			if age > dropAfter {
				continue
			}
			state := f.State
			if state != "working" && state != "blocked" && state != "idle" {
				state = "idle"
			}
			s := AgentSession{
				Agent:     f.Agent,
				Session:   f.Session,
				Cwd:       f.Cwd,
				Project:   filepath.Base(filepath.Clean(f.Cwd)),
				State:     state,
				UpdatedAt: updated.UTC().Format(time.RFC3339),
				Stale:     age > staleAfter,
			}
			if f.Task != nil {
				s.Task = strings.TrimSpace(f.Task.Title)
			}
			if s.Task == "" {
				s.SessionTitle = readGeniusSessionTitle(dir, f.Session)
			}
			if len(f.Activity) > 0 {
				s.Activity = normalizeAgentActivity(f.Activity)
			}
			out = append(out, s)
		}
	}
	// Primero quien te necesita, luego quien trabaja, luego en espera; dentro, lo más reciente.
	rank := map[string]int{"blocked": 0, "working": 1, "idle": 2}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Stale != out[j].Stale {
			return !out[i].Stale
		}
		if rank[out[i].State] != rank[out[j].State] {
			return rank[out[i].State] < rank[out[j].State]
		}
		return out[i].UpdatedAt > out[j].UpdatedAt
	})
	if len(out) > maxSessionsReturned {
		out = out[:maxSessionsReturned]
	}
	return out
}

func truncateRunes(s string, max int) string {
	s = strings.TrimSpace(s)
	if s == "" || max <= 0 {
		return ""
	}
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	return string(r[:max])
}

func normalizeAgentActivity(items []AgentActivity) []AgentActivity {
	if len(items) == 0 {
		return nil
	}
	out := make([]AgentActivity, 0, min(len(items), maxActivityItems))
	for _, it := range items {
		if len(out) >= maxActivityItems {
			break
		}
		name := truncateRunes(it.Name, 48)
		if name == "" {
			continue
		}
		kind := strings.ToLower(strings.TrimSpace(it.Kind))
		if kind != "subagent" && kind != "job" {
			kind = "subagent"
		}
		st := strings.ToLower(strings.TrimSpace(it.State))
		if st != "running" && st != "done" && st != "failed" {
			st = "running"
		}
		out = append(out, AgentActivity{
			Kind:   kind,
			Name:   name,
			State:  st,
			Model:  truncateRunes(it.Model, 48),
			Detail: truncateRunes(it.Detail, 80),
		})
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func readGeniusSessionTitle(statusDir, sessionID string) string {
	id := strings.TrimSpace(sessionID)
	if id == "" || strings.ContainsAny(id, `/\`) || strings.Contains(id, "..") {
		return ""
	}
	sessFile := filepath.Join(filepath.Dir(statusDir), "sessions", id+".json")
	info, err := os.Stat(sessFile)
	if err != nil || !info.Mode().IsRegular() || info.Size() > maxSessionTitleRead {
		return ""
	}
	modNano := info.ModTime().UnixNano()
	size := info.Size()

	sessionFileCacheMu.Lock()
	if hit, ok := sessionTitleCache[sessFile]; ok && hit.modNano == modNano && hit.size == size {
		sessionFileCacheMu.Unlock()
		return hit.title
	}
	sessionFileCacheMu.Unlock()

	raw, err := os.ReadFile(sessFile)
	if err != nil {
		return ""
	}
	var doc struct {
		Title string `json:"title"`
	}
	title := ""
	if json.Unmarshal(raw, &doc) == nil {
		title = strings.TrimSpace(doc.Title)
	}

	sessionFileCacheMu.Lock()
	if len(sessionTitleCache) > 512 {
		sessionTitleCache = make(map[string]cachedTitleEntry, 64)
	}
	sessionTitleCache[sessFile] = cachedTitleEntry{modNano: modNano, size: size, title: title}
	sessionFileCacheMu.Unlock()
	return title
}

func (s *AppServer) enrichAgentSessions(ctx context.Context, list []AgentSession) {
	if len(list) == 0 || s.store == nil {
		return
	}
	reg := loadCachedRoots(s.store.BaseDir())
	var rootEntries []roots.Entry
	if reg != nil {
		rootEntries = reg.List()
	}

	// Cargar mapas una sola vez por petición en lugar de 2N-4N consultas SQLite en bucle
	aliasMap := make(map[string]string)
	if aliases, err := s.store.ListProjectAliases(ctx); err == nil {
		for _, a := range aliases {
			aliasMap[a.AliasKey] = a.CanonicalKey
		}
	}
	parentMap := make(map[string]string)
	if groups, err := s.store.ListWorkspaceGroups(ctx); err == nil {
		for _, g := range groups {
			parentMap[g.ProjectKey] = g.ParentKey
		}
	}

	for i := range list {
		proj := list[i].Project
		if len(rootEntries) > 0 && list[i].Cwd != "" {
			if matched := matchRootProjectEntries(rootEntries, list[i].Cwd); matched != "" {
				proj = matched
			}
		}
		key := store.ProjectKey(proj)
		canonical := key
		if mapped, ok := aliasMap[key]; ok && mapped != "" {
			canonical = mapped
		}
		list[i].CanonicalProject = canonical
		if parent, ok := parentMap[canonical]; ok && parent != "" {
			list[i].ParentWorkspace = parent
		}
	}
}

func matchRootProject(reg *roots.Registry, cwd string) string {
	if reg == nil {
		return ""
	}
	return matchRootProjectEntries(reg.List(), cwd)
}

func matchRootProjectEntries(entries []roots.Entry, cwd string) string {
	cleanCwd := strings.ToLower(filepath.Clean(cwd))
	bestProject := ""
	bestLen := 0
	for _, e := range entries {
		cleanRoot := strings.ToLower(filepath.Clean(e.Path))
		if cleanCwd == cleanRoot || strings.HasPrefix(cleanCwd, cleanRoot+string(filepath.Separator)) {
			if len(cleanRoot) > bestLen {
				bestLen = len(cleanRoot)
				bestProject = e.Project
			}
		}
	}
	return bestProject
}

func (s *AppServer) handleListSessions(w http.ResponseWriter, r *http.Request) {
	sessions := ReadAgentSessions(sessionStatusDirs(), time.Now())
	if sessions == nil {
		sessions = []AgentSession{}
	}
	s.enrichAgentSessions(r.Context(), sessions)
	writeJSON(w, http.StatusOK, map[string]any{"sessions": sessions})
}
