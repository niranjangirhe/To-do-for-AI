// Package webui serves the web viewer built from apps/viewer/ (React + Vite).
//
// `npm run build` in apps/viewer/ writes into static/app/, which is embedded into
// the binary. When it hasn't been built, a placeholder page is served, so
// plain `go build` and `go test` always work.
package webui

import (
	"embed"
	"io/fs"
	"net/http"
	"path"
	"strings"
)

//go:embed all:static
var files embed.FS

// csp: same-origin only, no inline scripts. Inline style attributes are
// allowed (React uses them); agent-written Markdown is sanitized anyway.
const csp = "default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; " +
	"connect-src 'self'; font-src 'self'; object-src 'none'; base-uri 'none'; form-action 'self'; frame-ancestors 'none'"

// Built reports whether the real viewer is embedded.
func Built() bool {
	_, err := fs.Stat(files, "static/app/index.html")
	return err == nil
}

// Handler serves the viewer: real files when they exist, otherwise
// index.html so client-side routes (/items/td_x) work on reload.
func Handler() http.Handler {
	app, _ := fs.Sub(files, "static/app")
	built := Built()
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		h := w.Header()
		h.Set("Content-Security-Policy", csp)
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")

		if !built {
			h.Set("Cache-Control", "no-cache")
			b, _ := files.ReadFile("static/placeholder.html")
			h.Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write(b)
			return
		}
		p := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
		if p != "" && p != "index.html" {
			if st, err := fs.Stat(app, p); err == nil && !st.IsDir() {
				if strings.HasPrefix(p, "assets/") {
					h.Set("Cache-Control", "public, max-age=31536000, immutable") // file names are hashed
				}
				http.ServeFileFS(w, r, app, p)
				return
			}
			if strings.HasPrefix(p, "assets/") {
				http.NotFound(w, r)
				return
			}
		}
		h.Set("Cache-Control", "no-cache")
		b, _ := fs.ReadFile(app, "index.html")
		h.Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write(b)
	})
}
