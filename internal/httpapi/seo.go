package httpapi

import (
	"encoding/xml"
	"errors"
	"net/http"

	"wada-feedback/internal/service"
)

func (h *Handler) RobotsTxt(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Cache-Control", "public, max-age=3600")
	_, _ = w.Write([]byte(h.svc.RobotsTxt(r.Context())))
}

type sitemapURL struct {
	Loc     string `xml:"loc"`
	LastMod string `xml:"lastmod,omitempty"`
}

type sitemapDoc struct {
	XMLName xml.Name     `xml:"urlset"`
	NS      string       `xml:"xmlns,attr"`
	URLs    []sitemapURL `xml:"url"`
}

func (h *Handler) Sitemap(w http.ResponseWriter, r *http.Request) {
	entries, err := h.svc.Sitemap(r.Context())
	if errors.Is(err, service.ErrUnauthorized) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		h.error(w, r, err)
		return
	}
	doc := sitemapDoc{NS: "http://www.sitemaps.org/schemas/sitemap/0.9"}
	for _, e := range entries {
		doc.URLs = append(doc.URLs, sitemapURL{Loc: e.Loc, LastMod: e.LastMod})
	}
	w.Header().Set("Content-Type", "application/xml; charset=utf-8")
	w.Header().Set("Cache-Control", "public, max-age=3600")
	_, _ = w.Write([]byte(xml.Header))
	enc := xml.NewEncoder(w)
	enc.Indent("", "  ")
	_ = enc.Encode(doc)
}
