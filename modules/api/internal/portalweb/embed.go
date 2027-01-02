package portalweb

import (
	"bytes"
	"embed"
	"io/fs"
	"net/http"
	"path"
	"strings"
	"time"
)

//go:embed static
var static embed.FS

// Handler serves the embedded portal SPA. It never handles /api/, /v1/,
// /healthz or /metrics: unknown API routes remain JSON 404s from the router,
// and every other GET falls back to index.html for client-side navigation.
func Handler() http.Handler {
	sub, err := fs.Sub(static, "static")
	if err != nil {
		panic(err)
	}
	index, err := fs.ReadFile(sub, "index.html")
	if err != nil {
		panic(err)
	}
	files := http.FileServer(http.FS(sub))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			http.NotFound(w, r)
			return
		}
		clean := path.Clean("/" + r.URL.Path)
		if strings.HasPrefix(clean, "/api/") || clean == "/api" ||
			strings.HasPrefix(clean, "/v1/") || clean == "/v1" ||
			clean == "/healthz" || clean == "/metrics" {
			w.Header().Set("Content-Type", "application/json; charset=utf-8")
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"error":"rota não encontrada"}`))
			return
		}
		name := strings.TrimPrefix(clean, "/")
		if name == "index.html" {
			serveIndex(w, r, index)
			return
		}
		if name == "" {
			serveIndex(w, r, index)
			return
		}
		if info, statErr := fs.Stat(sub, name); statErr != nil || info.IsDir() {
			serveIndex(w, r, index)
			return
		}
		w.Header().Set("Cache-Control", "public, max-age=300")
		r.URL.Path = "/" + name
		files.ServeHTTP(w, r)
	})
}

// serveIndex writes the shell directly instead of rewriting the request to
// /index.html: http.FileServer redirects that name back to "./", which would
// bounce GET / into a redirect instead of serving the page.
func serveIndex(w http.ResponseWriter, r *http.Request, index []byte) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	http.ServeContent(w, r, "index.html", time.Time{}, bytes.NewReader(index))
}
