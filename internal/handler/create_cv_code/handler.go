package create_cv_code

import (
	"context"
	"encoding/json"
	"io"
	"mime"
	"net/http"
	"time"

	api "github.com/AdrianJanczenia/adrianjanczenia.dev_content-service/internal/handler/cv_codes"
	"github.com/AdrianJanczenia/adrianjanczenia.dev_content-service/internal/process/cv_codes"
)

type CreateProcess interface {
	Process(context.Context, cv_codes.CreateInput) (cv_codes.Created, error)
}

type Handler struct {
	process CreateProcess
}

func NewHandler(process CreateProcess) *Handler {
	return &Handler{process: process}
}

func (h *Handler) Handle(w http.ResponseWriter, r *http.Request) {
	mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mediaType != "application/json" {
		api.Write(w, http.StatusUnsupportedMediaType, nil,
			&api.APIError{Code: "unsupported_media_type", Message: "Use application/json."})
		return
	}
	var input struct {
		Code         string     `json:"code"`
		Note         string     `json:"note"`
		MaxDownloads *int       `json:"maxDownloads"`
		ExpiresAt    *time.Time `json:"expiresAt"`
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&input); err != nil {
		api.WriteError(w, cv_codes.ErrInvalidInput)
		return
	}
	var extra any
	if err := decoder.Decode(&extra); err != io.EOF {
		api.WriteError(w, cv_codes.ErrInvalidInput)
		return
	}
	created, err := h.process.Process(r.Context(), cv_codes.CreateInput{
		Code: input.Code, Note: input.Note, MaxDownloads: input.MaxDownloads,
		ExpiresAt: input.ExpiresAt, ActorID: r.Header.Get("X-Admin-Actor"),
	})
	if err != nil {
		api.WriteError(w, err)
		return
	}
	api.Write(w, http.StatusCreated, created, nil)
}
