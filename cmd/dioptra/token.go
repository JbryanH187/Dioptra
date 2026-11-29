package main

import (
	"dioptra/internal/server"
)

// loadServeToken carga o crea ~/.dioptra/token (junto a publishers.json y
// roots.json) antes de que `dioptra serve` escuche. Permisos 0600 y, en
// Windows, ACL protegida solo para el usuario actual (best-effort).
func loadServeToken(reportsDir string) (string, error) {
	return server.LoadOrCreateToken(server.TokenFilePath(reportsDir), restrictTokenFile)
}

// localTokenFunc devuelve el lector de token que usan los clientes del demonio
// (`dioptra mcp`, `open`, `render`). Se evalúa en cada solicitud, después de
// EnsureDaemon, porque el demonio recién lanzado crea el archivo al arrancar.
func localTokenFunc(reportsDir string) func() string {
	path := server.TokenFilePath(reportsDir)
	return func() string { return server.ReadTokenFile(path) }
}
