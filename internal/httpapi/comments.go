package httpapi

import (
	"net/http"
	"strconv"
)

func (h *Handler) ListComments(w http.ResponseWriter, r *http.Request) {
	id, err := idParam(r)
	if err != nil {
		h.error(w, r, err)
		return
	}
	var before int64
	if raw := r.URL.Query().Get("before"); raw != "" {
		before, err = strconv.ParseInt(raw, 10, 64)
		if err != nil || before <= 0 {
			writeError(w, http.StatusBadRequest, "invalid_cursor", "Invalid page cursor.")
			return
		}
	}
	page, err := h.svc.ListComments(r.Context(), id, before)
	if err != nil {
		h.error(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, page)
}

func (h *Handler) CreateComment(w http.ResponseWriter, r *http.Request) {
	id, err := idParam(r)
	if err != nil {
		h.error(w, r, err)
		return
	}
	var in struct {
		Body          string  `json:"body"`
		AttachmentIDs []int64 `json:"attachmentIds"`
	}
	if err := decode(w, r, &in); err != nil {
		h.error(w, r, err)
		return
	}
	c, err := h.svc.CreateComment(r.Context(), currentUser(r), id, in.Body, in.AttachmentIDs)
	if err != nil {
		h.error(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, c)
}

func (h *Handler) DeleteComment(w http.ResponseWriter, r *http.Request) {
	id, err := idParam(r)
	if err != nil {
		h.error(w, r, err)
		return
	}
	if err := h.svc.DeleteComment(r.Context(), currentUser(r), id); err != nil {
		h.error(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) EditComment(w http.ResponseWriter, r *http.Request) {
	id, err := idParam(r)
	if err != nil {
		h.error(w, r, err)
		return
	}
	var in struct {
		Body string `json:"body"`
	}
	if err := decode(w, r, &in); err != nil {
		h.error(w, r, err)
		return
	}
	c, err := h.svc.EditComment(r.Context(), currentUser(r), id, in.Body)
	if err != nil {
		h.error(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, c)
}
