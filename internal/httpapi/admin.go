package httpapi

import (
	"bytes"
	"io"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"

	"wada-feedback/internal/service"
)

func (h *Handler) ListCategories(w http.ResponseWriter, r *http.Request) {
	cats, err := h.svc.ListCategories(r.Context())
	if err != nil {
		h.error(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"categories": cats})
}

func (h *Handler) CreateCategory(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Name string `json:"name"`
	}
	if err := decode(w, r, &in); err != nil {
		h.error(w, r, err)
		return
	}
	cat, err := h.svc.CreateCategory(r.Context(), currentUser(r), in.Name)
	if err != nil {
		h.error(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, cat)
}

func (h *Handler) UpdateCategory(w http.ResponseWriter, r *http.Request) {
	id, err := idParam(r)
	if err != nil {
		h.error(w, r, err)
		return
	}
	var in struct {
		Name     string `json:"name"`
		Position *int64 `json:"position"`
	}
	if err := decode(w, r, &in); err != nil {
		h.error(w, r, err)
		return
	}
	cat, err := h.svc.UpdateCategory(r.Context(), currentUser(r), id, in.Name, in.Position)
	if err != nil {
		h.error(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, cat)
}

func (h *Handler) DeleteCategory(w http.ResponseWriter, r *http.Request) {
	id, err := idParam(r)
	if err != nil {
		h.error(w, r, err)
		return
	}
	if err := h.svc.DeleteCategory(r.Context(), currentUser(r), id); err != nil {
		h.error(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) ListStatuses(w http.ResponseWriter, r *http.Request) {
	statuses, err := h.svc.ListStatuses(r.Context())
	if err != nil {
		h.error(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"statuses": statuses})
}

func (h *Handler) CreateStatus(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Name string `json:"name"`
		Kind string `json:"kind"`
	}
	if err := decode(w, r, &in); err != nil {
		h.error(w, r, err)
		return
	}
	status, err := h.svc.CreateStatus(r.Context(), currentUser(r), in.Name, service.StatusKind(in.Kind))
	if err != nil {
		h.error(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, status)
}

func (h *Handler) RenameStatus(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Name string `json:"name"`
	}
	if err := decode(w, r, &in); err != nil {
		h.error(w, r, err)
		return
	}
	status, err := h.svc.RenameStatus(r.Context(), currentUser(r), chi.URLParam(r, "slug"), in.Name)
	if err != nil {
		h.error(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, status)
}

func (h *Handler) DeleteStatus(w http.ResponseWriter, r *http.Request) {
	var in struct {
		MoveTo string `json:"moveTo"`
	}
	if err := decode(w, r, &in); err != nil {
		h.error(w, r, err)
		return
	}
	if err := h.svc.DeleteStatus(r.Context(), currentUser(r), chi.URLParam(r, "slug"), in.MoveTo); err != nil {
		h.error(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) Triage(w http.ResponseWriter, r *http.Request) {
	if bucket := r.URL.Query().Get("bucket"); bucket != "" {
		page, err := h.svc.TriageOne(r.Context(), currentUser(r), bucket, r.URL.Query().Get("cursor"))
		if err != nil {
			h.error(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, page)
		return
	}
	q := r.URL.Query()
	page, err := h.svc.TriagePage(r.Context(), currentUser(r), service.TriageQuery{
		New:        q.Get("new"),
		NeedsReply: q.Get("needsReply"),
		Stale:      q.Get("stale"),
		Ready:      q.Get("ready"),
	})
	if err != nil {
		h.error(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, page)
}

func (h *Handler) GetAdminSettings(w http.ResponseWriter, r *http.Request) {
	st, err := h.svc.GetAdminSettings(r.Context(), currentUser(r))
	if err != nil {
		h.error(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, st)
}

func (h *Handler) UpdateAdminSettings(w http.ResponseWriter, r *http.Request) {
	var in service.UpdateSettingsInput
	if err := decode(w, r, &in); err != nil {
		h.error(w, r, err)
		return
	}
	st, err := h.svc.UpdateAdminSettings(r.Context(), currentUser(r), in)
	if err != nil {
		h.error(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, st)
}

func (h *Handler) TestWebhook(w http.ResponseWriter, r *http.Request) {
	if err := h.svc.TestWebhook(r.Context(), currentUser(r)); err != nil {
		h.error(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (h *Handler) ListUsers(w http.ResponseWriter, r *http.Request) {
	users, err := h.svc.ListUsers(r.Context(), currentUser(r))
	if err != nil {
		h.error(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"users": users})
}

func (h *Handler) SetUserRole(w http.ResponseWriter, r *http.Request) {
	id, err := idParam(r)
	if err != nil {
		h.error(w, r, err)
		return
	}
	var in struct {
		IsAdmin bool `json:"isAdmin"`
	}
	if err := decode(w, r, &in); err != nil {
		h.error(w, r, err)
		return
	}
	u, err := h.svc.SetUserRole(r.Context(), currentUser(r), id, in.IsAdmin)
	if err != nil {
		h.error(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, u)
}

// ExportCSV streams all ideas or comments as a CSV download.
func (h *Handler) ExportCSV(w http.ResponseWriter, r *http.Request) {
	kind := r.URL.Query().Get("kind")
	if kind != "ideas" && kind != "comments" {
		writeError(w, http.StatusBadRequest, "invalid_export", "Export ideas or comments.")
		return
	}
	// Buffer first: a failure halfway must be a clean error, not a truncated file.
	var buf bytes.Buffer
	if err := h.svc.ExportCSV(r.Context(), currentUser(r), kind, &buf); err != nil {
		h.error(w, r, err)
		return
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="`+kind+"-"+time.Now().UTC().Format("2006-01-02")+`.csv"`)
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(buf.Bytes())
}

// BulkSetStatus moves several triage ideas to one status ({ids, status}).
func (h *Handler) BulkSetStatus(w http.ResponseWriter, r *http.Request) {
	var in struct {
		IDs    []int64        `json:"ids"`
		Status service.Status `json:"status"`
	}
	if err := decode(w, r, &in); err != nil {
		h.error(w, r, err)
		return
	}
	res, err := h.svc.BulkSetStatus(r.Context(), currentUser(r), in.IDs, in.Status)
	if err != nil {
		h.error(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (h *Handler) Insights(w http.ResponseWriter, r *http.Request) {
	in, err := h.svc.Insights(r.Context(), currentUser(r))
	if err != nil {
		h.error(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, in)
}

func (h *Handler) Deliveries(w http.ResponseWriter, r *http.Request) {
	d, err := h.svc.Deliveries(r.Context(), currentUser(r))
	if err != nil {
		h.error(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, d)
}

func (h *Handler) RetryMail(w http.ResponseWriter, r *http.Request) {
	n, err := h.svc.RetryMail(r.Context(), currentUser(r))
	if err != nil {
		h.error(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]int64{"retried": n})
}

func (h *Handler) SendDigestPreview(w http.ResponseWriter, r *http.Request) {
	if err := h.svc.SendDigestPreview(r.Context(), currentUser(r)); err != nil {
		h.error(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (h *Handler) UploadLogo(w http.ResponseWriter, r *http.Request) {
	const limit = 2 << 20
	r.Body = http.MaxBytesReader(w, r.Body, limit+(64<<10))
	if err := r.ParseMultipartForm(limit); err != nil {
		writeError(w, http.StatusBadRequest, "file_too_large", "Logos must be under 2 MB.")
		return
	}
	if r.MultipartForm != nil {
		defer r.MultipartForm.RemoveAll()
	}
	f, _, err := r.FormFile("file")
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_image", "Please choose an image file to upload.")
		return
	}
	defer f.Close()
	raw, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil {
		h.serverError(w, r, err)
		return
	}
	st, err := h.svc.SetLogo(r.Context(), currentUser(r), raw)
	if err != nil {
		h.error(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, st)
}

func (h *Handler) RemoveLogo(w http.ResponseWriter, r *http.Request) {
	st, err := h.svc.RemoveLogo(r.Context(), currentUser(r))
	if err != nil {
		h.error(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, st)
}

// SiteLogo serves the workspace logo. URLs carry a version, so a short cache is plenty.
func (h *Handler) SiteLogo(w http.ResponseWriter, r *http.Request) {
	b := h.svc.Logo(r.Context())
	if b == nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "public, max-age=86400")
	_, _ = w.Write(b)
}

func (h *Handler) ListAPITokens(w http.ResponseWriter, r *http.Request) {
	tokens, err := h.svc.ListAPITokens(r.Context(), currentUser(r))
	if err != nil {
		h.error(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"tokens": tokens})
}

func (h *Handler) CreateAPIToken(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Name  string `json:"name"`
		Scope string `json:"scope"`
	}
	if err := decode(w, r, &in); err != nil {
		h.error(w, r, err)
		return
	}
	t, err := h.svc.CreateAPIToken(r.Context(), currentUser(r), in.Name, in.Scope)
	if err != nil {
		h.error(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, t)
}

func (h *Handler) RevokeAPIToken(w http.ResponseWriter, r *http.Request) {
	id, err := idParam(r)
	if err != nil {
		h.error(w, r, err)
		return
	}
	if err := h.svc.RevokeAPIToken(r.Context(), currentUser(r), id); err != nil {
		h.error(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
