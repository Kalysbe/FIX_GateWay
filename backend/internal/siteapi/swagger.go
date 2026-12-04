package siteapi

import (
	"embed"
	"io/fs"
	"net/http"
	"path"

	"github.com/fix-gateway/backend/docs"
)

// The website's own Swagger (поручение пользователя 04.12.2026), apart from
// the broker Swagger of the gateway: everything is embedded in the binary.
//
//go:embed swagger/index.html swagger/init.js swagger/openapi.yaml
var swaggerFiles embed.FS

// swaggerAssets maps public URLs to embedded files; a request path never
// becomes a file path.
var swaggerAssets = map[string]struct {
	fs   fs.FS
	file string
	typ  string
}{
	"/swagger":                           {swaggerFiles, "swagger/index.html", "text/html; charset=utf-8"},
	"/api/openapi.yaml":                  {swaggerFiles, "swagger/openapi.yaml", "application/yaml; charset=utf-8"},
	"/docs/swagger/init.js":              {swaggerFiles, "swagger/init.js", "text/javascript; charset=utf-8"},
	"/docs/swagger/swagger-ui-bundle.js": {docs.Assets, "swagger/swagger-ui-bundle.js", "text/javascript; charset=utf-8"},
	"/docs/swagger/swagger-ui.css":       {docs.Assets, "swagger/swagger-ui.css", "text/css; charset=utf-8"},
	"/docs/kse-favicon.png":              {docs.Assets, "kse-favicon.png", "image/png"},
	"/docs/logo_KSE.png":                 {docs.Assets, "logo_KSE.png", "image/png"},
}

func registerSwagger(mux *http.ServeMux) {
	for url := range swaggerAssets {
		mux.HandleFunc("GET "+url, serveSwaggerAsset)
	}
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/swagger", http.StatusFound)
	})
}

func serveSwaggerAsset(w http.ResponseWriter, r *http.Request) {
	a, ok := swaggerAssets[path.Clean(r.URL.Path)]
	if !ok {
		http.NotFound(w, r)
		return
	}
	body, err := fs.ReadFile(a.fs, a.file)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", a.typ)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Content-Security-Policy", "default-src 'self'; img-src 'self' data:; style-src 'self' 'unsafe-inline'; script-src 'self'")
	_, _ = w.Write(body)
}
