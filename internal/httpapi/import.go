package httpapi

import (
	"net/http"

	"wada-feedback/internal/service"
)

const maxImportBodyBytes = 20 << 20 // 20 MB

type importInput struct {
	Ideas    string `json:"ideas"`
	Comments string `json:"comments"`
}

func (h *Handler) PreviewImport(w http.ResponseWriter, r *http.Request) {
	var in importInput
	if err := decodeLimit(w, r, &in, maxImportBodyBytes); err != nil {
		h.error(w, r, err)
		return
	}
	report, err := h.svc.PreviewImport(r.Context(), currentUser(r), service.ImportInput{
		Ideas: in.Ideas, Comments: in.Comments,
	})
	if err != nil {
		h.error(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, report)
}

func (h *Handler) RunImport(w http.ResponseWriter, r *http.Request) {
	var in importInput
	if err := decodeLimit(w, r, &in, maxImportBodyBytes); err != nil {
		h.error(w, r, err)
		return
	}
	report, err := h.svc.Import(r.Context(), currentUser(r), service.ImportInput{
		Ideas: in.Ideas, Comments: in.Comments,
	})
	if err != nil {
		h.error(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, report)
}
