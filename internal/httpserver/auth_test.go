package httpserver

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"main/internal/config"
)

func authOK(w http.ResponseWriter, _ *http.Request) {
	w.WriteHeader(http.StatusOK)
	io.WriteString(w, "ok")
}

func TestRequireAPIKey(t *testing.T) {
	config.Cfg.APIKey = "test-key"

	tests := []struct {
		name   string
		header string
		value  string
		status int
	}{
		{name: "no header", header: "", value: "", status: http.StatusUnauthorized},
		{name: "wrong key", header: "X-API-Key", value: "wrong", status: http.StatusUnauthorized},
		{name: "correct key", header: "X-API-Key", value: "test-key", status: http.StatusOK},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest("GET", "/v1/services", nil)
			if tt.header != "" {
				req.Header.Set(tt.header, tt.value)
			}

			w := httptest.NewRecorder()
			handler := requireAPIKey(http.HandlerFunc(authOK))
			handler.ServeHTTP(w, req)

			if w.Code != tt.status {
				t.Fatalf("expected status %d, got %d", tt.status, w.Code)
			}
		})
	}
}
