package httpapi

import (
	"context"
	"fmt"
	"log/slog"
	"mime"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5/middleware"

	"wada-feedback/internal/service"
)

const (
	sessionCookie       = "session"        // dev over plain HTTP
	secureSessionCookie = "__Host-session" // prod: no Domain, Path=/, Secure
	loginIntentCookie   = "login_intent"
)

func (h *Handler) sessionCookieName() string {
	if h.secureCookie {
		return secureSessionCookie
	}
	return sessionCookie
}

type ctxKey struct{}

// bearerToken returns the Authorization: Bearer value, if any.
func bearerToken(r *http.Request) string {
	const prefix = "bearer "
	h := r.Header.Get("Authorization")
	if len(h) <= len(prefix) || !strings.EqualFold(h[:len(prefix)], prefix) {
		return ""
	}
	return strings.TrimSpace(h[len(prefix):])
}

// currentUser returns the signed-in user, or nil for visitors.
func currentUser(r *http.Request) *service.User {
	u, _ := r.Context().Value(ctxKey{}).(*service.User)
	return u
}

// LoadSession puts the user in the request context if the session cookie or a
// bearer token is valid. The widget iframe cannot receive the SameSite=Lax
// cookie, so it authenticates with a bearer token minted in a top-level popup.
func (h *Handler) LoadSession(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if token := bearerToken(r); service.IsAPIToken(token) {
			// API tokens are for the data API, not for managing sign-in.
			if strings.HasPrefix(r.URL.Path, "/api/auth/") {
				h.error(w, r, service.ErrForbidden)
				return
			}
			u, err := h.svc.APITokenUser(r.Context(), token, r.Method)
			if err != nil {
				h.error(w, r, err)
				return
			}
			next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), ctxKey{}, u)))
			return
		} else if token != "" {
			u, err := h.svc.EmbedSessionUser(r.Context(), token)
			if err != nil {
				h.serverError(w, r, err)
				return
			}
			if u != nil {
				r = r.WithContext(context.WithValue(r.Context(), ctxKey{}, u))
			}
			next.ServeHTTP(w, r)
			return
		}
		c, err := r.Cookie(h.sessionCookieName())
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
			h.clearSessionCookie(w) // expired or revoked
		} else if refreshed {
			h.setSessionCookie(w, c.Value)
		}
		if u != nil {
			r = r.WithContext(context.WithValue(r.Context(), ctxKey{}, u))
		}
		next.ServeHTTP(w, r)
	})
}

// trustedRealIP replaces the TCP peer address with the client IP reported by a
// reverse proxy. Only the rightmost X-Forwarded-For entry is trusted: that is the
// hop appended by the proxy, so a client-supplied prefix cannot pick its own
// rate-limit bucket. X-Real-IP is the fallback for proxies that only set it.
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
		return "" // fail closed rather than falling back to a less trusted header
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

func (h *Handler) setSessionCookie(w http.ResponseWriter, token string) {
	http.SetCookie(w, &http.Cookie{
		Name: h.sessionCookieName(), Value: token, Path: "/",
		MaxAge:   int(service.SessionTTL / time.Second),
		HttpOnly: true, Secure: h.secureCookie, SameSite: http.SameSiteLaxMode,
	})
}

func (h *Handler) clearSessionCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name: h.sessionCookieName(), Value: "", Path: "/", MaxAge: -1,
		HttpOnly: true, Secure: h.secureCookie, SameSite: http.SameSiteLaxMode,
	})
}

func (h *Handler) setLoginIntentCookie(w http.ResponseWriter, intent string) {
	http.SetCookie(w, &http.Cookie{
		Name: loginIntentCookie, Value: intent, Path: "/",
		MaxAge:   int(service.LoginTokenTTL / time.Second),
		HttpOnly: true, Secure: h.secureCookie, SameSite: http.SameSiteLaxMode,
	})
}

func (h *Handler) clearLoginIntentCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name: loginIntentCookie, Value: "", Path: "/", MaxAge: -1,
		HttpOnly: true, Secure: h.secureCookie, SameSite: http.SameSiteLaxMode,
	})
}

// requireJSON is the CSRF guard: every state-changing request must declare
// Content-Type: application/json, which plain cross-site HTML forms cannot send.
// Combined with SameSite=Lax cookies and no CORS, cross-site requests can't forge mutations.
func requireJSON(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet, http.MethodHead, http.MethodOptions:
		default:
			mt, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
			if mt != "application/json" {
				writeError(w, http.StatusUnsupportedMediaType, "unsupported_media_type",
					"Requests must use Content-Type: application/json.")
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

// requireFetchHeader is the CSRF guard for multipart uploads, which cannot declare
// Content-Type: application/json. Plain cross-site HTML forms cannot set custom headers.
func requireFetchHeader(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Requested-With") != "fetch" {
			writeError(w, http.StatusUnsupportedMediaType, "unsupported_media_type",
				"Upload requests must include X-Requested-With: fetch.")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func noStore(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		next.ServeHTTP(w, r)
	})
}

func (h *Handler) securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hd := w.Header()
		frameAncestors := "'none'"
		allowEmbed := false
		if r.URL.Path == "/embed" || strings.HasPrefix(r.URL.Path, "/embed/") {
			if origins := h.svc.EmbedOrigins(r.Context()); origins != "" {
				allowEmbed = true
				if origins == "*" {
					frameAncestors = "*"
				} else {
					frameAncestors = "'self' " + origins
				}
			}
		}
		hd.Set("Content-Security-Policy", "default-src 'self'; img-src 'self' data: blob:; "+
			"object-src 'none'; base-uri 'self'; form-action 'self'; frame-ancestors "+frameAncestors)
		hd.Set("X-Content-Type-Options", "nosniff")
		hd.Set("Referrer-Policy", "strict-origin-when-cross-origin")
		if h.secureCookie {
			hd.Set("Strict-Transport-Security", "max-age=31536000; includeSubDomains")
		}
		if !allowEmbed {
			hd.Set("X-Frame-Options", "DENY")
		}
		next.ServeHTTP(w, r)
	})
}

// recoverer keeps a panic from killing the process and still answers API
// clients with the shared JSON envelope.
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

// requestLogger logs one structured line per request with slog.
func requestLogger(log *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ww := middleware.NewWrapResponseWriter(w, r.ProtoMajor)
			start := time.Now()
			next.ServeHTTP(ww, r)
			log.Info("request",
				"method", r.Method, "path", r.URL.Path, "status", ww.Status(),
				"bytes", ww.BytesWritten(), "dur", time.Since(start).Round(time.Microsecond),
				"ip", r.RemoteAddr, "req_id", middleware.GetReqID(r.Context()))
		})
	}
}
