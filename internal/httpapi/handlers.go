package httpapi

import (
	"bytes"
	"encoding/json"
	"encoding/xml"
	"errors"
	"io"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"

	"wada-feedback/internal/service"
)

const maxImportBodyBytes = 40 << 20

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

func parseBefore(r *http.Request) (int64, bool) {
	raw := r.URL.Query().Get("before")
	if raw == "" {
		return 0, true
	}
	v, err := strconv.ParseInt(raw, 10, 64)
	return v, err == nil && v > 0
}

func (h *Handler) Me(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	site, err := h.svc.GetPublicSite(r.Context(), u)
	h.send(w, r, http.StatusOK, map[string]any{"user": u, "siteName": site.SiteName, "site": site}, err)
}

func (h *Handler) UpdateMe(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Name   *string `json:"name"`
		Notify *bool   `json:"notify"`
		Lang   *string `json:"lang"`
	}
	if err := decode(w, r, &in); err != nil {
		h.error(w, r, err)
		return
	}
	u := currentUser(r)
	var err error
	if in.Name != nil {
		u, err = h.svc.UpdateName(r.Context(), u, *in.Name)
	}
	if err == nil && in.Notify != nil {
		u, err = h.svc.SetNotify(r.Context(), u, *in.Notify)
	}
	if err == nil && in.Lang != nil {
		u, err = h.svc.SetLang(r.Context(), u, *in.Lang)
	}
	if err != nil {
		h.error(w, r, err)
		return
	}
	site, err := h.svc.GetPublicSite(r.Context(), u)
	h.send(w, r, http.StatusOK, map[string]any{"user": u, "siteName": site.SiteName, "site": site}, err)
}

func (h *Handler) Unsubscribe(w http.ResponseWriter, r *http.Request) {
	type req struct {
		User  int64  `json:"u"`
		Token string `json:"token"`
	}
	decodeAndSend(h, w, r, http.StatusOK, func(in req) (any, error) {
		return map[string]bool{"ok": true}, h.svc.Unsubscribe(r.Context(), in.User, in.Token)
	})
}

func (h *Handler) RequestLink(w http.ResponseWriter, r *http.Request) {
	var in struct{ Email, Redirect, Lang string }
	if err := decode(w, r, &in); err != nil {
		h.error(w, r, err)
		return
	}
	intent, err := h.svc.RequestLink(r.Context(), in.Email, in.Redirect, in.Lang)
	if err != nil {
		h.error(w, r, err)
		return
	}
	if intent != "" {
		h.setLoginIntentCookie(w, intent)
	}
	h.sendOK(w, r, nil)
}

func (h *Handler) VerifyLink(w http.ResponseWriter, r *http.Request) {
	var in struct{ Token, Redirect string }
	if err := decode(w, r, &in); err != nil {
		h.error(w, r, err)
		return
	}
	c, err := r.Cookie(loginIntentCookie)
	if err != nil {
		h.error(w, r, service.ErrInvalidLink)
		return
	}
	token, _, _, err := h.svc.VerifyLink(r.Context(), in.Token, c.Value)
	h.finishOrErr(w, r, token, in.Redirect, "verify link", err)
}

func (h *Handler) VerifyCode(w http.ResponseWriter, r *http.Request) {
	var in struct{ Email, Code, Redirect string }
	if err := decode(w, r, &in); err != nil {
		h.error(w, r, err)
		return
	}
	c, err := r.Cookie(loginIntentCookie)
	if err != nil {
		h.error(w, r, service.ErrInvalidCode)
		return
	}
	token, _, _, err := h.svc.VerifyCode(r.Context(), in.Email, in.Code, c.Value)
	h.finishOrErr(w, r, token, in.Redirect, "verify code", err)
}

func (h *Handler) finishOrErr(w http.ResponseWriter, r *http.Request, token string, rawRedirect, label string, err error) {
	if err != nil {
		h.logNonServiceErr(label, err)
		h.error(w, r, err)
		return
	}
	h.setSessionCookie(w, token)
	h.clearLoginIntentCookie(w)
	redirect := service.SafeRedirect(rawRedirect)
	writeJSON(w, http.StatusOK, map[string]string{"redirect": redirect})
}

