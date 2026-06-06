package http

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

// SPAHandler sirve los archivos estáticos del build del frontend desde distDir.
//
// Reglas:
//   - Si la ruta empieza con /api/ o /health → 404 (la API ya tiene sus propios
//     handlers; esto sólo se llama si nada antes la atendió).
//   - Si la ruta corresponde a un archivo real en distDir → se sirve tal cual
//     (con sus headers de Content-Type, gzip, etc).
//   - Cualquier otra ruta → sirve index.html para que el router de React
//     maneje el path en cliente (deep-links como /r/ABC123 o /rooms/<id>).
//
// distDir vacío significa "no hay frontend embebido" — devuelve 503.
func SPAHandler(distDir string) http.Handler {
	if distDir == "" {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			http.Error(w, "frontend not configured", http.StatusServiceUnavailable)
		})
	}
	fs := http.FileServer(http.Dir(distDir))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := r.URL.Path
		// Nunca interceptamos rutas reservadas
		if strings.HasPrefix(p, "/api/") || p == "/health" {
			http.NotFound(w, r)
			return
		}
		// ¿Existe el archivo en disco?
		full := filepath.Join(distDir, filepath.Clean(p))
		// Evita ../ traversal: si Clean nos saca de distDir, abortamos.
		absDist, _ := filepath.Abs(distDir)
		absFull, _ := filepath.Abs(full)
		if absDist != "" && !strings.HasPrefix(absFull, absDist) {
			http.NotFound(w, r)
			return
		}
		if info, err := os.Stat(full); err == nil && !info.IsDir() {
			fs.ServeHTTP(w, r)
			return
		}
		// Fallback al SPA: cualquier ruta de cliente cae a index.html
		http.ServeFile(w, r, filepath.Join(distDir, "index.html"))
	})
}
