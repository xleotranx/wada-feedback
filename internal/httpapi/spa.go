package httpapi

import (
	"bytes"
	"errors"
	"html"
	"io/fs"
	"net/http"
	"path"
	"strings"

	"wada-feedback/internal/service"
)

// SPAHandler serves the built React app. Real files are served as-is (hashed
// assets get a long cache); any other path falls back to index.html so client
// routes like /p/42-dark-mode work on reload. meta (optional) fills the page
// title and link-preview tags per route, since crawlers run no JavaScript.
func SPAHandler(dist fs.FS, meta func(*http.Request) service.PageMeta) http.Handler {
	files := http.FileServerFS(dist)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		name := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
		if name != "" && name != "index.html" {
			if st, err := fs.Stat(dist, name); err == nil && !st.IsDir() {
				if strings.HasPrefix(name, "assets/") {
					w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
				}
				files.ServeHTTP(w, r)
				return
			}
			if path.Ext(name) != "" {
				http.NotFound(w, r) // a missing file, not a client route
				return
			}
		}
		index, err := fs.ReadFile(dist, "index.html")
		if errors.Is(err, fs.ErrNotExist) {
			http.Error(w, "Frontend not built. Run `make build` (or use `make dev`).", http.StatusNotFound)
			return
		}
		if err != nil {
			http.Error(w, "internal error", http.StatusInternalServerError)
			return
		}
		if meta != nil {
			index = injectMeta(index, meta(r))
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-cache")
		_, _ = w.Write(index)
	})
}

// injectMeta replaces the static <title> and adds description / Open Graph
// tags. Every value is HTML-escaped: titles are user-written.
func injectMeta(index []byte, m service.PageMeta) []byte {
	e := html.EscapeString
	var tags strings.Builder
	tags.WriteString("<title>" + e(m.Title) + "</title>")
	tags.WriteString(`<meta name="description" content="` + e(m.Description) + `" />`)
	tags.WriteString(`<meta property="og:title" content="` + e(m.Title) + `" />`)
	tags.WriteString(`<meta property="og:description" content="` + e(m.Description) + `" />`)
	tags.WriteString(`<meta property="og:type" content="` + e(m.Type) + `" />`)
	if m.URL != "" {
		tags.WriteString(`<meta property="og:url" content="` + e(m.URL) + `" />`)
		tags.WriteString(`<link rel="canonical" href="` + e(m.URL) + `" />`)
	}
	tags.WriteString(`<meta name="twitter:card" content="summary" />`)
	if m.NoIndex {
		tags.WriteString(`<meta name="robots" content="noindex" />`)
	}
	start := bytes.Index(index, []byte("<title>"))
	end := bytes.Index(index, []byte("</title>"))
	if start < 0 || end < start {
		// No <title> to replace: add the tags at the end of <head>.
		head := bytes.Index(index, []byte("</head>"))
		if head < 0 {
			return index
		}
		start, end = head, head-len("</title>")
	}
	out := make([]byte, 0, len(index)+tags.Len())
	out = append(out, index[:start]...)
	out = append(out, tags.String()...)
	return append(out, index[end+len("</title>"):]...)
}
