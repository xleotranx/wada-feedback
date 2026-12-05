package httpapi

import "net/http"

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
	page, err := h.svc.Notifications(r.Context(), currentUser(r))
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
