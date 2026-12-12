// Package routes maps URLs to controllers, like routes/api.php in Laravel.
package routes

import (
	"io/fs"
	"net/http"
	"strings"

	"github.com/jwklijnsma/terp/app/http/controllers"
)

// Public lists the API paths that work without a token.
var Public = map[string]bool{
	"/api/v1/info": true,
}

// Register adds every route to mux. web is the built UI (may be nil in tests).
func Register(mux *http.ServeMux, c *controllers.Deps, web fs.FS) {
	mux.HandleFunc("GET /healthz", c.Healthz)
	mux.HandleFunc("GET /readyz", c.Readyz)

	mux.HandleFunc("GET /api/v1/info", c.Info)
	mux.HandleFunc("GET /api/v1/stats", c.Stats)
	mux.HandleFunc("GET /api/v1/servers", c.ListServers)
	mux.HandleFunc("GET /api/v1/engines", c.Engines)

	mux.HandleFunc("GET /api/v1/jobs", c.ListJobs)
	mux.HandleFunc("POST /api/v1/jobs", c.CreateJob)
	mux.HandleFunc("GET /api/v1/jobs/{id}", c.GetJob)
	mux.HandleFunc("DELETE /api/v1/jobs/{id}", c.DeleteJob)
	mux.HandleFunc("POST /api/v1/jobs/{id}/cancel", c.CancelJob)
	mux.HandleFunc("GET /api/v1/jobs/{id}/log", c.JobLog)
	mux.HandleFunc("GET /api/v1/jobs/{id}/files/{name...}", c.JobFile)

	mux.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"error":"not found","code":"errors.not_found"}`, http.StatusNotFound)
	})

	if web != nil {
		mux.Handle("/", spa(web))
	}
}

// spa serves the built React app; unknown paths get index.html so client-side
// routes work on reload.
func spa(web fs.FS) http.Handler {
	files := http.FileServerFS(web)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := strings.TrimPrefix(r.URL.Path, "/")
		if p != "" {
			if st, err := fs.Stat(web, p); err == nil && !st.IsDir() {
				if strings.HasPrefix(p, "assets/") { // file names carry a content hash
					w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
				}
				files.ServeHTTP(w, r)
				return
			}
		}
		w.Header().Set("Cache-Control", "no-cache")
		http.ServeFileFS(w, r, web, "index.html")
	})
}
