package httpapi

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"

	"wada-feedback/internal/service"
)

const maxBodyBytes = 64 << 10 // 64 KB

type errorBody struct {
	Error struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, code, msg string) {
	var b errorBody
	b.Error.Code, b.Error.Message = code, msg
	writeJSON(w, status, b)
}

// error maps service errors to HTTP status codes, in one place.
func (h *Handler) error(w http.ResponseWriter, r *http.Request, err error) {
	var se *service.Error
	if !errors.As(err, &se) {
		h.serverError(w, r, err)
		return
	}
	status := map[service.Kind]int{
		service.KindInvalid:      http.StatusBadRequest,
		service.KindUnauthorized: http.StatusUnauthorized,
		service.KindForbidden:    http.StatusForbidden,
		service.KindNotFound:     http.StatusNotFound,
		service.KindConflict:     http.StatusConflict,
		service.KindRateLimited:  http.StatusTooManyRequests,
		service.KindTooLarge:     http.StatusRequestEntityTooLarge,
	}[se.Kind]
	if status == 0 {
		status = http.StatusInternalServerError
	}
	writeError(w, status, se.Code, se.Message)
}

func (h *Handler) serverError(w http.ResponseWriter, r *http.Request, err error) {
	h.log.Error("internal error", "method", r.Method, "path", r.URL.Path, "err", err)
	writeError(w, http.StatusInternalServerError, "internal", "Something went wrong on our side. Please try again.")
}

// decode reads a JSON body (max 64 KB, unknown fields rejected).
func decode(w http.ResponseWriter, r *http.Request, dst any) error {
	return decodeBody(w, r, dst, maxBodyBytes, false)
}

// decodeLimit is decode with a larger cap for admin bulk operations.
func decodeLimit(w http.ResponseWriter, r *http.Request, dst any, limit int64) error {
	return decodeBody(w, r, dst, limit, true)
}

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
	// Reject a second JSON value after the first.
	if err := dec.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return &service.Error{Kind: service.KindInvalid, Code: "invalid_json", Message: "The request body is not valid."}
	}
	return nil
}

var errBadID = &service.Error{Kind: service.KindNotFound, Code: "not_found", Message: "Not found."}

// idParam reads {id}. Accepts "42" or "42-some-slug" (slug is cosmetic).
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
