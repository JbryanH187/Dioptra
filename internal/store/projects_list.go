package store

import (
	"context"
	"fmt"
	"strings"
)

// ProjectSummary describe un "space" (proyecto) con su actividad agregada para la barra lateral.
type ProjectSummary struct {
	Key          string   `json:"key"`
	Name         string   `json:"name"`
	Reports      int      `json:"reports"`
	LastActivity string   `json:"lastActivity"`
	Tools        []string `json:"tools"`
	Models       []string `json:"models"`
	Aliases      []string `json:"aliases"`
	ParentKey    string   `json:"parentKey,omitempty"`
	SubLabel     string   `json:"subLabel,omitempty"`
	HasCanvas    bool     `json:"hasCanvas,omitempty"`
}

// ListProjects agrupa por clave canónica (alias resueltos), ordenado por última actividad descendente.
// Name es la grafía del primer reporte publicado del grupo.
func (s *Store) ListProjects(ctx context.Context) ([]ProjectSummary, error) {
	rows, err := s.db.QueryContext(ctx, `
		WITH resolved AS (
			SELECT r.rowid AS rid,
			       COALESCE(a.canonical_key, r.project_key) AS gkey,
			       r.project AS project,
			       r.ts AS ts,
			       COALESCE(NULLIF(r.updated_at, ''), r.ts) AS act,
			       r.tool AS tool,
			       r.model AS model,
			       ROW_NUMBER() OVER (
			         PARTITION BY COALESCE(a.canonical_key, r.project_key)
			         ORDER BY r.ts ASC, r.rowid ASC
			       ) AS rn
			FROM reports r
			LEFT JOIN project_aliases a ON a.alias_key = r.project_key
		)
		SELECT gkey,
		       COALESCE(MAX(CASE WHEN rn = 1 THEN project END), gkey),
		       COUNT(*),
		       MAX(act),
		       COALESCE(GROUP_CONCAT(DISTINCT NULLIF(tool, '')), ''),
		       COALESCE(GROUP_CONCAT(DISTINCT NULLIF(model, '')), '')
		FROM resolved
		GROUP BY gkey
		ORDER BY 4 DESC`)
	if err != nil {
		return nil, fmt.Errorf("listando proyectos: %w", err)
	}
	defer rows.Close()

	out := []ProjectSummary{}
	for rows.Next() {
		var p ProjectSummary
		var tools, models string
		if err := rows.Scan(&p.Key, &p.Name, &p.Reports, &p.LastActivity, &tools, &models); err != nil {
			return nil, err
		}
		p.Tools = splitCSV(tools)
		p.Models = splitCSV(models)
		p.Aliases = []string{}
		out = append(out, p)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	aliases, err := s.ListProjectAliases(ctx)
	if err != nil {
		return nil, err
	}
	idx := map[string]int{}
	for i, p := range out {
		idx[p.Key] = i
	}
	for _, a := range aliases {
		if i, ok := idx[a.CanonicalKey]; ok {
			out[i].Aliases = append(out[i].Aliases, a.AliasKey)
		}
	}
	if groups, err := s.ListWorkspaceGroups(ctx); err == nil {
		for _, g := range groups {
			if i, ok := idx[g.ProjectKey]; ok {
				out[i].ParentKey = g.ParentKey
				out[i].SubLabel = g.Label
			}
		}
	}
	if canvases, err := s.ListDesignCanvases(ctx, ""); err == nil {
		for _, c := range canvases {
			if i, ok := idx[c.ProjectKey]; ok {
				out[i].HasCanvas = true
			}
		}
	}
	return out, nil
}

func splitCSV(s string) []string {
	out := []string{}
	for _, part := range strings.Split(s, ",") {
		if part = strings.TrimSpace(part); part != "" {
			out = append(out, part)
		}
	}
	return out
}