func (h *Handler) Logout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(h.sessionCookieName()); err == nil {
		if err := h.svc.Logout(r.Context(), c.Value); err != nil {
			h.serverError(w, r, err)
			return
		}
	}
	h.clearSessionCookie(w)
	h.clearLoginIntentCookie(w)
	h.sendOK(w, r, nil)
}

func (h *Handler) LogoutAll(w http.ResponseWriter, r *http.Request) {
	if err := h.svc.LogoutAll(r.Context(), currentUser(r)); err != nil {
		h.error(w, r, err)
		return
	}
	h.clearSessionCookie(w)
	h.sendOK(w, r, nil)
}

func (h *Handler) CreateEmbedToken(w http.ResponseWriter, r *http.Request) {
	tok, exp, err := h.svc.CreateEmbedSession(r.Context(), currentUser(r))
	h.send(w, r, http.StatusOK, map[string]any{"token": tok, "expiresAt": exp.Unix()}, err)
}

func (h *Handler) ListPosts(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	in := service.ListInput{
		Sort: q.Get("sort"), Status: q.Get("status"), StatusKind: q.Get("statusKind"),
		Category: q.Get("category"), Query: q.Get("q"), Cursor: q.Get("cursor"), Mine: q.Get("mine") == "1",
	}
	key := "posts?" + r.URL.RawQuery
	if in.Sort == "trending" {
		key += "@" + strconv.FormatInt(h.svc.Now().Unix(), 10)
	}
	h.serveCachedJSON(w, r, key, func() (any, error) { return h.svc.ListPosts(r.Context(), currentUser(r), in) })
}

func (h *Handler) SimilarPosts(w http.ResponseWriter, r *http.Request) {
	posts, err := h.svc.SimilarPosts(r.Context(), currentUser(r), r.URL.Query().Get("q"))
	h.send(w, r, http.StatusOK, map[string]any{"posts": posts}, err)
}

func (h *Handler) GetPost(w http.ResponseWriter, r *http.Request) {
	h.withID(w, r, func(id int64) (any, error) { return h.svc.GetPost(r.Context(), currentUser(r), id) })
}

type postInput struct {
	Title           string     `json:"title"`
	Body            string     `json:"body"`
	CategoryID      optionalID `json:"categoryId"`
	AttachmentIDs   *[]int64   `json:"attachmentIds"`
	OnBehalfOfEmail string     `json:"onBehalfOfEmail"`
	OnBehalfOfName  string     `json:"onBehalfOfName"`
	SubmissionID    string     `json:"submissionId"`
}

func (h *Handler) CreatePost(w http.ResponseWriter, r *http.Request) {
	decodeAndSend(h, w, r, http.StatusCreated, func(in postInput) (any, error) {
		var attIDs []int64
		if in.AttachmentIDs != nil {
			attIDs = *in.AttachmentIDs
		}
		return h.svc.CreatePost(r.Context(), currentUser(r), service.CreatePostInput{
			Title: in.Title, Body: in.Body, CategoryID: in.CategoryID.Value,
			AttachmentIDs: attIDs, OnBehalfOfEmail: in.OnBehalfOfEmail, OnBehalfOfName: in.OnBehalfOfName,
			SubmissionID: in.SubmissionID,
		})
	})
}

func (h *Handler) UpdatePost(w http.ResponseWriter, r *http.Request) {
	decodeIDAndSend(h, w, r, http.StatusOK, func(id int64, in postInput) (any, error) {
		return h.svc.UpdatePost(r.Context(), currentUser(r), id, service.UpdatePostInput{
			Title: in.Title, Body: in.Body, CategoryID: in.CategoryID.Value,
			CategorySet: in.CategoryID.Set, AttachmentIDs: in.AttachmentIDs,
		})
	})
}

