package httpapi

import (
	"errors"
	"net/http"
	"net/url"

	"wada-feedback/internal/service"
)

func (h *Handler) Me(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"user": currentUser(r), "siteName": h.svc.SiteName()})
}

func (h *Handler) UpdateMe(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Name string `json:"name"`
	}
	if err := decode(w, r, &in); err != nil {
		h.error(w, r, err)
		return
	}
	u, err := h.svc.UpdateName(r.Context(), currentUser(r), in.Name)
	if err != nil {
		h.error(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"user": u, "siteName": h.svc.SiteName()})
}

func (h *Handler) RequestLink(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Email    string `json:"email"`
		Redirect string `json:"redirect"`
	}
	if err := decode(w, r, &in); err != nil {
		h.error(w, r, err)
		return
	}
	if err := h.svc.RequestLink(r.Context(), in.Email, in.Redirect); err != nil {
		h.error(w, r, err)
		return
	}
	// Always the same answer: never reveal whether an account exists.
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// VerifyLink is opened from the email, so it answers with redirects, not JSON.
func (h *Handler) VerifyLink(w http.ResponseWriter, r *http.Request) {
	redirect := service.SafeRedirect(r.URL.Query().Get("redirect"))
	token, user, isNew, err := h.svc.VerifyLink(r.Context(), r.URL.Query().Get("token"))
	if err != nil {
		var se *service.Error
		if !errors.As(err, &se) {
			h.log.Error("verify link", "err", err)
		}
		http.Redirect(w, r, "/signin?error=invalid_link", http.StatusSeeOther)
		return
	}
	h.setSessionCookie(w, token)
	if isNew || user.Name == "" {
		// Ask for an optional display name once.
		http.Redirect(w, r, "/welcome?redirect="+url.QueryEscape(redirect), http.StatusSeeOther)
		return
	}
	http.Redirect(w, r, redirect, http.StatusSeeOther)
}

func (h *Handler) Logout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(sessionCookie); err == nil {
		if err := h.svc.Logout(r.Context(), c.Value); err != nil {
			h.serverError(w, r, err)
			return
		}
	}
	h.clearSessionCookie(w)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}
