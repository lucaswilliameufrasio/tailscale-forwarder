package httpserver

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/lucaswilliameufrasio/tailscale-forwarder/internal/httpserver/handlers"
)

func authOK(w http.ResponseWriter, _ *http.Request) {
	w.WriteHeader(http.StatusOK)
	_, _ = io.WriteString(w, "ok")
}

func decodeAuthError(t *testing.T, w *httptest.ResponseRecorder) handlers.ErrorEnvelope {
	t.Helper()
	var resp handlers.ErrorEnvelope
	if err := json.NewDecoder(w.Body).Decode(&resp); err != nil {
		t.Fatalf("decode error response: %v", err)
	}
	return resp
}

func TestRequireAPIKey(t *testing.T) {
	tests := []struct {
		name    string
		header  string
		value   string
		status  int
		errCode handlers.ErrorCode
	}{
		{name: "no header", status: http.StatusUnauthorized, errCode: handlers.CodeMissingAPIKey},
		{name: "wrong key", header: "X-API-Key", value: "wrong", status: http.StatusUnauthorized, errCode: handlers.CodeInvalidAPIKey},
		{name: "correct key", header: "X-API-Key", value: "test-key", status: http.StatusOK},
		{name: "second valid key", header: "X-API-Key", value: "another-key", status: http.StatusOK},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/v1/services", nil)
			if tt.header != "" {
				req.Header.Set(tt.header, tt.value)
			}

			w := httptest.NewRecorder()
			handler := requireAPIKey(NewKeyStore([]string{"test-key", "another-key"}), http.HandlerFunc(authOK))
			handler.ServeHTTP(w, req)

			if w.Code != tt.status {
				t.Fatalf("expected status %d, got %d", tt.status, w.Code)
			}

			if tt.errCode != "" {
				resp := decodeAuthError(t, w)
				if resp.ErrorCode != string(tt.errCode) {
					t.Fatalf("expected error_code %q, got %q", tt.errCode, resp.ErrorCode)
				}
			}

			if tt.status == http.StatusOK {
				if id := w.Header().Get("X-API-Key-Id"); len(id) != keyIDLen {
					t.Fatalf("expected X-API-Key-Id of length %d, got %q", keyIDLen, id)
				}
			} else if got := w.Header().Get("X-API-Key-Id"); got != "" {
				t.Fatalf("expected no X-API-Key-Id on error, got %q", got)
			}
		})
	}
}
