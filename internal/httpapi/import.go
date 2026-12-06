package httpapi

import (
	"net/http"

	"wada-feedback/internal/service"
)

// 40 MB leaves room for JSON escaping: the admin UI accepts two 8 MB files,
// and quoted CSV text can roughly double when the request is encoded.
const maxImportBodyBytes = 40 << 20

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
