package cv_codes

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"

	"github.com/AdrianJanczenia/adrianjanczenia.dev_content-service/internal/process/cv_codes"
	"github.com/AdrianJanczenia/adrianjanczenia.dev_content-service/internal/service/postgres"
)

type APIError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

type response struct {
	Data  any       `json:"data,omitempty"`
	Error *APIError `json:"error,omitempty"`
}

func Write(w http.ResponseWriter, status int, data any, apiError *APIError) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(response{Data: data, Error: apiError})
}

func WriteError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, cv_codes.ErrInvalidInput):
		Write(w, http.StatusBadRequest, nil, &APIError{Code: "invalid_request", Message: "Invalid CV code request."})
	case errors.Is(err, postgres.ErrCodeExists):
		Write(w, http.StatusConflict, nil, &APIError{Code: "code_conflict", Message: "This CV code already exists."})
	case errors.Is(err, postgres.ErrCodeNotFound):
		Write(w, http.StatusNotFound, nil, &APIError{Code: "not_found", Message: "CV code not found."})
	default:
		Write(w, http.StatusServiceUnavailable, nil, &APIError{Code: "service_unavailable", Message: "CV codes are temporarily unavailable."})
	}
}

func Pagination(r *http.Request) (int, int, error) {
	limit, offset := 50, 0
	var err error
	if raw := r.URL.Query().Get("limit"); raw != "" {
		limit, err = strconv.Atoi(raw)
		if err != nil {
			return 0, 0, cv_codes.ErrInvalidInput
		}
	}
	if raw := r.URL.Query().Get("offset"); raw != "" {
		offset, err = strconv.Atoi(raw)
		if err != nil {
			return 0, 0, cv_codes.ErrInvalidInput
		}
	}
	return limit, offset, nil
}
