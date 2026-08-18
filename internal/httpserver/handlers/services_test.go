package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/lucaswilliameufrasio/tailscale-forwarder/internal/proxies"
)

type fakeProvider struct {
	services  []proxies.Service
	listErr   error
	getErr    error
	createErr error
	updateErr error
	deleteErr error
}

func (f *fakeProvider) List(_ context.Context) ([]proxies.Service, error) {
	if f.listErr != nil {
		return nil, f.listErr
	}
	return f.services, nil
}

func (f *fakeProvider) Get(_ context.Context, id string) (proxies.Service, error) {
	if f.getErr != nil {
		return proxies.Service{}, f.getErr
	}
	for _, s := range f.services {
		if s.ID == id {
			return s, nil
		}
	}
	return proxies.Service{}, proxies.ErrNotFound
}

func (f *fakeProvider) Create(_ context.Context, s proxies.Service) (proxies.Service, error) {
	if f.createErr != nil {
		return proxies.Service{}, f.createErr
	}
	s.ID = "new-id"
	return s, nil
}

func (f *fakeProvider) Update(_ context.Context, s proxies.Service) (proxies.Service, error) {
	if f.updateErr != nil {
		return proxies.Service{}, f.updateErr
	}
	return s, nil
}

func (f *fakeProvider) Delete(_ context.Context, id string) error {
	if f.deleteErr != nil {
		return f.deleteErr
	}
	for _, s := range f.services {
		if s.ID == id {
			return nil
		}
	}
	return proxies.ErrNotFound
}

type noopReconciler struct{}

func (n *noopReconciler) Reconcile(_ context.Context, _ []proxies.Service) error {
	return nil
}

type failReconciler struct{}

func (f *failReconciler) Reconcile(_ context.Context, _ []proxies.Service) error {
	return errors.New("listen on 5432: address already in use")
}

func decodeEnvelope(t *testing.T, w *httptest.ResponseRecorder) ErrorEnvelope {
	t.Helper()
	var resp ErrorEnvelope
	if err := json.NewDecoder(w.Body).Decode(&resp); err != nil {
		t.Fatalf("decode error response: %v", err)
	}
	return resp
}

func decodeServices(t *testing.T, w *httptest.ResponseRecorder) []proxies.Service {
	t.Helper()
	var services []proxies.Service
	if err := json.NewDecoder(w.Body).Decode(&services); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	return services
}

func newGetRequest(id string) *http.Request {
	req := httptest.NewRequest(http.MethodGet, "/v1/services/"+id, nil)
	req.SetPathValue("id", id)
	return req
}

func TestListServices(t *testing.T) {
	provider := &fakeProvider{
		services: []proxies.Service{
			{ID: "1", Name: "db", SourcePort: 5432},
			{ID: "2", Name: "redis", SourcePort: 6379},
		},
	}
	handler := NewServiceHandler(provider)

	req := httptest.NewRequest(http.MethodGet, "/v1/services", nil)
	w := httptest.NewRecorder()

	handler.List(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", w.Code)
	}

	services := decodeServices(t, w)
	if len(services) != 2 {
		t.Fatalf("expected 2 services, got %d", len(services))
	}
}

func TestListServicesEmpty(t *testing.T) {
	provider := &fakeProvider{services: []proxies.Service{}}
	handler := NewServiceHandler(provider)

	req := httptest.NewRequest(http.MethodGet, "/v1/services", nil)
	w := httptest.NewRecorder()

	handler.List(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", w.Code)
	}

	services := decodeServices(t, w)
	if services == nil {
		t.Fatal("expected empty array, got null")
	}
}

func TestCreateService(t *testing.T) {
	provider := &fakeProvider{}
	handler := NewServiceHandler(provider)

	body := `{"name":"test-db","source_port":5432,"target_addr":"db.internal","target_port":5432,"enabled":true}`
	req := httptest.NewRequest(http.MethodPost, "/v1/services", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()

	handler.Create(w, req)

	if w.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d: %s", w.Code, w.Body.String())
	}

	var svc proxies.Service
	if err := json.NewDecoder(w.Body).Decode(&svc); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if svc.Name != "test-db" {
		t.Fatalf("expected name test-db, got %s", svc.Name)
	}
}

