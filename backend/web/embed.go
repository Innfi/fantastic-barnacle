// Package web serves the embedded frontend build (Vite output in web/dist).
package web

import (
	"embed"
	"errors"
	"io/fs"
	"net/http"
	"path"
	"strings"
)

//go:embed all:dist
var dist embed.FS

// Handler returns an http.Handler serving the embedded frontend.
func Handler() http.Handler {
	sub, err := fs.Sub(dist, "dist")
	if err != nil {
		panic(err) // "dist" is embedded at compile time; this cannot fail
	}
	return NewSPAHandler(sub)
}

// NewSPAHandler serves static files from fsys and falls back to index.html for
// unknown paths so client-side routes work. If index.html is missing (frontend
// not built yet), it responds 503 with a hint.
func NewSPAHandler(fsys fs.FS) http.Handler {
	files := http.FileServerFS(fsys)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		name := strings.TrimPrefix(path.Clean("/"+r.URL.Path), "/")
		if name != "" && name != "index.html" {
			if info, err := fs.Stat(fsys, name); err == nil && !info.IsDir() {
				files.ServeHTTP(w, r)
				return
			}
		}

		if _, err := fs.Stat(fsys, "index.html"); errors.Is(err, fs.ErrNotExist) {
			http.Error(w, "frontend not built: run `npm run build` in frontend/, then rebuild the server",
				http.StatusServiceUnavailable)
			return
		}
		w.Header().Set("Cache-Control", "no-cache")
		http.ServeFileFS(w, r, fsys, "index.html")
	})
}
