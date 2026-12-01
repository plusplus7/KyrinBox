// Package web embeds the console and the shared local-only WASM crypto adapter.
package web

import (
	"embed"
	"io/fs"
	"net/http"
)

//go:embed dist
var assets embed.FS

func Handler() http.Handler {
	root, _ := fs.Sub(assets, "dist")
	files := http.FileServer(http.FS(root))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Content-Security-Policy", "default-src 'none'; script-src 'self' 'wasm-unsafe-eval'; worker-src 'self'; style-src 'self'; font-src 'self'; img-src 'self' data: https://q.qlogo.cn https://qzapp.qlogo.cn https://thirdqq.qlogo.cn; connect-src 'self' https:; base-uri 'none'; form-action 'self'; frame-ancestors 'none'; object-src 'none'")
		if r.Method != "GET" && r.Method != "HEAD" {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		if r.URL.RawQuery != "" {
			http.Error(w, "query parameters unsupported", http.StatusBadRequest)
			return
		}
		if r.URL.Path == "/" || r.URL.Path == "/receive" || r.URL.Path == "/login" || r.URL.Path == "/welcome" {
			http.ServeFileFS(w, r, root, "index.html")
			return
		}
		if len(r.URL.Path) > 8 && r.URL.Path[:8] == "/assets/" {
			files.ServeHTTP(w, r)
			return
		}
		http.NotFound(w, r)
	})
}
