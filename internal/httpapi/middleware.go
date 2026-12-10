package httpapi

import (
	"context"
	"fmt"
	"log/slog"
	"mime"
	"net"
	"net/http"
	"path"
	"strings"
	"time"

	"github.com/go-chi/chi/v5/middleware"

	"wada-feedback/internal/service"
)

const (
	sessionCookie       = "session"
	secureSessionCookie = "__Host-session"
	loginIntentCookie   = "login_intent"
)

var (
	hdrNoStore    = []string{"no-store"}
	hdrNoSniff    = []string{"nosniff"}
	hdrReferrer   = []string{"strict-origin-when-cross-origin"}
	hdrHSTS       = []string{"max-age=31536000; includeSubDomains"}
	hdrFrameDeny  = []string{"DENY"}
	hdrCSPDefault = []string{"default-src 'self'; img-src 'self' data: blob:; object-src 'none'; base-uri 'self'; form-action 'self'; frame-ancestors 'none'"}
)

func (h *Handler) sessionCookieName() string {
	if h.secureCookie {
		return secureSessionCookie
	}
	return sessionCookie
}

type ctxKey struct{}

func bearerToken(r *http.Request) string {
	const prefix = "bearer "
	h := r.Header.Get("Authorization")
	if len(h) <= len(prefix) || !strings.EqualFold(h[:len(prefix)], prefix) {
		return ""
	}
	return strings.TrimSpace(h[len(prefix):])
}

func currentUser(r *http.Request) *service.User { u, _ := r.Context().Value(ctxKey{}).(*service.User); return u }
func withUser(r *http.Request, u *service.User) *http.Request {
	return r.WithContext(context.WithValue(r.Context(), ctxKey{}, u))
}

func (h *Handler) LoadSession(next http.Handler) http.Handler {
	cookieName := h.sessionCookieName()
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if len(r.Header["Authorization"]) > 0 {
			if token := bearerToken(r); service.IsAPIToken(token) {
				if strings.HasPrefix(r.URL.Path, "/api/auth/") {
					h.error(w, r, service.ErrForbidden)
					return
				}
				u, err := h.svc.APITokenUser(r.Context(), token, r.Method)
				if err != nil {
					h.error(w, r, err)
					return
				}
				next.ServeHTTP(w, withUser(r, u))
				return
			} else if token != "" {
				u, err := h.svc.EmbedSessionUser(r.Context(), token)
				if err != nil {
					h.serverError(w, r, err)
					return
				}
				if u != nil {
					r = withUser(r, u)
				}
				next.ServeHTTP(w, r)
				return
			}
		}
		if len(r.Header["Cookie"]) == 0 {
			next.ServeHTTP(w, r)
			return
		}
		c, err := r.Cookie(cookieName)
		if err != nil || c.Value == "" {
			next.ServeHTTP(w, r)
			return
		}
		u, refreshed, err := h.svc.SessionUser(r.Context(), c.Value)
		if err != nil {
			h.serverError(w, r, err)
			return
		}
		if u == nil {
			h.clearSessionCookie(w)
		} else {
			if refreshed {
				h.setSessionCookie(w, c.Value)
			}
			r = withUser(r, u)
		}
		next.ServeHTTP(w, r)
	})
}

func trustedRealIP(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if ip := forwardedClientIP(r); ip != "" {
			r.RemoteAddr = ip
		}
		next.ServeHTTP(w, r)
	})
}

func forwardedClientIP(r *http.Request) string {
	if xff := strings.Join(r.Header.Values("X-Forwarded-For"), ","); xff != "" {
		ip := strings.TrimSpace(xff[strings.LastIndexByte(xff, ',')+1:])
		if net.ParseIP(ip) != nil {
			return ip
		}
		return ""
	}
	if ip := strings.TrimSpace(r.Header.Get("X-Real-IP")); net.ParseIP(ip) != nil {
		return ip
	}
	return ""
}

