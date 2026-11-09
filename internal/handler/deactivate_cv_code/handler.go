package deactivate_cv_code

import (
	"context"
	"net/http"

	"github.com/AdrianJanczenia/adrianjanczenia.dev_content-service/internal/data"
	api "github.com/AdrianJanczenia/adrianjanczenia.dev_content-service/internal/handler/cv_codes"
)

type DeactivateProcess interface {
	Process(context.Context, string, string) (data.CVCode, error)
}

type Handler struct {
	process DeactivateProcess
}

func NewHandler(process DeactivateProcess) *Handler {
	return &Handler{process: process}
}

func (h *Handler) Handle(w http.ResponseWriter, r *http.Request) {
	code, err := h.process.Process(r.Context(), r.PathValue("id"), r.Header.Get("X-Admin-Actor"))
	if err != nil {
		api.WriteError(w, err)
		return
	}
	api.Write(w, http.StatusOK, code, nil)
}
