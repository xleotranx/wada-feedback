package httpapi

import (
	"net/http"
	"strconv"
)

func (h *Handler) ToggleFollow(w http.ResponseWriter, r *http.Request) {
	id, err := idParam(r)
	if err != nil {
		h.error(w, r, err)
		return
	}
	res, err := h.svc.ToggleFollow(r.Context(), currentUser(r), id)
	if err != nil {
		h.error(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (h *Handler) Notifications(w http.ResponseWriter, r *http.Request) {
	var before int64
	if raw := r.URL.Query().Get("before"); raw != "" {
		var err error
		before, err = strconv.ParseInt(raw, 10, 64)
		if err != nil || before <= 0 {
			writeError(w, http.StatusBadRequest, "invalid_cursor", "Invalid page cursor.")
			return
		}
	}
	page, err := h.svc.Notifications(r.Context(), currentUser(r), before)
	if err != nil {
		h.error(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, page)
}

func (h *Handler) MarkNotificationsRead(w http.ResponseWriter, r *http.Request) {
	if err := h.svc.MarkNotificationsRead(r.Context(), currentUser(r)); err != nil {
		h.error(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]int64{"unread": 0})
}
