package httpapi

import (
	"errors"
	"net/http"
	"net/url"

	"wada-feedback/internal/service"
)

func (h *Handler) Me(w http.ResponseWriter, r *http.Request) {
	site, err := h.svc.GetPublicSite(r.Context(), currentUser(r))
	if err != nil {
		h.serverError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"user":     currentUser(r),
		"siteName": site.SiteName,
		"site":     site,
	})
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
	if in.Name != nil {
		nu, err := h.svc.UpdateName(r.Context(), u, *in.Name)
		if err != nil {
			h.error(w, r, err)
			return
		}
		u = nu
	}
	if in.Notify != nil {
		nu, err := h.svc.SetNotify(r.Context(), u, *in.Notify)
		if err != nil {
			h.error(w, r, err)
			return
		}
		u = nu
	}
	if in.Lang != nil {
		nu, err := h.svc.SetLang(r.Context(), u, *in.Lang)
		if err != nil {
			h.error(w, r, err)
			return
		}
		u = nu
	}
	site, err := h.svc.GetPublicSite(r.Context(), u)
	if err != nil {
		h.serverError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"user": u, "siteName": site.SiteName, "site": site})
}

// Unsubscribe is the POST behind the SPA confirmation page, so mail scanners
// that fetch links cannot opt anyone out.
func (h *Handler) Unsubscribe(w http.ResponseWriter, r *http.Request) {
	var in struct {
		User  int64  `json:"u"`
		Token string `json:"token"`
	}
	if err := decode(w, r, &in); err != nil {
		h.error(w, r, err)
		return
	}
	if err := h.svc.Unsubscribe(r.Context(), in.User, in.Token); err != nil {
		h.error(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (h *Handler) RequestLink(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Email    string `json:"email"`
		Redirect string `json:"redirect"`
		Lang     string `json:"lang"`
	}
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
	// Always the same answer: never reveal whether an account exists.
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// VerifyLink is called by the SPA with the token from the email fragment. The
// browser must also present the intent cookie set when the link was requested.
func (h *Handler) VerifyLink(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Token    string `json:"token"`
		Redirect string `json:"redirect"`
	}
	if err := decode(w, r, &in); err != nil {
		h.error(w, r, err)
		return
	}
	c, err := r.Cookie(loginIntentCookie)
	if err != nil {
		h.error(w, r, service.ErrInvalidLink)
		return
	}
	token, user, isNew, err := h.svc.VerifyLink(r.Context(), in.Token, c.Value)
	if err != nil {
		var se *service.Error
		if !errors.As(err, &se) {
			h.log.Error("verify link", "err", err)
		}
		h.error(w, r, err)
		return
	}
	h.finishSignIn(w, token, user, isNew, in.Redirect)
}

// VerifyCode signs in with the 6-digit code from the email, in the browser
// that requested it (the same intent cookie the link needs).
func (h *Handler) VerifyCode(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Email    string `json:"email"`
		Code     string `json:"code"`
		Redirect string `json:"redirect"`
	}
	if err := decode(w, r, &in); err != nil {
		h.error(w, r, err)
		return
	}
	c, err := r.Cookie(loginIntentCookie)
	if err != nil {
		h.error(w, r, service.ErrInvalidCode)
		return
	}
	token, user, isNew, err := h.svc.VerifyCode(r.Context(), in.Email, in.Code, c.Value)
	if err != nil {
		var se *service.Error
		if !errors.As(err, &se) {
			h.log.Error("verify code", "err", err)
		}
		h.error(w, r, err)
		return
	}
	h.finishSignIn(w, token, user, isNew, in.Redirect)
}

func (h *Handler) finishSignIn(w http.ResponseWriter, token string, user *service.User, isNew bool, rawRedirect string) {
	h.setSessionCookie(w, token)
	h.clearLoginIntentCookie(w)
	redirect := service.SafeRedirect(rawRedirect)
	if isNew || user.Name == "" {
		// Ask for an optional display name once.
		redirect = "/welcome?redirect=" + url.QueryEscape(redirect)
	}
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
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// LogoutAll revokes every session for the signed-in user.
func (h *Handler) LogoutAll(w http.ResponseWriter, r *http.Request) {
	if err := h.svc.LogoutAll(r.Context(), currentUser(r)); err != nil {
		h.error(w, r, err)
		return
	}
	h.clearSessionCookie(w)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// CreateEmbedToken mints the short-lived bearer token the widget iframe uses.
// It runs in a top-level popup, where the normal session cookie still works.
func (h *Handler) CreateEmbedToken(w http.ResponseWriter, r *http.Request) {
	token, expiresAt, err := h.svc.CreateEmbedSession(r.Context(), currentUser(r))
	if err != nil {
		h.error(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"token": token, "expiresAt": expiresAt.Unix()})
}
