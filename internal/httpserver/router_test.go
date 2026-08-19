package httpserver

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/lucaswilliameufrasio/tailscale-forwarder/internal/proxies"
)

type fakeRouterProvider struct{}

func (f *fakeRouterProvider) List(_ context.Context) ([]proxies.Service, error) {
	return []proxies.Service{}, nil
}

func (f *fakeRouterProvider) Get(_ context.Context, _ string) (proxies.Service, error) {
	return proxies.Service{}, proxies.ErrNotFound
}

func (f *fakeRouterProvider) Create(_ context.Context, s proxies.Service) (proxies.Service, error) {
	return s, nil
}

func (f *fakeRouterProvider) Update(_ context.Context, s proxies.Service) (proxies.Service, error) {
	return s, nil
}

func (f *fakeRouterProvider) Delete(_ context.Context, _ string) error {
	return nil
}

type noopRouterReconciler struct{}

func (n *noopRouterReconciler) Reconcile(_ context.Context, _ []proxies.Service) error {
	return nil
}

func doRequest(t *testing.T, h http.Handler, method, path, apiKey string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, nil)
	if apiKey != "" {
		req.Header.Set("X-API-Key", apiKey)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	return w
}

func TestRouterEnvMode(t *testing.T) {
	h := newRouter(&fakeRouterProvider{}, &noopRouterReconciler{}, "env", nil, nil)

	if w := doRequest(t, h, http.MethodGet, "/v1/services", ""); w.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503 for /v1 in env mode, got %d", w.Code)
	}
	if w := doRequest(t, h, http.MethodGet, "/healthz", ""); w.Code != http.StatusOK {
		t.Fatalf("expected 200 for healthz, got %d", w.Code)
	}
}

func TestRouterPostgresModeRequiresAPIKey(t *testing.T) {
	h := newRouter(&fakeRouterProvider{}, &noopRouterReconciler{}, "postgres", NewKeyStore([]string{"secret"}), nil)

	if w := doRequest(t, h, http.MethodGet, "/v1/services", ""); w.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 without API key, got %d", w.Code)
	}
	if w := doRequest(t, h, http.MethodGet, "/v1/services", "wrong"); w.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 with wrong API key, got %d", w.Code)
	}
	if w := doRequest(t, h, http.MethodGet, "/v1/services", "secret"); w.Code != http.StatusOK {
		t.Fatalf("expected 200 with valid API key, got %d: %s", w.Code, w.Body.String())
	}
}

func TestRouterSetsRequestID(t *testing.T) {
	h := newRouter(&fakeRouterProvider{}, &noopRouterReconciler{}, "env", nil, nil)

	w := doRequest(t, h, http.MethodGet, "/healthz", "")
	id := w.Header().Get(requestIDHeader)
	if id == "" {
		t.Fatal("expected X-Request-Id header to be set")
	}
	if len(id) != 32 {
		t.Fatalf("expected 32-hex request id, got %q", id)
	}

	req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	req.Header.Set(requestIDHeader, "trace-123")
	w2 := httptest.NewRecorder()
	h.ServeHTTP(w2, req)
	if got := w2.Header().Get(requestIDHeader); got != "trace-123" {
		t.Fatalf("expected echoed X-Request-Id trace-123, got %q", got)
	}
}

func TestRouterHealthCheck(t *testing.T) {
	h := newRouter(&fakeRouterProvider{}, &noopRouterReconciler{}, "postgres", NewKeyStore([]string{"secret"}), func(context.Context) error {
		return errors.New("tailscale backend state: Stopped")
	})

	if w := doRequest(t, h, http.MethodGet, "/healthz", ""); w.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503 when health check fails, got %d", w.Code)
	}
	if w := doRequest(t, h, http.MethodGet, "/readyz", ""); w.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503 for readyz when health check fails, got %d", w.Code)
	}
	if w := doRequest(t, h, http.MethodGet, "/livez", ""); w.Code != http.StatusOK {
		t.Fatalf("expected 200 for livez regardless of readiness, got %d", w.Code)
	}

	healthy := newRouter(&fakeRouterProvider{}, &noopRouterReconciler{}, "postgres", NewKeyStore([]string{"secret"}), func(context.Context) error {
		return nil
	})
	if w := doRequest(t, healthy, http.MethodGet, "/healthz", ""); w.Code != http.StatusOK {
		t.Fatalf("expected 200 when health check passes, got %d", w.Code)
	}
	if w := doRequest(t, healthy, http.MethodGet, "/readyz", ""); w.Code != http.StatusOK {
		t.Fatalf("expected 200 for readyz when health check passes, got %d", w.Code)
	}
	if w := doRequest(t, healthy, http.MethodGet, "/livez", ""); w.Code != http.StatusOK {
		t.Fatalf("expected 200 for livez, got %d", w.Code)
	}
}

func TestRouterMetricsEndpoint(t *testing.T) {
	h := newRouter(&fakeRouterProvider{}, &noopRouterReconciler{}, "env", nil, nil)

	// A request to /metrics should expose Prometheus text format.
	w := doRequest(t, h, http.MethodGet, "/metrics", "")
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200 for /metrics, got %d", w.Code)
	}
	body := w.Body.String()
	if !strings.Contains(body, "forwarder_http_requests_total") {
		t.Fatalf("expected forwarder_http_requests_total in metrics body, got: %s", body)
	}
}

func TestRouterWithMetricsCountsRequests(t *testing.T) {
	h := newRouter(&fakeRouterProvider{}, &noopRouterReconciler{}, "env", nil, nil)

	doRequest(t, h, http.MethodGet, "/livez", "")
	w := doRequest(t, h, http.MethodGet, "/metrics", "")
	if !strings.Contains(w.Body.String(), `forwarder_http_requests_total{method="GET",status="200"}`) {
		t.Fatalf("expected forwarder_http_requests_total with GET/200 labels, got: %s", w.Body.String())
	}
}

func TestRouterReconcileFailure(t *testing.T) {
	h := newRouter(&fakeRouterProvider{}, &noopRouterReconciler{}, "postgres", NewKeyStore([]string{"secret"}), nil)

	body := strings.NewReader(`{"name":"db","source_port":5432,"target_addr":"db.internal","target_port":5432,"enabled":true}`)
	req := httptest.NewRequest(http.MethodPost, "/v1/services", body)
	req.Header.Set("X-API-Key", "secret")
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()

	h.ServeHTTP(w, req)

	if w.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d: %s", w.Code, w.Body.String())
	}
}
