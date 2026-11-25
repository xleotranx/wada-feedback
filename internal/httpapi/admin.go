package httpapi

import (
	"net/http"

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
