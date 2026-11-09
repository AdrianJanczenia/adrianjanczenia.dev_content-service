package list_cv_code_events

import (
	"context"
	"net/http"

	"github.com/AdrianJanczenia/adrianjanczenia.dev_content-service/internal/data"
	api "github.com/AdrianJanczenia/adrianjanczenia.dev_content-service/internal/handler/cv_codes"
	"github.com/AdrianJanczenia/adrianjanczenia.dev_content-service/internal/process/cv_codes"
)

type EventsProcess interface {
	Process(context.Context, string, int, int) (cv_codes.Page[data.CVCodeEvent], error)
}

type Handler struct {
	process EventsProcess
}

func NewHandler(process EventsProcess) *Handler {
	return &Handler{process: process}
}

func (h *Handler) Handle(w http.ResponseWriter, r *http.Request) {
	limit, offset, err := api.Pagination(r)
	if err != nil {
		api.WriteError(w, err)
		return
	}
	result, err := h.process.Process(r.Context(), r.PathValue("id"), limit, offset)
	if err != nil {
		api.WriteError(w, err)
		return
	}
	api.Write(w, http.StatusOK, result, nil)
}