func TestCreateServiceValidationError(t *testing.T) {
	provider := &fakeProvider{}
	handler := NewServiceHandler(provider)

	body := `{"name":"","source_port":0,"target_addr":"","target_port":0}`
	req := httptest.NewRequest(http.MethodPost, "/v1/services", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()

	handler.Create(w, req)

	if w.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422, got %d: %s", w.Code, w.Body.String())
	}

	resp := decodeEnvelope(t, w)
	if resp.ErrorCode != string(CodeInvalidParameters) {
		t.Fatalf("expected error_code INVALID_PARAMETERS, got %q", resp.ErrorCode)
	}

	extra, ok := resp.Extra.(map[string]any)
	if !ok {
		t.Fatalf("expected extra object, got %T", resp.Extra)
	}
	verrs, ok := extra["validation_errors"].([]any)
	if !ok || len(verrs) == 0 {
		t.Fatalf("expected validation_errors list in extra, got %#v", extra)
	}

	first := verrs[0].(map[string]any)
	if first["key"] == "" {
		t.Fatal("expected each validation error to carry a key")
	}
}

func TestCreateServiceConflict(t *testing.T) {
	provider := &fakeProvider{
		services: []proxies.Service{{ID: "1", SourcePort: 5432}},
	}
	handler := NewServiceHandler(provider)

	body := `{"name":"dup","source_port":5432,"target_addr":"db.internal","target_port":5432}`
	req := httptest.NewRequest(http.MethodPost, "/v1/services", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()

	handler.Create(w, req)

	if w.Code != http.StatusConflict {
		t.Fatalf("expected 409, got %d: %s", w.Code, w.Body.String())
	}

	resp := decodeEnvelope(t, w)
	if resp.ErrorCode != string(CodeSourcePortInUse) {
		t.Fatalf("expected error_code SOURCE_PORT_IN_USE, got %q", resp.ErrorCode)
	}

	extra, ok := resp.Extra.(map[string]any)
	if !ok || int(extra["source_port"].(float64)) != 5432 {
		t.Fatalf("expected extra.source_port=5432, got %#v", resp.Extra)
	}
}

func TestCreateServiceProviderConflict(t *testing.T) {
	provider := &fakeProvider{createErr: proxies.ErrSourcePortInUse}
	handler := NewServiceHandler(provider)

	body := `{"name":"dup","source_port":5432,"target_addr":"db.internal","target_port":5432}`
	req := httptest.NewRequest(http.MethodPost, "/v1/services", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()

	handler.Create(w, req)

	if w.Code != http.StatusConflict {
		t.Fatalf("expected 409, got %d: %s", w.Code, w.Body.String())
	}
}

func TestGetService(t *testing.T) {
	provider := &fakeProvider{
		services: []proxies.Service{{ID: "svc-1", Name: "db", SourcePort: 5432}},
	}
	handler := NewServiceHandler(provider)

	w := httptest.NewRecorder()
	handler.Get(w, newGetRequest("svc-1"))

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", w.Code)
	}

	var svc proxies.Service
	if err := json.NewDecoder(w.Body).Decode(&svc); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if svc.ID != "svc-1" {
		t.Fatalf("expected id svc-1, got %s", svc.ID)
	}
}

func TestGetServiceNotFound(t *testing.T) {
	provider := &fakeProvider{}
	handler := NewServiceHandler(provider)

	w := httptest.NewRecorder()
	handler.Get(w, newGetRequest("missing"))

	if w.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", w.Code)
	}

	resp := decodeEnvelope(t, w)
	if resp.ErrorCode != string(CodeServiceNotFound) {
		t.Fatalf("expected error_code SERVICE_NOT_FOUND, got %q", resp.ErrorCode)
	}
}