func (h *Handler) DeletePost(w http.ResponseWriter, r *http.Request) {
	h.deleteID(w, r, func(id int64) error { return h.svc.DeletePost(r.Context(), currentUser(r), id) })
}
func (h *Handler) Roadmap(w http.ResponseWriter, r *http.Request) {
	h.serveCachedJSON(w, r, "roadmap", func() (any, error) { return h.svc.Roadmap(r.Context(), currentUser(r)) })
}
func (h *Handler) Changelog(w http.ResponseWriter, r *http.Request) {
	h.serveCachedJSON(w, r, "changelog", func() (any, error) { return h.svc.Changelog(r.Context()) })
}
func (h *Handler) SetChangelog(w http.ResponseWriter, r *http.Request) {
	decodeIDAndSend(h, w, r, http.StatusOK, func(id int64, in struct{ Published bool }) (any, error) {
		return h.svc.SetChangelogPublished(r.Context(), currentUser(r), id, in.Published)
	})
}
func (h *Handler) PostEvents(w http.ResponseWriter, r *http.Request) {
	h.withID(w, r, func(id int64) (any, error) { return h.svc.PostEvents(r.Context(), currentUser(r), id) })
}
func (h *Handler) UserActivity(w http.ResponseWriter, r *http.Request) {
	res, err := h.svc.UserActivity(r.Context(), currentUser(r))
	h.send(w, r, http.StatusOK, res, err)
}
func (h *Handler) ToggleVote(w http.ResponseWriter, r *http.Request) {
	h.withID(w, r, func(id int64) (any, error) { return h.svc.ToggleVote(r.Context(), currentUser(r), id) })
}

func (h *Handler) SetStatus(w http.ResponseWriter, r *http.Request) {
	type req struct {
		Status            service.Status `json:"status"`
		Response          string         `json:"response"`
		CategoryID        optionalID     `json:"categoryId"`
		PublishChangelog  *bool          `json:"publishChangelog"`
		ExpectedUpdatedAt int64          `json:"expectedUpdatedAt"`
	}
	decodeIDAndSend(h, w, r, http.StatusOK, func(id int64, in req) (any, error) {
		p, rep, err := h.svc.UpdateStatus(r.Context(), currentUser(r), id, service.StatusUpdate{
			Status: in.Status, Response: in.Response, CategoryID: in.CategoryID.Value,
			CategorySet: in.CategoryID.Set, PublishChangelog: in.PublishChangelog, ExpectedUpdatedAt: in.ExpectedUpdatedAt,
		})
		if err != nil {
			return nil, err
		}
		return struct {
			*service.Post
			Notified           int  `json:"notified"`
			Failed             int  `json:"failed"`
			ChangelogPublished bool `json:"changelogPublished"`
		}{p, rep.Notified, rep.Failed, rep.ChangelogPublished}, nil
	})
}

func (h *Handler) MergePost(w http.ResponseWriter, r *http.Request) {
	decodeIDAndSend(h, w, r, http.StatusOK, func(id int64, in struct{ TargetID int64 }) (any, error) {
		return h.svc.MergePost(r.Context(), currentUser(r), id, in.TargetID)
	})
}

func (h *Handler) ListComments(w http.ResponseWriter, r *http.Request) {
	before, ok := parseBefore(r)
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid_cursor", "Invalid page cursor.")
		return
	}
	h.withID(w, r, func(id int64) (any, error) { return h.svc.ListComments(r.Context(), id, before) })
}

func (h *Handler) CreateComment(w http.ResponseWriter, r *http.Request) {
	type req struct {
		Body          string  `json:"body"`
		AttachmentIDs []int64 `json:"attachmentIds"`
	}
	decodeIDAndSend(h, w, r, http.StatusCreated, func(id int64, in req) (any, error) {
		return h.svc.CreateComment(r.Context(), currentUser(r), id, in.Body, in.AttachmentIDs)
	})
}

func (h *Handler) EditComment(w http.ResponseWriter, r *http.Request) {
	decodeIDAndSend(h, w, r, http.StatusOK, func(id int64, in struct{ Body string }) (any, error) {
		return h.svc.EditComment(r.Context(), currentUser(r), id, in.Body)
	})
}

func (h *Handler) DeleteComment(w http.ResponseWriter, r *http.Request) {
	h.deleteID(w, r, func(id int64) error { return h.svc.DeleteComment(r.Context(), currentUser(r), id) })
}
func (h *Handler) ToggleFollow(w http.ResponseWriter, r *http.Request) {
	h.withID(w, r, func(id int64) (any, error) { return h.svc.ToggleFollow(r.Context(), currentUser(r), id) })
}

func (h *Handler) Notifications(w http.ResponseWriter, r *http.Request) {
	before, ok := parseBefore(r)
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid_cursor", "Invalid page cursor.")
		return
	}
	res, err := h.svc.Notifications(r.Context(), currentUser(r), before)
	h.send(w, r, http.StatusOK, res, err)
}

