package list_cv_codes

import (
	"context"
	"net/http"

	"github.com/AdrianJanczenia/adrianjanczenia.dev_content-service/internal/data"
	api "github.com/AdrianJanczenia/adrianjanczenia.dev_content-service/internal/handler/cv_codes"
	"github.com/AdrianJanczenia/adrianjanczenia.dev_content-service/internal/process/cv_codes"
)

type ListProcess interface {
	Process(context.Context, int, int, string) (cv_codes.Page[data.CVCode], error)
}

type Handler struct {
	process ListProcess
}

func NewHandler(process ListProcess) *Handler {
	return &Handler{process: process}
}

func (h *Handler) Handle(w http.ResponseWriter, r *http.Request) {
	limit, offset, err := api.Pagination(r)
	if err != nil {
		api.WriteError(w, err)
		return
	}
	result, err := h.process.Process(r.Context(), limit, offset, r.URL.Query().Get("status"))
	if err != nil {
		api.WriteError(w, err)
		return
	}
	api.Write(w, http.StatusOK, result, nil)
}