func TestUpdateService(t *testing.T) {
	provider := &fakeProvider{
		services: []proxies.Service{{ID: "svc-1", Name: "db", SourcePort: 5432, TargetAddr: "db.internal", TargetPort: 5432}},
	}
	handler := NewServiceHandler(provider)

	body := `{"target_port":5433}`
	req := httptest.NewRequest(http.MethodPut, "/v1/services/svc-1", strings.NewReader(body))
	req.SetPathValue("id", "svc-1")
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()

	handler.Update(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
	}

	var svc proxies.Service
	if err := json.NewDecoder(w.Body).Decode(&svc); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if svc.TargetPort != 5433 {
		t.Fatalf("expected target_port 5433, got %d", svc.TargetPort)
	}
}

func TestUpdateServiceNotFound(t *testing.T) {
	provider := &fakeProvider{}
	handler := NewServiceHandler(provider)

	body := `{"target_port":5433}`
	req := httptest.NewRequest(http.MethodPut, "/v1/services/missing", strings.NewReader(body))
	req.SetPathValue("id", "missing")
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()

	handler.Update(w, req)

	if w.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d: %s", w.Code, w.Body.String())
	}
}

func TestDeleteService(t *testing.T) {
	provider := &fakeProvider{
		services: []proxies.Service{{ID: "svc-1"}},
	}
	handler := NewServiceHandler(provider)

	w := httptest.NewRecorder()
	handler.Delete(w, newGetRequest("svc-1"))

	if w.Code != http.StatusNoContent {
		t.Fatalf("expected 204, got %d", w.Code)
	}
}

func TestDeleteServiceNotFound(t *testing.T) {
	provider := &fakeProvider{}
	handler := NewServiceHandler(provider)

	w := httptest.NewRecorder()
	handler.Delete(w, newGetRequest("missing"))

	if w.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", w.Code)
	}
}

func TestDisabledHandler(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/v1/services", nil)
	w := httptest.NewRecorder()

	DisabledHandler(w, req)

	if w.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503, got %d", w.Code)
	}

	resp := decodeEnvelope(t, w)
	if resp.ErrorCode != string(CodeServiceUnavailable) {
		t.Fatalf("expected error_code SERVICE_UNAVAILABLE, got %q", resp.ErrorCode)
	}
}

func TestReconcilingHandlerSuccess(t *testing.T) {
	provider := &fakeProvider{}
	inner := NewServiceHandler(provider)
	h := NewReconcilingHandler(inner, &noopReconciler{})

	body := `{"name":"test","source_port":5432,"target_addr":"host","target_port":5432,"enabled":true}`
	req := httptest.NewRequest(http.MethodPost, "/v1/services", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()

	h.Create(w, req)

	if w.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d: %s", w.Code, w.Body.String())
	}
}

func TestReconcilingHandlerReconcileFailure(t *testing.T) {
	provider := &fakeProvider{}
	inner := NewServiceHandler(provider)
	h := NewReconcilingHandler(inner, &failReconciler{})

	body := `{"name":"test","source_port":5432,"target_addr":"host","target_port":5432,"enabled":true}`
	req := httptest.NewRequest(http.MethodPost, "/v1/services", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()

	h.Create(w, req)

	if w.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500, got %d: %s", w.Code, w.Body.String())
	}

	resp := decodeEnvelope(t, w)
	if resp.ErrorCode != string(CodeReconcileFailed) {
		t.Fatalf("expected error_code RECONCILE_FAILED, got %q", resp.ErrorCode)
	}
}

func TestReconcilingHandlerWriteFailureNotReconciled(t *testing.T) {
	provider := &fakeProvider{}
	inner := NewServiceHandler(provider)
	h := NewReconcilingHandler(inner, &failReconciler{})

	body := `{"name":"","source_port":0,"target_addr":"","target_port":0}`
	req := httptest.NewRequest(http.MethodPost, "/v1/services", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()

	h.Create(w, req)

	if w.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422, got %d: %s", w.Code, w.Body.String())
	}
}
