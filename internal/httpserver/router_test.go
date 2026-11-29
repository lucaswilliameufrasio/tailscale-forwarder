package httpserver

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/lucaswilliameufrasio/tailscale-forwarder/internal/httpserver/handlers"
	"github.com/lucaswilliameufrasio/tailscale-forwarder/internal/metrics"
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
	h := newRouter(&fakeRouterProvider{}, &noopRouterReconciler{}, "env", nil, nil, nil, nil)

	if w := doRequest(t, h, http.MethodGet, "/v1/services", ""); w.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503 for /v1 in env mode, got %d", w.Code)
	}
	if w := doRequest(t, h, http.MethodGet, "/healthz", ""); w.Code != http.StatusOK {
		t.Fatalf("expected 200 for healthz, got %d", w.Code)
	}
}

func TestRouterPostgresModeRequiresAPIKey(t *testing.T) {
	h := newRouter(&fakeRouterProvider{}, &noopRouterReconciler{}, "postgres", NewKeyStore([]string{"secret"}), nil, nil, nil)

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
	h := newRouter(&fakeRouterProvider{}, &noopRouterReconciler{}, "env", nil, nil, nil, nil)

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
	}, nil, nil)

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
	}, nil, nil)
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
	open := newRouter(&fakeRouterProvider{}, &noopRouterReconciler{}, "env", nil, nil, nil, nil)
	if w := doRequest(t, open, http.MethodGet, "/metrics", ""); w.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 for /metrics without a credential, got %d", w.Code)
	}

	h := newRouter(&fakeRouterProvider{}, &noopRouterReconciler{}, "env", nil, nil, NewKeyStore([]string{"metrics-token"}), nil)
	if w := doRequest(t, h, http.MethodGet, "/metrics", ""); w.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 for /metrics without the token, got %d", w.Code)
	}
	metrics.TCPRejected.WithLabelValues("db", "1")
	metrics.ActiveSessions.WithLabelValues("db", "1")
	metrics.BytesTotal.WithLabelValues("db", "1", "sent")
	w := doRequest(t, h, http.MethodGet, "/metrics", "metrics-token")
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200 for /metrics, got %d", w.Code)
	}
	body := w.Body.String()
	for _, name := range []string{
		"forwarder_http_requests_total",
		"forwarder_tcp_rejected_total",
		"forwarder_sessions_active",
		"forwarder_bytes_total",
	} {
		if !strings.Contains(body, name) {
			t.Fatalf("expected %s in metrics body", name)
		}
	}

	apiPreferred := newRouter(&fakeRouterProvider{}, &noopRouterReconciler{}, "env", NewKeyStore([]string{"api-key"}), nil, NewKeyStore([]string{"metrics-token"}), nil)
	if w := doRequest(t, apiPreferred, http.MethodGet, "/metrics", "metrics-token"); w.Code != http.StatusUnauthorized {
		t.Fatalf("expected API keys to win over METRICS_TOKEN, got %d", w.Code)
	}
	if w := doRequest(t, apiPreferred, http.MethodGet, "/metrics", "api-key"); w.Code != http.StatusOK {
		t.Fatalf("expected 200 with the API key, got %d", w.Code)
	}
}

func TestRouterWithMetricsCountsRequests(t *testing.T) {
	h := newRouter(&fakeRouterProvider{}, &noopRouterReconciler{}, "env", nil, nil, NewKeyStore([]string{"metrics-token"}), nil)

	doRequest(t, h, http.MethodGet, "/livez", "")
	w := doRequest(t, h, http.MethodGet, "/metrics", "metrics-token")
	if !strings.Contains(w.Body.String(), `forwarder_http_requests_total{method="GET",status="200"}`) {
		t.Fatalf("expected forwarder_http_requests_total with GET/200 labels, got: %s", w.Body.String())
	}
}

func TestRouterReconcileFailure(t *testing.T) {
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
}

type listingProvider struct {
	fakeRouterProvider
	services []proxies.Service
}

func (p *listingProvider) List(context.Context) ([]proxies.Service, error) {
	return p.services, nil
}

type reloadProvider struct {
	fakeRouterProvider
	reloaded atomic.Bool
	services []proxies.Service
}

func (p *reloadProvider) Reload() error {
	p.reloaded.Store(true)
	p.services = []proxies.Service{{
		ID: "env-15432", Name: "env-15432", SourcePort: 15432, TargetAddr: "10.1.2.3", TargetPort: 5432, Protocol: proxies.ProtocolTCP, Enabled: true,
	}}
	return nil
}

func (p *reloadProvider) List(context.Context) ([]proxies.Service, error) {
	return p.services, nil
}

func TestRouterStatusReconcileAndReload(t *testing.T) {
	status := func() []proxies.RuntimeListener {
		return []proxies.RuntimeListener{{
			Name: "db", SourcePort: 5432, Protocol: proxies.ProtocolTCP, TargetAddr: "10.1.2.3", TargetPort: 5432,
		}}
	}
	h := newRouter(&fakeRouterProvider{}, &noopRouterReconciler{}, "postgres", NewKeyStore([]string{"secret"}), nil, nil, status)
	if w := doRequest(t, h, http.MethodGet, "/status", ""); w.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 for /status, got %d", w.Code)
	}
	w := doRequest(t, h, http.MethodGet, "/status", "secret")
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200 for /status, got %d: %s", w.Code, w.Body.String())
	}
	var body struct {
		Listeners []proxies.RuntimeListener `json:"listeners"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatalf("status json: %v", err)
	}
	if len(body.Listeners) != 1 || body.Listeners[0].Name != "db" {
		t.Fatalf("status listeners: %+v", body.Listeners)
	}

	reconcile := doRequest(t, h, http.MethodPost, "/v1/services/reconcile", "secret")
	if reconcile.Code != http.StatusOK {
		t.Fatalf("expected 200 for reconcile, got %d: %s", reconcile.Code, reconcile.Body.String())
	}

	provider := &listingProvider{services: []proxies.Service{{
		Name: "db", SourcePort: 1, TargetAddr: "10.0.0.1", TargetPort: 1, Protocol: proxies.ProtocolTCP,
	}}}
	named := newRouter(provider, &noopRouterReconciler{}, "postgres", NewKeyStore([]string{"secret"}), nil, nil, nil)
	req := httptest.NewRequest(http.MethodPost, "/v1/services", strings.NewReader(`{"name":"db","source_port":2,"target_addr":"10.0.0.2","target_port":2,"enabled":true}`))
	req.Header.Set("X-API-Key", "secret")
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	named.ServeHTTP(rec, req)
	if rec.Code != http.StatusConflict {
		t.Fatalf("expected 409 for duplicate name, got %d: %s", rec.Code, rec.Body.String())
	}
	var env handlers.ErrorEnvelope
	if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
		t.Fatalf("conflict json: %v", err)
	}
	if env.ErrorCode != string(handlers.CodeNameInUse) {
		t.Fatalf("expected NAME_IN_USE, got %q", env.ErrorCode)
	}

	reloader := &reloadProvider{}
	envRouter := newRouter(reloader, &noopRouterReconciler{}, "env", nil, nil, NewKeyStore([]string{"metrics-token"}), nil)
	reloaded := doRequest(t, envRouter, http.MethodPost, "/v1/reload", "metrics-token")
	if reloaded.Code != http.StatusOK {
		t.Fatalf("expected 200 for reload, got %d: %s", reloaded.Code, reloaded.Body.String())
	}
	if !reloader.reloaded.Load() {
		t.Fatal("expected mappings to reload")
	}
}
