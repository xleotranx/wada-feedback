package httpapi

import (
	"net/http"

	"wada-feedback/internal/service"
)

func (h *Handler) ListPosts(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	page, err := h.svc.ListPosts(r.Context(), currentUser(r), service.ListInput{
		Sort: q.Get("sort"), Status: q.Get("status"), Query: q.Get("q"), Cursor: q.Get("cursor"),
	})
	if err != nil {
		h.error(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, page)
}

func (h *Handler) SimilarPosts(w http.ResponseWriter, r *http.Request) {
	posts, err := h.svc.SimilarPosts(r.Context(), currentUser(r), r.URL.Query().Get("q"))
	if err != nil {
		h.error(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"posts": posts})
}

func (h *Handler) GetPost(w http.ResponseWriter, r *http.Request) {
	id, err := idParam(r)
	if err != nil {
		h.error(w, r, err)
		return
	}
	p, err := h.svc.GetPost(r.Context(), currentUser(r), id)
	if err != nil {
		h.error(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, p)
}

type postInput struct {
	Title string `json:"title"`
	Body  string `json:"body"`
}

func (h *Handler) CreatePost(w http.ResponseWriter, r *http.Request) {
	var in postInput
	if err := decode(w, r, &in); err != nil {
		h.error(w, r, err)
		return
	}
	p, err := h.svc.CreatePost(r.Context(), currentUser(r), in.Title, in.Body)
	if err != nil {
		h.error(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, p)
}

func (h *Handler) UpdatePost(w http.ResponseWriter, r *http.Request) {
	id, err := idParam(r)
	if err != nil {
		h.error(w, r, err)
		return
	}
	var in postInput
	if err := decode(w, r, &in); err != nil {
		h.error(w, r, err)
		return
	}
	p, err := h.svc.UpdatePost(r.Context(), currentUser(r), id, in.Title, in.Body)
	if err != nil {
		h.error(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, p)
}

func (h *Handler) DeletePost(w http.ResponseWriter, r *http.Request) {
	id, err := idParam(r)
	if err != nil {
		h.error(w, r, err)
		return
	}
	if err := h.svc.DeletePost(r.Context(), currentUser(r), id); err != nil {
		h.error(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) Roadmap(w http.ResponseWriter, r *http.Request) {
	rm, err := h.svc.Roadmap(r.Context(), currentUser(r))
	if err != nil {
		h.error(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, rm)
}

func (h *Handler) UserActivity(w http.ResponseWriter, r *http.Request) {
	act, err := h.svc.UserActivity(r.Context(), currentUser(r))
	if err != nil {
		h.error(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, act)
}

func (h *Handler) ToggleVote(w http.ResponseWriter, r *http.Request) {
	id, err := idParam(r)
	if err != nil {
		h.error(w, r, err)
		return
	}
	res, err := h.svc.ToggleVote(r.Context(), currentUser(r), id)
	if err != nil {
		h.error(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

// SetStatus is admin-only (guarded in the router).
func (h *Handler) SetStatus(w http.ResponseWriter, r *http.Request) {
	id, err := idParam(r)
	if err != nil {
		h.error(w, r, err)
		return
	}
	var in struct {
		Status   service.Status `json:"status"`
		Response string         `json:"response"`
	}
	if err := decode(w, r, &in); err != nil {
		h.error(w, r, err)
		return
	}
	p, err := h.svc.SetStatus(r.Context(), currentUser(r), id, in.Status, in.Response)
	if err != nil {
		h.error(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, p)
}