func (h *Handler) MarkNotificationsRead(w http.ResponseWriter, r *http.Request) {
	h.send(w, r, http.StatusOK, map[string]int64{"unread": 0}, h.svc.MarkNotificationsRead(r.Context(), currentUser(r)))
}

func readUploadedFile(w http.ResponseWriter, r *http.Request, maxBytes int64, tooLargeMsg string) ([]byte, string, bool) {
	r.Body = http.MaxBytesReader(w, r.Body, maxBytes+(64<<10))
	if err := r.ParseMultipartForm(maxBytes); err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			writeError(w, http.StatusBadRequest, "file_too_large", tooLargeMsg)
		} else {
			writeError(w, http.StatusBadRequest, "invalid_image", "Please choose an image file to upload.")
		}
		return nil, "", false
	}
	if r.MultipartForm != nil {
		defer r.MultipartForm.RemoveAll()
	}
	f, hdr, err := r.FormFile("file")
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_image", "Please choose an image file to upload.")
		return nil, "", false
	}
	defer f.Close()
	raw, err := io.ReadAll(io.LimitReader(f, maxBytes+1))
	if err != nil {
		return nil, "", false
	}
	return raw, hdr.Filename, true
}

func (h *Handler) UploadAttachment(w http.ResponseWriter, r *http.Request) {
	if raw, name, ok := readUploadedFile(w, r, service.MaxUploadBytes, "Images must be under 5 MB."); ok {
		res, err := h.svc.UploadAttachment(r.Context(), currentUser(r), name, raw)
		h.send(w, r, http.StatusCreated, res, err)
	}
}

func (h *Handler) GetAttachment(w http.ResponseWriter, r *http.Request) {
	id, err := idParam(r)
	if err != nil {
		h.error(w, r, err)
		return
	}
	att, path, err := h.svc.OpenAttachment(r.Context(), currentUser(r), id)
	if err != nil {
		h.error(w, r, err)
		return
	}
	w.Header().Set("Content-Type", att.Mime)
	w.Header().Set("Content-Disposition", "inline")
	w.Header()["X-Content-Type-Options"] = hdrNoSniff
	if h.svc.IsPrivateBoard(r.Context()) {
		w.Header().Set("Cache-Control", "private, no-store")
	} else {
		w.Header().Set("Cache-Control", "private, max-age=86400")
	}
	http.ServeFile(w, r, path)
}

func (h *Handler) DeleteAttachment(w http.ResponseWriter, r *http.Request) {
	h.deleteID(w, r, func(id int64) error { return h.svc.DeleteAttachment(r.Context(), currentUser(r), id) })
}

func (h *Handler) UploadLogo(w http.ResponseWriter, r *http.Request) {
	if raw, _, ok := readUploadedFile(w, r, 2<<20, "Logos must be under 2 MB."); ok {
		st, err := h.svc.SetLogo(r.Context(), currentUser(r), raw)
		h.send(w, r, http.StatusOK, st, err)
	}
}

func (h *Handler) RemoveLogo(w http.ResponseWriter, r *http.Request) {
	st, err := h.svc.RemoveLogo(r.Context(), currentUser(r))
	h.send(w, r, http.StatusOK, st, err)
}

func (h *Handler) SiteLogo(w http.ResponseWriter, r *http.Request) {
	b := h.svc.Logo(r.Context())
	if b == nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "image/png")
	w.Header()["X-Content-Type-Options"] = hdrNoSniff
	w.Header().Set("Cache-Control", "public, max-age=86400")
	_, _ = w.Write(b)
}

func (h *Handler) ListCategories(w http.ResponseWriter, r *http.Request) {
	h.serveCachedJSON(w, r, "categories", func() (any, error) {
		cats, err := h.svc.ListCategories(r.Context())
		return map[string]any{"categories": cats}, err
	})
}

func (h *Handler) CreateCategory(w http.ResponseWriter, r *http.Request) {
	decodeAndSend(h, w, r, http.StatusCreated, func(in struct{ Name string }) (any, error) {
		return h.svc.CreateCategory(r.Context(), currentUser(r), in.Name)
	})
}

func (h *Handler) UpdateCategory(w http.ResponseWriter, r *http.Request) {
	type req struct {
		Name     string
		Position *int64
	}
	decodeIDAndSend(h, w, r, http.StatusOK, func(id int64, in req) (any, error) {
		return h.svc.UpdateCategory(r.Context(), currentUser(r), id, in.Name, in.Position)
	})
}

