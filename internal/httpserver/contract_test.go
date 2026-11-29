package httpserver

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/lucaswilliameufrasio/tailscale-forwarder/internal/httpserver/handlers"
)

// API contract tests: validate the HTTP status codes and error envelope of
// the /v1/* routes end-to-end through the real router.

func TestAPIContractAuthFailures(t *testing.T) {
	h := newRouter(&fakeRouterProvider{}, &noopRouterReconciler{}, "postgres", NewKeyStore([]string{"secret"}), nil, nil, nil)

	tests := []struct {
		name    string
		method  string
		path    string
		key     string
		status  int
		errCode handlers.ErrorCode
	}{
		{name: "missing key", method: http.MethodGet, path: "/v1/services", status: http.StatusUnauthorized, errCode: handlers.CodeMissingAPIKey},
		{name: "wrong key", method: http.MethodGet, path: "/v1/services", key: "nope", status: http.StatusUnauthorized, errCode: handlers.CodeInvalidAPIKey},
		{name: "empty key", method: http.MethodGet, path: "/v1/services", key: "", status: http.StatusUnauthorized, errCode: handlers.CodeMissingAPIKey},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := doRequest(t, h, tt.method, tt.path, tt.key)
			if w.Code != tt.status {
				t.Fatalf("expected %d, got %d", tt.status, w.Code)
			}
			var env handlers.ErrorEnvelope
			if err := json.NewDecoder(w.Body).Decode(&env); err != nil {
				t.Fatalf("expected JSON envelope: %v", err)
			}
			if env.ErrorCode != string(tt.errCode) {
				t.Fatalf("expected error_code %q, got %q", tt.errCode, env.ErrorCode)
			}
			if env.Message == "" {
				t.Fatal("expected a non-empty message in envelope")
			}
		})
	}
}

func TestAPIContractEnvModeDisabled(t *testing.T) {
	h := newRouter(&fakeRouterProvider{}, &noopRouterReconciler{}, "env", nil, nil, nil, nil)

	w := doRequest(t, h, http.MethodGet, "/v1/services", "")
	if w.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503 in env mode, got %d", w.Code)
	}
	var env handlers.ErrorEnvelope
	if err := json.NewDecoder(w.Body).Decode(&env); err != nil {
		t.Fatalf("expected JSON envelope: %v", err)
	}
	if env.ErrorCode != string(handlers.CodeServiceUnavailable) {
		t.Fatalf("expected error_code %q, got %q", handlers.CodeServiceUnavailable, env.ErrorCode)
	}
}

func TestAPIContractCreateValidationEnvelope(t *testing.T) {
	h := newRouter(&fakeRouterProvider{}, &noopRouterReconciler{}, "postgres", NewKeyStore([]string{"secret"}), nil, nil, nil)

	body := strings.NewReader(`{"name":"","source_port":70000,"target_addr":"bad host!","target_port":0}`)
	req := httptest.NewRequest(http.MethodPost, "/v1/services", body)
	req.Header.Set("X-API-Key", "secret")
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)

	if w.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422, got %d", w.Code)
	}
	var env handlers.ErrorEnvelope
	if err := json.NewDecoder(w.Body).Decode(&env); err != nil {
		t.Fatalf("expected JSON envelope: %v", err)
	}
	if env.ErrorCode != string(handlers.CodeInvalidParameters) {
		t.Fatalf("expected error_code %q, got %q", handlers.CodeInvalidParameters, env.ErrorCode)
	}
	if env.Extra == nil {
		t.Fatal("expected extra with validation_errors")
	}
}

func TestAPIContractValidCreateReturns201AndKeyID(t *testing.T) {
	h := newRouter(&fakeRouterProvider{}, &noopRouterReconciler{}, "postgres", NewKeyStore([]string{"secret"}), nil, nil, nil)

	body := strings.NewReader(`{"name":"db","source_port":5432,"target_addr":"db.internal","target_port":5432,"enabled":true}`)
	req := httptest.NewRequest(http.MethodPost, "/v1/services", body)
	req.Header.Set("X-API-Key", "secret")
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)

	if w.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d: %s", w.Code, w.Body.String())
	}
	if id := w.Header().Get("X-API-Key-Id"); len(id) != keyIDLen {
		t.Fatalf("expected X-API-Key-Id of length %d, got %q", keyIDLen, id)
	}
}
