package httpapi

import (
	"bytes"
	"encoding/json"
	"net/http"

	"wada-feedback/internal/service"
)

type optionalID struct {
	Set   bool
	Value *int64
}

func (o *optionalID) UnmarshalJSON(data []byte) error {
	o.Set = true
	if bytes.Equal(bytes.TrimSpace(data), []byte("null")) {
		o.Value = nil
		return nil
	}
	var v int64
	if err := json.Unmarshal(data, &v); err != nil {
		return err
	}
	o.Value = &v
	return nil
}

func (h *Handler) ListPosts(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	page, err := h.svc.ListPosts(r.Context(), currentUser(r), service.ListInput{
		Sort: q.Get("sort"), Status: q.Get("status"), StatusKind: q.Get("statusKind"),
		Category: q.Get("category"), Query: q.Get("q"), Cursor: q.Get("cursor"),
		Mine: q.Get("mine") == "1",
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
	Title           string     `json:"title"`
	Body            string     `json:"body"`
	CategoryID      optionalID `json:"categoryId"`
	AttachmentIDs   *[]int64   `json:"attachmentIds"`
	OnBehalfOfEmail string     `json:"onBehalfOfEmail"`
	OnBehalfOfName  string     `json:"onBehalfOfName"`
}

func (h *Handler) CreatePost(w http.ResponseWriter, r *http.Request) {
	var in postInput
	if err := decode(w, r, &in); err != nil {
		h.error(w, r, err)
		return
	}
	var attIDs []int64
	if in.AttachmentIDs != nil {
		attIDs = *in.AttachmentIDs
	}
	p, err := h.svc.CreatePost(r.Context(), currentUser(r), service.CreatePostInput{
		Title:           in.Title,
		Body:            in.Body,
		CategoryID:      in.CategoryID.Value,
		AttachmentIDs:   attIDs,
		OnBehalfOfEmail: in.OnBehalfOfEmail,
		OnBehalfOfName:  in.OnBehalfOfName,
	})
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
	p, err := h.svc.UpdatePost(r.Context(), currentUser(r), id, service.UpdatePostInput{
		Title:         in.Title,
		Body:          in.Body,
		CategoryID:    in.CategoryID.Value,
		CategorySet:   in.CategoryID.Set,
		AttachmentIDs: in.AttachmentIDs,
	})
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

func (h *Handler) Changelog(w http.ResponseWriter, r *http.Request) {
	page, err := h.svc.Changelog(r.Context())
	if err != nil {
		h.error(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, page)
}

// SetChangelog is admin-only (guarded in the router).
func (h *Handler) SetChangelog(w http.ResponseWriter, r *http.Request) {
	id, err := idParam(r)
	if err != nil {
		h.error(w, r, err)
		return
	}
	var in struct {
		Published bool `json:"published"`
	}
	if err := decode(w, r, &in); err != nil {
		h.error(w, r, err)
		return
	}
	p, err := h.svc.SetChangelogPublished(r.Context(), currentUser(r), id, in.Published)
	if err != nil {
		h.error(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, p)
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
		Status            service.Status `json:"status"`
		Response          string         `json:"response"`
		CategoryID        optionalID     `json:"categoryId"`
		PublishChangelog  *bool          `json:"publishChangelog"`
		ExpectedUpdatedAt int64          `json:"expectedUpdatedAt"`
	}
	if err := decode(w, r, &in); err != nil {
		h.error(w, r, err)
		return
	}
	p, report, err := h.svc.UpdateStatus(r.Context(), currentUser(r), id, service.StatusUpdate{
		Status:            in.Status,
		Response:          in.Response,
		CategoryID:        in.CategoryID.Value,
		CategorySet:       in.CategoryID.Set,
		PublishChangelog:  in.PublishChangelog,
		ExpectedUpdatedAt: in.ExpectedUpdatedAt,
	})
	if err != nil {
		h.error(w, r, err)
		return
	}
	// Flattened onto the post so existing readers of the post fields keep
	// working; the notification and changelog results are additive.
	writeJSON(w, http.StatusOK, struct {
		*service.Post
		Notified           int  `json:"notified"`
		Failed             int  `json:"failed"`
		ChangelogPublished bool `json:"changelogPublished"`
	}{Post: p, Notified: report.Notified, Failed: report.Failed, ChangelogPublished: report.ChangelogPublished})
}

func (h *Handler) MergePost(w http.ResponseWriter, r *http.Request) {
	id, err := idParam(r)
	if err != nil {
		h.error(w, r, err)
		return
	}
	var in struct {
		TargetID int64 `json:"targetId"`
	}
	if err := decode(w, r, &in); err != nil {
		h.error(w, r, err)
		return
	}
	p, err := h.svc.MergePost(r.Context(), currentUser(r), id, in.TargetID)
	if err != nil {
		h.error(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, p)
}
