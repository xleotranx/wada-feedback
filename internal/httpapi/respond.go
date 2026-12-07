package httpapi

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"sync"

	"github.com/go-chi/chi/v5"

	"wada-feedback/internal/service"
)

const maxBodyBytes = 64 << 10

var hdrJSON = []string{"application/json; charset=utf-8"}

type respCache struct {
	mu      sync.RWMutex
	gen     uint64
	entries map[string][]byte
}

func (c *respCache) get(gen uint64, key string) ([]byte, bool) {
	c.mu.RLock()
	if c.gen == gen && c.entries != nil {
		b, ok := c.entries[key]
		c.mu.RUnlock()
		return b, ok
	}
	c.mu.RUnlock()
	return nil, false
}

func (c *respCache) set(gen uint64, key string, b []byte) {
	c.mu.Lock()
	if c.gen != gen || c.entries == nil {
		c.gen, c.entries = gen, make(map[string][]byte, 16)
	}
	if len(c.entries) < 256 {
		c.entries[key] = b
	}
	c.mu.Unlock()
}

type errorBody struct {
	Error struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header()["Content-Type"] = hdrJSON
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeRawJSON(w http.ResponseWriter, status int, b []byte) {
	w.Header()["Content-Type"] = hdrJSON
	w.WriteHeader(status)
	_, _ = w.Write(b)
}

func writeError(w http.ResponseWriter, status int, code, msg string) {
	var b errorBody
	b.Error.Code, b.Error.Message = code, msg
	writeJSON(w, status, b)
}

func (h *Handler) serveCachedJSON(w http.ResponseWriter, r *http.Request, key string, fn func() (any, error)) {
	if currentUser(r) != nil {
		v, err := fn()
		h.send(w, r, http.StatusOK, v, err)
		return
	}
	gen := h.svc.CacheGen()
	if b, ok := h.cache.get(gen, key); ok {
		writeRawJSON(w, http.StatusOK, b)
		return
	}
	v, err := fn()
	if err != nil {
		h.error(w, r, err)
		return
	}
	var buf bytes.Buffer
	if err := json.NewEncoder(&buf).Encode(v); err != nil {
		h.serverError(w, r, err)
		return
	}
	b := buf.Bytes()
	if gen == h.svc.CacheGen() {
		h.cache.set(gen, key, b)
	}
	writeRawJSON(w, http.StatusOK, b)
}

func (h *Handler) send(w http.ResponseWriter, r *http.Request, status int, v any, err error) {
	if err != nil {
		h.error(w, r, err)
		return
	}
	writeJSON(w, status, v)
}

func (h *Handler) sendOK(w http.ResponseWriter, r *http.Request, err error) {
	h.send(w, r, http.StatusOK, map[string]bool{"ok": true}, err)
}

func (h *Handler) sendNoContent(w http.ResponseWriter, r *http.Request, err error) {
	if err != nil {
		h.error(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) withID(w http.ResponseWriter, r *http.Request, fn func(int64) (any, error)) {
	id, err := idParam(r)
	if err != nil {
		h.error(w, r, err)
		return
	}
	res, err := fn(id)
	h.send(w, r, http.StatusOK, res, err)
}

func (h *Handler) deleteID(w http.ResponseWriter, r *http.Request, fn func(int64) error) {
	id, err := idParam(r)
	if err != nil {
		h.error(w, r, err)
		return
	}
	h.sendNoContent(w, r, fn(id))
}

func decodeAndSend[Req, Res any](h *Handler, w http.ResponseWriter, r *http.Request, status int, fn func(Req) (Res, error)) {
	var in Req
	if err := decode(w, r, &in); err != nil {
		h.error(w, r, err)
		return
	}
	res, err := fn(in)
	h.send(w, r, status, res, err)
}

func decodeIDAndSend[Req, Res any](h *Handler, w http.ResponseWriter, r *http.Request, status int, fn func(int64, Req) (Res, error)) {
	id, err := idParam(r)
	if err != nil {
		h.error(w, r, err)
		return
	}
	var in Req
	if err := decode(w, r, &in); err != nil {
		h.error(w, r, err)
		return
	}
	res, err := fn(id, in)
	h.send(w, r, status, res, err)
}

var kindStatus = map[service.Kind]int{
	service.KindInvalid: http.StatusBadRequest, service.KindUnauthorized: http.StatusUnauthorized,
	service.KindForbidden: http.StatusForbidden, service.KindNotFound: http.StatusNotFound,
	service.KindConflict: http.StatusConflict, service.KindRateLimited: http.StatusTooManyRequests,
	service.KindTooLarge: http.StatusRequestEntityTooLarge,
}

func (h *Handler) logNonServiceErr(label string, err error) {
	var se *service.Error
	if !errors.As(err, &se) {
		h.log.Error(label, "err", err)
	}
}

func (h *Handler) error(w http.ResponseWriter, r *http.Request, err error) {
	var se *service.Error
	if !errors.As(err, &se) {
		h.serverError(w, r, err)
		return
	}
	status := kindStatus[se.Kind]
	if status == 0 {
		status = http.StatusInternalServerError
	}
	writeError(w, status, se.Code, se.Message)
}

func (h *Handler) serverError(w http.ResponseWriter, r *http.Request, err error) {
	h.log.Error("internal error", "method", r.Method, "path", r.URL.Path, "err", err)
	writeError(w, http.StatusInternalServerError, "internal", "Something went wrong on our side. Please try again.")
}

func decode(w http.ResponseWriter, r *http.Request, dst any) error { return decodeBody(w, r, dst, maxBodyBytes, false) }
func decodeLimit(w http.ResponseWriter, r *http.Request, dst any, limit int64) error { return decodeBody(w, r, dst, limit, true) }

func decodeBody(w http.ResponseWriter, r *http.Request, dst any, limit int64, bulk bool) error {
	r.Body = http.MaxBytesReader(w, r.Body, limit)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			if bulk {
				return &service.Error{Kind: service.KindInvalid, Code: "import_too_large", Message: "That import is too large. Split it into smaller files."}
			}
			return &service.Error{Kind: service.KindTooLarge, Code: "request_too_large", Message: "The request body is too large."}
		}
		return &service.Error{Kind: service.KindInvalid, Code: "invalid_json", Message: "The request body is not valid."}
	}
	if err := dec.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return &service.Error{Kind: service.KindInvalid, Code: "invalid_json", Message: "The request body is not valid."}
	}
	return nil
}

var errBadID = &service.Error{Kind: service.KindNotFound, Code: "not_found", Message: "Not found."}

func idParam(r *http.Request) (int64, error) {
	s := chi.URLParam(r, "id")
	for i, c := range s {
		if c < '0' || c > '9' {
			s = s[:i]
			break
		}
	}
	id, err := strconv.ParseInt(s, 10, 64)
	if err != nil || id <= 0 {
		return 0, errBadID
	}
	return id, nil
}