func (h *Handler) DeleteCategory(w http.ResponseWriter, r *http.Request) {
	h.deleteID(w, r, func(id int64) error { return h.svc.DeleteCategory(r.Context(), currentUser(r), id) })
}

func (h *Handler) ListStatuses(w http.ResponseWriter, r *http.Request) {
	h.serveCachedJSON(w, r, "statuses", func() (any, error) {
		statuses, err := h.svc.ListStatuses(r.Context())
		return map[string]any{"statuses": statuses}, err
	})
}

func (h *Handler) CreateStatus(w http.ResponseWriter, r *http.Request) {
	decodeAndSend(h, w, r, http.StatusCreated, func(in struct{ Name, Kind string }) (any, error) {
		return h.svc.CreateStatus(r.Context(), currentUser(r), in.Name, service.StatusKind(in.Kind))
	})
}

func (h *Handler) RenameStatus(w http.ResponseWriter, r *http.Request) {
	decodeAndSend(h, w, r, http.StatusOK, func(in struct{ Name string }) (any, error) {
		return h.svc.RenameStatus(r.Context(), currentUser(r), chi.URLParam(r, "slug"), in.Name)
	})
}

func (h *Handler) DeleteStatus(w http.ResponseWriter, r *http.Request) {
	var in struct{ MoveTo string }
	if err := decode(w, r, &in); err != nil {
		h.error(w, r, err)
		return
	}
	h.sendNoContent(w, r, h.svc.DeleteStatus(r.Context(), currentUser(r), chi.URLParam(r, "slug"), in.MoveTo))
}

func (h *Handler) Triage(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	if bucket := q.Get("bucket"); bucket != "" {
		page, err := h.svc.TriageOne(r.Context(), currentUser(r), bucket, q.Get("cursor"))
		h.send(w, r, http.StatusOK, page, err)
		return
	}
	page, err := h.svc.TriagePage(r.Context(), currentUser(r), service.TriageQuery{
		New: q.Get("new"), NeedsReply: q.Get("needsReply"), Stale: q.Get("stale"), Ready: q.Get("ready"),
	})
	h.send(w, r, http.StatusOK, page, err)
}

func (h *Handler) GetAdminSettings(w http.ResponseWriter, r *http.Request) {
	st, err := h.svc.GetAdminSettings(r.Context(), currentUser(r))
	h.send(w, r, http.StatusOK, st, err)
}
func (h *Handler) UpdateAdminSettings(w http.ResponseWriter, r *http.Request) {
	decodeAndSend(h, w, r, http.StatusOK, func(in service.UpdateSettingsInput) (any, error) {
		return h.svc.UpdateAdminSettings(r.Context(), currentUser(r), in)
	})
}
func (h *Handler) TestWebhook(w http.ResponseWriter, r *http.Request) {
	h.sendOK(w, r, h.svc.TestWebhook(r.Context(), currentUser(r)))
}
func (h *Handler) ListUsers(w http.ResponseWriter, r *http.Request) {
	users, err := h.svc.ListUsers(r.Context(), currentUser(r))
	h.send(w, r, http.StatusOK, map[string]any{"users": users}, err)
}
func (h *Handler) SetUserRole(w http.ResponseWriter, r *http.Request) {
	decodeIDAndSend(h, w, r, http.StatusOK, func(id int64, in struct{ IsAdmin bool }) (any, error) {
		return h.svc.SetUserRole(r.Context(), currentUser(r), id, in.IsAdmin)
	})
}