func (h *Handler) RequireReadAccess(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if currentUser(r) == nil && h.svc.IsPrivateBoard(r.Context()) {
			h.error(w, r, service.ErrUnauthorized)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (h *Handler) RequireMember(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if currentUser(r) == nil {
			h.error(w, r, service.ErrUnauthorized)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (h *Handler) RequireAdmin(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		u := currentUser(r)
		if u == nil {
			h.error(w, r, service.ErrUnauthorized)
			return
		}
		if !u.IsAdmin {
			h.error(w, r, service.ErrForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// RequireSession keeps API tokens out of admin endpoints that expose PII,
// secrets, or full exports; a leaked read token should not enumerate users.
func (h *Handler) RequireSession(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if u := currentUser(r); u != nil && u.TokenScope != "" {
			h.error(w, r, service.ErrSessionRequired)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (h *Handler) setCookie(w http.ResponseWriter, name, value string, maxAge int) {
	http.SetCookie(w, &http.Cookie{Name: name, Value: value, Path: "/", MaxAge: maxAge, HttpOnly: true, Secure: h.secureCookie, SameSite: http.SameSiteLaxMode})
}
func (h *Handler) setSessionCookie(w http.ResponseWriter, token string)    { h.setCookie(w, h.sessionCookieName(), token, int(service.SessionTTL/time.Second)) }
func (h *Handler) clearSessionCookie(w http.ResponseWriter)               { h.setCookie(w, h.sessionCookieName(), "", -1) }
func (h *Handler) setLoginIntentCookie(w http.ResponseWriter, i string)   { h.setCookie(w, loginIntentCookie, i, int(service.LoginTokenTTL/time.Second)) }
func (h *Handler) clearLoginIntentCookie(w http.ResponseWriter)           { h.setCookie(w, loginIntentCookie, "", -1) }

func requireJSON(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet, http.MethodHead, http.MethodOptions:
		default:
			mt, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
			if mt != "application/json" {
				writeError(w, http.StatusUnsupportedMediaType, "unsupported_media_type", "Requests must use Content-Type: application/json.")
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

func requireFetchHeader(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Requested-With") != "fetch" {
			writeError(w, http.StatusUnsupportedMediaType, "unsupported_media_type", "Upload requests must include X-Requested-With: fetch.")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func noStore(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header()["Cache-Control"] = hdrNoStore
		next.ServeHTTP(w, r)
	})
}

func fastCleanPath(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if p := r.URL.Path; strings.Contains(p, "//") || strings.Contains(p, "/.") {
			c := path.Clean(p)
			if strings.HasSuffix(p, "/") && len(c) > 1 {
				c += "/"
			}
			r.URL.Path = c
		}
		next.ServeHTTP(w, r)
	})
}

func (h *Handler) securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hd := w.Header()
		hd["X-Content-Type-Options"], hd["Referrer-Policy"] = hdrNoSniff, hdrReferrer
		if h.secureCookie {
			hd["Strict-Transport-Security"] = hdrHSTS
		}
		allowEmbed := false
		if p := r.URL.Path; p == "/embed" || strings.HasPrefix(p, "/embed/") {
			if origins := h.svc.EmbedOrigins(r.Context()); origins != "" {
				allowEmbed = true
				fa := "*"
				if origins != "*" {
					fa = "'self' " + origins
				}
				hd.Set("Content-Security-Policy", "default-src 'self'; img-src 'self' data: blob:; object-src 'none'; base-uri 'self'; form-action 'self'; frame-ancestors "+fa)
			}
		}
		if !allowEmbed {
			hd["Content-Security-Policy"], hd["X-Frame-Options"] = hdrCSPDefault, hdrFrameDeny
		}
		next.ServeHTTP(w, r)
	})
}

func (h *Handler) recoverer(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if rec := recover(); rec != nil {
				h.log.Error("panic", "method", r.Method, "path", r.URL.Path, "panic", rec)
				h.serverError(w, r, fmt.Errorf("panic: %v", rec))
			}
		}()
		next.ServeHTTP(w, r)
	})
}

func requestLogger(log *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if !log.Enabled(r.Context(), slog.LevelInfo) {
				next.ServeHTTP(w, r)
				return
			}
			ww := middleware.NewWrapResponseWriter(w, r.ProtoMajor)
			start := time.Now()
			next.ServeHTTP(ww, r)
			log.Info("request", "method", r.Method, "path", r.URL.Path, "status", ww.Status(),
				"bytes", ww.BytesWritten(), "dur", time.Since(start).Round(time.Microsecond),
				"ip", r.RemoteAddr, "req_id", middleware.GetReqID(r.Context()))
		})
	}
}
