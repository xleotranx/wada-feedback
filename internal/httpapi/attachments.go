package httpapi

import (
	"errors"
	"io"
	"net/http"

	"wada-feedback/internal/service"
)

func (h *Handler) UploadAttachment(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, service.MaxUploadBytes+(64<<10))
	if err := r.ParseMultipartForm(service.MaxUploadBytes); err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			writeError(w, http.StatusBadRequest, "file_too_large", "Images must be under 5 MB.")
		} else {
			writeError(w, http.StatusBadRequest, "invalid_image", "Please choose an image file to upload.")
		}
		return
	}
	if r.MultipartForm != nil {
		defer r.MultipartForm.RemoveAll()
	}
	f, hdr, err := r.FormFile("file")
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_image", "Please choose an image file to upload.")
		return
	}
	defer f.Close()

	raw, err := io.ReadAll(io.LimitReader(f, service.MaxUploadBytes+1))
	if err != nil {
		h.serverError(w, r, err)
		return
	}
	att, err := h.svc.UploadAttachment(r.Context(), currentUser(r), hdr.Filename, raw)
	if err != nil {
		h.error(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, att)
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
	w.Header().Set("X-Content-Type-Options", "nosniff")
	if h.svc.IsPrivateBoard(r.Context()) {
		w.Header().Set("Cache-Control", "private, no-store")
	} else {
		w.Header().Set("Cache-Control", "private, max-age=86400")
	}
	http.ServeFile(w, r, path)
}

func (h *Handler) DeleteAttachment(w http.ResponseWriter, r *http.Request) {
	id, err := idParam(r)
	if err != nil {
		h.error(w, r, err)
		return
	}
	if err := h.svc.DeleteAttachment(r.Context(), currentUser(r), id); err != nil {
		h.error(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
