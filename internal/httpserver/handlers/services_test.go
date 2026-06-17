package handlers

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"main/internal/proxies"
)

type fakeProvider struct {
	services []proxies.Service
	err      error
}

func (f *fakeProvider) List(_ context.Context) ([]proxies.Service, error) {
	if f.err != nil {
		return nil, f.err
	}
	return f.services, nil
}

func (f *fakeProvider) Get(_ context.Context, id string) (proxies.Service, error) {
	if f.err != nil {
		return proxies.Service{}, f.err
	}
	for _, s := range f.services {
		if s.ID == id {
			return s, nil
		}
	}
	return proxies.Service{}, nil
}

func (f *fakeProvider) Create(_ context.Context, s proxies.Service) (proxies.Service, error) {
	if f.err != nil {
		return proxies.Service{}, f.err
	}
	s.ID = "new-id"
	return s, nil
}

func (f *fakeProvider) Update(_ context.Context, s proxies.Service) (proxies.Service, error) {
	if f.err != nil {
		return proxies.Service{}, f.err
	}
	return s, nil
}

func (f *fakeProvider) Delete(_ context.Context, id string) error {
	if f.err != nil {
		return f.err
	}
	return nil
}

type noopReconciler struct{}

func (n *noopReconciler) Reconcile(_ context.Context, _ []proxies.Service) error {
	return nil
}

func TestListServices(t *testing.T) {
	provider := &fakeProvider{
		services: []proxies.Service{
			{ID: "1", Name: "db", SourcePort: 5432},
			{ID: "2", Name: "redis", SourcePort: 6379},
		},
	}
	handler := NewServiceHandler(provider)

	req := httptest.NewRequest("GET", "/v1/services", nil)
	w := httptest.NewRecorder()

	handler.List(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", w.Code)
	}

	var services []proxies.Service
	if err := json.NewDecoder(w.Body).Decode(&services); err != nil {
		t.Fatalf("decode response: %v", err)
	}

	if len(services) != 2 {
		t.Fatalf("expected 2 services, got %d", len(services))
	}
}

func TestListServicesEmpty(t *testing.T) {
	provider := &fakeProvider{
		services: []proxies.Service{},
	}
	handler := NewServiceHandler(provider)

	req := httptest.NewRequest("GET", "/v1/services", nil)
	w := httptest.NewRecorder()

	handler.List(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", w.Code)
	}

	var services []proxies.Service
	if err := json.NewDecoder(w.Body).Decode(&services); err != nil {
		t.Fatalf("decode response: %v", err)
	}

	if services == nil {
		t.Fatal("expected empty array, got null")
	}
}

func TestCreateService(t *testing.T) {
	provider := &fakeProvider{}
	handler := NewServiceHandler(provider)

	body := `{"name":"test-db","source_port":5432,"target_addr":"db.internal","target_port":5432,"enabled":true}`
	req := httptest.NewRequest("POST", "/v1/services", strings.NewReader(body))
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
	req := httptest.NewRequest("POST", "/v1/services", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()

	handler.Create(w, req)

	if w.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422, got %d: %s", w.Code, w.Body.String())
	}
}

func TestGetService(t *testing.T) {
	provider := &fakeProvider{
		services: []proxies.Service{
			{ID: "svc-1", Name: "db", SourcePort: 5432},
		},
	}
	handler := NewServiceHandler(provider)

	req := httptest.NewRequest("GET", "/v1/services/svc-1", nil)
	w := httptest.NewRecorder()

	handler.Get(w, req)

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

func TestDeleteService(t *testing.T) {
	provider := &fakeProvider{}
	handler := NewServiceHandler(provider)

	req := httptest.NewRequest("DELETE", "/v1/services/svc-1", nil)
	w := httptest.NewRecorder()

	handler.Delete(w, req)

	if w.Code != http.StatusNoContent {
		t.Fatalf("expected 204, got %d", w.Code)
	}
}

func TestDisabledHandler(t *testing.T) {
	req := httptest.NewRequest("GET", "/v1/services", nil)
	w := httptest.NewRecorder()

	DisabledHandler(w, req)

	if w.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503, got %d", w.Code)
	}

	var resp apiError
	if err := json.NewDecoder(w.Body).Decode(&resp); err != nil {
		t.Fatalf("decode response: %v", err)
	}

	if resp.Error == "" {
		t.Fatal("expected error message, got empty")
	}
}

func TestExtractID(t *testing.T) {
	tests := []struct {
		path   string
		prefix string
		want   string
	}{
		{"/v1/services/abc123", "/v1/services/", "abc123"},
		{"/v1/services/abc123/", "/v1/services/", "abc123"},
		{"/v1/services/", "/v1/services/", ""},
		{"/v1/services/abc/def", "/v1/services/", ""},
	}

	for _, tt := range tests {
		t.Run(tt.path, func(t *testing.T) {
			got := extractID(tt.path, tt.prefix)
			if got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func TestReconcilingHandler(t *testing.T) {
	provider := &fakeProvider{}
	inner := NewServiceHandler(provider)
	rec := &noopReconciler{}
	h := NewReconcilingHandler(inner, rec)

	body := `{"name":"test","source_port":5432,"target_addr":"host","target_port":5432,"enabled":true}`
	req := httptest.NewRequest("POST", "/v1/services", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()

	h.Create(w, req)

	if w.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d", w.Code)
	}
}
