package admin_api

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestRequireServiceToken(t *testing.T) {
	token := strings.Repeat("a", 40)
	protected := NewMiddleware(token).Require(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	for _, test := range []struct {
		name, authorization string
		status              int
	}{
		{"missing", "", http.StatusUnauthorized},
		{"wrong", "Bearer " + strings.Repeat("b", 40), http.StatusUnauthorized},
		{"correct", "Bearer " + token, http.StatusNoContent},
	} {
		t.Run(test.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/internal/cv-codes", nil)
			if test.authorization != "" {
				req.Header.Set("Authorization", test.authorization)
			}
			response := httptest.NewRecorder()
			protected.ServeHTTP(response, req)
			if response.Code != test.status {
				t.Fatalf("status = %d, want %d", response.Code, test.status)
			}
			if test.status == http.StatusUnauthorized && response.Header().Get("Cache-Control") != "no-store" {
				t.Fatal("unauthorized response may be cached")
			}
		})
	}
}