func (h *Handler) ExportCSV(w http.ResponseWriter, r *http.Request) {
	kind := r.URL.Query().Get("kind")
	if kind != "ideas" && kind != "comments" {
		writeError(w, http.StatusBadRequest, "invalid_export", "Export ideas or comments.")
		return
	}
	var buf bytes.Buffer
	if err := h.svc.ExportCSV(r.Context(), currentUser(r), kind, &buf); err != nil {
		h.error(w, r, err)
		return
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="`+kind+"-"+time.Now().UTC().Format("2006-01-02")+`.csv"`)
	w.Header()["Cache-Control"] = hdrNoStore
	_, _ = w.Write(buf.Bytes())
}

func (h *Handler) BulkSetStatus(w http.ResponseWriter, r *http.Request) {
	type req struct {
		IDs    []int64        `json:"ids"`
		Status service.Status `json:"status"`
	}
	decodeAndSend(h, w, r, http.StatusOK, func(in req) (any, error) {
		return h.svc.BulkSetStatus(r.Context(), currentUser(r), in.IDs, in.Status)
	})
}

func (h *Handler) Insights(w http.ResponseWriter, r *http.Request) {
	res, err := h.svc.Insights(r.Context(), currentUser(r))
	h.send(w, r, http.StatusOK, res, err)
}
func (h *Handler) Deliveries(w http.ResponseWriter, r *http.Request) {
	res, err := h.svc.Deliveries(r.Context(), currentUser(r))
	h.send(w, r, http.StatusOK, res, err)
}
func (h *Handler) RetryMail(w http.ResponseWriter, r *http.Request) {
	n, err := h.svc.RetryMail(r.Context(), currentUser(r))
	h.send(w, r, http.StatusOK, map[string]int64{"retried": n}, err)
}
func (h *Handler) SendDigestPreview(w http.ResponseWriter, r *http.Request) {
	h.sendOK(w, r, h.svc.SendDigestPreview(r.Context(), currentUser(r)))
}
func (h *Handler) ListAPITokens(w http.ResponseWriter, r *http.Request) {
	tokens, err := h.svc.ListAPITokens(r.Context(), currentUser(r))
	h.send(w, r, http.StatusOK, map[string]any{"tokens": tokens}, err)
}
func (h *Handler) CreateAPIToken(w http.ResponseWriter, r *http.Request) {
	decodeAndSend(h, w, r, http.StatusCreated, func(in struct{ Name, Scope string }) (any, error) {
		return h.svc.CreateAPIToken(r.Context(), currentUser(r), in.Name, in.Scope)
	})
}
func (h *Handler) RevokeAPIToken(w http.ResponseWriter, r *http.Request) {
	h.deleteID(w, r, func(id int64) error { return h.svc.RevokeAPIToken(r.Context(), currentUser(r), id) })
}

func (h *Handler) handleImport(w http.ResponseWriter, r *http.Request, run func(service.ImportInput) (*service.ImportReport, error)) {
	var in service.ImportInput
	if err := decodeLimit(w, r, &in, maxImportBodyBytes); err != nil {
		h.error(w, r, err)
		return
	}
	rep, err := run(in)
	h.send(w, r, http.StatusOK, rep, err)
}

func (h *Handler) PreviewImport(w http.ResponseWriter, r *http.Request) {
	h.handleImport(w, r, func(in service.ImportInput) (*service.ImportReport, error) {
		return h.svc.PreviewImport(r.Context(), currentUser(r), in)
	})
}

func (h *Handler) RunImport(w http.ResponseWriter, r *http.Request) {
	h.handleImport(w, r, func(in service.ImportInput) (*service.ImportReport, error) {
		return h.svc.Import(r.Context(), currentUser(r), in)
	})
}

func (h *Handler) RobotsTxt(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Cache-Control", "public, max-age=3600")
	_, _ = w.Write([]byte(h.svc.RobotsTxt(r.Context())))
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
	type sitemapURL struct {
		Loc     string `xml:"loc"`
		LastMod string `xml:"lastmod,omitempty"`
	}
	doc := struct {
		XMLName xml.Name     `xml:"urlset"`
		NS      string       `xml:"xmlns,attr"`
		URLs    []sitemapURL `xml:"url"`
	}{NS: "http://www.sitemaps.org/schemas/sitemap/0.9", URLs: make([]sitemapURL, len(entries))}
	for i, e := range entries {
		doc.URLs[i] = sitemapURL{Loc: e.Loc, LastMod: e.LastMod}
	}
	w.Header().Set("Content-Type", "application/xml; charset=utf-8")
	w.Header().Set("Cache-Control", "public, max-age=3600")
	_, _ = w.Write([]byte(xml.Header))
	enc := xml.NewEncoder(w)
	enc.Indent("", "  ")
	_ = enc.Encode(doc)
}

const widgetScript = `(function(){var s=document.currentScript;if(!s)return;var origin='';try{origin=new URL(s.src).origin}catch(e){return}
var l=s.getAttribute('data-label')||'Feedback',p=s.getAttribute('data-position')==='left'?'left':'right',a=s.getAttribute('data-accent')||'#4f46e5';
if(!/^#[0-9a-fA-F]{3,8}$/.test(a))a='#4f46e5';
function lum(c){c=c.replace('#','');if(c.length===3||c.length===4)c=c.slice(0,3).split('').map(function(x){return x+x}).join('');c=c.slice(0,6);function f(v){v=parseInt(v,16)/255;return v<=0.03928?v/12.92:Math.pow((v+0.055)/1.055,2.4)}return 0.2126*f(c.slice(0,2))+0.7152*f(c.slice(2,4))+0.0722*f(c.slice(4,6))}
var tc=lum(a)<0.179?'#fff':'#111315';
var b=document.createElement('button');b.type='button';b.textContent=l;b.setAttribute('aria-label',l);
b.style.cssText='position:fixed;bottom:20px;'+p+':20px;z-index:2147483000;padding:10px 16px;border:none;border-radius:999px;background:'+a+';color:'+tc+';font:600 14px/1.2 system-ui,-apple-system,sans-serif;cursor:pointer;box-shadow:0 4px 14px rgba(15,23,42,0.22);';
var ov=null,om=null,tk=null;
function cl(){if(!ov)return;ov.remove();ov=null;document.removeEventListener('keydown',ok);if(tk){document.removeEventListener('keydown',tk);tk=null}if(om){window.removeEventListener('message',om);om=null}b.focus()}
function ok(e){if(e.key==='Escape')cl()}
b.addEventListener('click',function(){if(ov)return;
ov=document.createElement('div');ov.setAttribute('role','dialog');ov.setAttribute('aria-modal','true');ov.setAttribute('aria-label',l);
ov.style.cssText='position:fixed;inset:0;z-index:2147483001;background:rgba(15,23,42,0.5);display:flex;align-items:center;justify-content:center;padding:16px;';
var bx=document.createElement('div');bx.style.cssText='position:relative;width:100%;max-width:460px;height:min(640px,88vh);background:#fff;border-radius:12px;overflow:hidden;box-shadow:0 16px 40px rgba(0,0,0,0.25);';
var cb=document.createElement('button');cb.type='button';cb.textContent='×';cb.setAttribute('aria-label','Close');
cb.style.cssText='position:absolute;top:8px;right:8px;z-index:2;width:44px;height:44px;border:1px solid rgba(15,23,42,0.12);border-radius:999px;background:#fff;color:#111315;font:500 20px/1 system-ui,sans-serif;cursor:pointer;';
cb.addEventListener('click',cl);
var frame=document.createElement('iframe');frame.src=origin+'/embed';frame.title=l;frame.style.cssText='width:100%;height:100%;border:0;display:block;';
bx.appendChild(cb);bx.appendChild(frame);ov.appendChild(bx);
ov.addEventListener('click',function(e){if(e.target===ov)cl()});
om=function(e){if(e.origin !== origin || e.source !== frame.contentWindow)return;var d=e.data;if(!d)return;if(d.type==='wada-feedback:close'){cl();return}if(d.type!=='wada-feedback:height'||typeof d.height!=='number')return;var h=Math.max(320,Math.min(Math.round(d.height),window.innerHeight-32));bx.style.height=h+'px';frame.style.height=h+'px'};
tk=function(e){if(e.key!=='Tab')return;var els=[cb,frame],i=els.indexOf(document.activeElement);if(i<0){e.preventDefault();cb.focus();return}if(e.shiftKey){e.preventDefault();els[(i+els.length-1)%els.length].focus()}else if(i===els.length-1){e.preventDefault();els[0].focus()}};
window.addEventListener('message',om);document.addEventListener('keydown',ok);document.addEventListener('keydown',tk);document.body.appendChild(ov);cb.focus()});
if(document.body)document.body.appendChild(b);else document.addEventListener('DOMContentLoaded',function(){document.body.appendChild(b)})})();`

func (h *Handler) WidgetJS(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/javascript; charset=utf-8")
	w.Header().Set("Cross-Origin-Resource-Policy", "cross-origin")
	w.Header().Set("Cache-Control", "public, max-age=300")
	_, _ = w.Write([]byte(widgetScript))
}
