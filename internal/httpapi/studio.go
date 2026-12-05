package httpapi

import (
	"embed"
	"errors"
	"io"
	"net/http"
	"strings"
)

//go:embed studio/*.html studio/*.css studio/*.mjs
var studioFiles embed.FS

var studioTypes = map[string]string{
	"index.html":   "text/html; charset=utf-8",
	"style.css":    "text/css; charset=utf-8",
	"app.mjs":      "text/javascript; charset=utf-8",
	"api.mjs":      "text/javascript; charset=utf-8",
	"elements.mjs": "text/javascript; charset=utf-8",
	"program.mjs":  "text/javascript; charset=utf-8",
	"casting.mjs":  "text/javascript; charset=utf-8",
	"runbook.mjs":  "text/javascript; charset=utf-8",
	"crew.mjs":     "text/javascript; charset=utf-8",
}

func studioResource(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("asset")
	if name == "" {
		name = "index.html"
	}
	contentType, known := studioTypes[name]
	if !known {
		fail(w, http.StatusNotFound, errors.New("studio asset not found"))
		return
	}
	file, err := studioFiles.Open("studio/" + name)
	if err != nil {
		storageError(w, err)
		return
	}
	defer file.Close()
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Security-Policy", "default-src 'self'; style-src 'self'; object-src 'none'; base-uri 'none'")
	if r.Method == http.MethodHead {
		return
	}
	if _, err := io.Copy(w, file); err != nil {
		return
	}
}

func studioHome(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" && !strings.HasSuffix(r.URL.Path, "/") {
		fail(w, http.StatusNotFound, errors.New("page not found"))
		return
	}
	http.Redirect(w, r, "/studio/", http.StatusTemporaryRedirect)
}
