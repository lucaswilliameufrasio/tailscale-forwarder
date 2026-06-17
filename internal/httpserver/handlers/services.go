package handlers

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"

	"main/internal/proxies"
)

type ServiceHandler struct {
	provider proxies.Provider
}

func NewServiceHandler(provider proxies.Provider) *ServiceHandler {
	return &ServiceHandler{provider: provider}
}

type createServiceRequest struct {
	Name       string `json:"name"`
	SourcePort int    `json:"source_port"`
	TargetAddr string `json:"target_addr"`
	TargetPort int    `json:"target_port"`
	HTTPS      bool   `json:"https"`
	Enabled    bool   `json:"enabled"`
}

type updateServiceRequest struct {
	Name       *string `json:"name"`
	SourcePort *int    `json:"source_port"`
	TargetAddr *string `json:"target_addr"`
	TargetPort *int    `json:"target_port"`
	HTTPS      *bool   `json:"https"`
	Enabled    *bool   `json:"enabled"`
}

type apiError struct {
	Error string `json:"error"`
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, apiError{Error: msg})
}

func (h *ServiceHandler) List(w http.ResponseWriter, r *http.Request) {
	services, err := h.provider.List(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	if services == nil {
		services = []proxies.Service{}
	}

	writeJSON(w, http.StatusOK, services)
}

func (h *ServiceHandler) Get(w http.ResponseWriter, r *http.Request) {
	id := extractID(r.URL.Path, "/v1/services/")
	if id == "" {
		writeError(w, http.StatusBadRequest, "missing service id")
		return
	}

	svc, err := h.provider.Get(r.Context(), id)
	if err != nil {
		if strings.Contains(err.Error(), "not found") {
			writeError(w, http.StatusNotFound, err.Error())
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	writeJSON(w, http.StatusOK, svc)
}

func (h *ServiceHandler) Create(w http.ResponseWriter, r *http.Request) {
	var req createServiceRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json body")
		return
	}

	existing, err := h.provider.List(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	ports := make([]int, 0, len(existing))
	for _, s := range existing {
		ports = append(ports, s.SourcePort)
	}

	svc := proxies.Service{
		Name:       req.Name,
		SourcePort: req.SourcePort,
		TargetAddr: req.TargetAddr,
		TargetPort: req.TargetPort,
		HTTPS:      req.HTTPS,
		Enabled:    req.Enabled,
	}

	if err := proxies.ValidateService(svc, ports); err != nil {
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}

	created, err := h.provider.Create(r.Context(), svc)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	writeJSON(w, http.StatusCreated, created)
}

func (h *ServiceHandler) Update(w http.ResponseWriter, r *http.Request) {
	id := extractID(r.URL.Path, "/v1/services/")
	if id == "" {
		writeError(w, http.StatusBadRequest, "missing service id")
		return
	}

	var req updateServiceRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json body")
		return
	}

	existing, err := h.provider.List(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	var current proxies.Service
	found := false
	ports := make([]int, 0, len(existing))
	for _, s := range existing {
		if s.ID == id {
			current = s
			found = true
			continue
		}
		ports = append(ports, s.SourcePort)
	}

	if !found {
		writeError(w, http.StatusNotFound, "service not found")
		return
	}

	if req.Name != nil {
		current.Name = *req.Name
	}
	if req.SourcePort != nil {
		current.SourcePort = *req.SourcePort
	}
	if req.TargetAddr != nil {
		current.TargetAddr = *req.TargetAddr
	}
	if req.TargetPort != nil {
		current.TargetPort = *req.TargetPort
	}
	if req.HTTPS != nil {
		current.HTTPS = *req.HTTPS
	}
	if req.Enabled != nil {
		current.Enabled = *req.Enabled
	}

	if err := proxies.ValidateService(current, ports); err != nil {
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}

	updated, err := h.provider.Update(r.Context(), current)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	writeJSON(w, http.StatusOK, updated)
}

func (h *ServiceHandler) Delete(w http.ResponseWriter, r *http.Request) {
	id := extractID(r.URL.Path, "/v1/services/")
	if id == "" {
		writeError(w, http.StatusBadRequest, "missing service id")
		return
	}

	if err := h.provider.Delete(r.Context(), id); err != nil {
		if strings.Contains(err.Error(), "not found") {
			writeError(w, http.StatusNotFound, err.Error())
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func extractID(path, prefix string) string {
	id := strings.TrimPrefix(path, prefix)
	id = strings.TrimSuffix(id, "/")
	if id == "" || strings.Contains(id, "/") {
		return ""
	}
	return id
}

func DisabledHandler(w http.ResponseWriter, _ *http.Request) {
	writeError(w, http.StatusServiceUnavailable, "management API is only available when CONTROL_SOURCE=postgres")
}

type reconciler interface {
	Reconcile(ctx context.Context, services []proxies.Service) error
}

type ReconcilingHandler struct {
	inner     *ServiceHandler
	reconcile reconciler
}

func NewReconcilingHandler(inner *ServiceHandler, r reconciler) *ReconcilingHandler {
	return &ReconcilingHandler{inner: inner, reconcile: r}
}

func (h *ReconcilingHandler) List(w http.ResponseWriter, r *http.Request) {
	h.inner.List(w, r)
}

func (h *ReconcilingHandler) Get(w http.ResponseWriter, r *http.Request) {
	h.inner.Get(w, r)
}

func (h *ReconcilingHandler) Create(w http.ResponseWriter, r *http.Request) {
	h.inner.Create(w, r)
	h.reconcileAfterWrite(r)
}

func (h *ReconcilingHandler) Update(w http.ResponseWriter, r *http.Request) {
	h.inner.Update(w, r)
	h.reconcileAfterWrite(r)
}

func (h *ReconcilingHandler) Delete(w http.ResponseWriter, r *http.Request) {
	h.inner.Delete(w, r)
	h.reconcileAfterWrite(r)
}

func (h *ReconcilingHandler) reconcileAfterWrite(r *http.Request) {
	services, err := h.inner.provider.List(r.Context())
	if err != nil {
		return
	}
	h.reconcile.Reconcile(r.Context(), services)
}
