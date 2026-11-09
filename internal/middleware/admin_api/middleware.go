package admin_api

import (
	"crypto/subtle"
	"net/http"
	"strings"

	api "github.com/AdrianJanczenia/adrianjanczenia.dev_content-service/internal/handler/cv_codes"
)

type Middleware struct {
	token string
}

func NewMiddleware(token string) *Middleware {
	return &Middleware{token: token}
}

func (m *Middleware) Require(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		value := r.Header.Get("Authorization")
		provided, ok := strings.CutPrefix(value, "Bearer ")
		if !ok || len(provided) != len(m.token) || subtle.ConstantTimeCompare([]byte(provided), []byte(m.token)) != 1 {
			api.Write(w, http.StatusUnauthorized, nil, &api.APIError{Code: "unauthenticated", Message: "Service authentication required."})
			return
		}
		next.ServeHTTP(w, r)
	})
}
