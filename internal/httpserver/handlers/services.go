package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"

	"github.com/lucaswilliameufrasio/tailscale-forwarder/internal/proxies"
	"github.com/lucaswilliameufrasio/tailscale-forwarder/pkg/logger"
)

const maxRequestBodyBytes = 1 << 20 // 1 MiB

type ServiceHandler struct {
	provider proxies.Provider
}

func NewServiceHandler(provider proxies.Provider) *ServiceHandler {
	return &ServiceHandler{provider: provider}
}

type createServiceRequest struct {
	Name        string   `json:"name"`
	SourcePort  int      `json:"source_port"`
	TargetAddr  string   `json:"target_addr"`
	TargetPort  int      `json:"target_port"`
	Protocol    string   `json:"protocol"`
	HTTPS       bool     `json:"https"`
	Enabled     bool     `json:"enabled"`
	AllowUsers  []string `json:"allow_users"`
	AllowNodes  []string `json:"allow_nodes"`
	AllowTags   []string `json:"allow_tags"`
	MaxConns    int      `json:"max_conns"`
	IdleSeconds int      `json:"idle_timeout_seconds"`
}

type updateServiceRequest struct {
	Name        *string   `json:"name"`
	SourcePort  *int      `json:"source_port"`
	TargetAddr  *string   `json:"target_addr"`
	TargetPort  *int      `json:"target_port"`
	Protocol    *string   `json:"protocol"`
	HTTPS       *bool     `json:"https"`
	Enabled     *bool     `json:"enabled"`
	AllowUsers  *[]string `json:"allow_users"`
	AllowNodes  *[]string `json:"allow_nodes"`
	AllowTags   *[]string `json:"allow_tags"`
	MaxConns    *int      `json:"max_conns"`
	IdleSeconds *int      `json:"idle_timeout_seconds"`
}

func (h *ServiceHandler) List(w http.ResponseWriter, r *http.Request) {
	services, err := h.provider.List(r.Context())
	if err != nil {
		logger.Stderr.Error().Err(err).Msg("list services")
		WriteError(w, http.StatusInternalServerError, CodeUnexpected, "failed to list services")
		return
	}

	if services == nil {
		services = []proxies.Service{}
	}

	WriteJSON(w, http.StatusOK, services)
}

func (h *ServiceHandler) Get(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")

	svc, err := h.provider.Get(r.Context(), id)
	if err != nil {
		if errors.Is(err, proxies.ErrNotFound) {
			WriteErrorExtra(w, http.StatusNotFound, CodeServiceNotFound, "service not found", map[string]any{"service_id": id})
			return
		}
		logger.Stderr.Error().Err(err).Str("service_id", id).Msg("get service")
		WriteError(w, http.StatusInternalServerError, CodeUnexpected, "failed to get service")
		return
	}

	WriteJSON(w, http.StatusOK, svc)
}

func (h *ServiceHandler) Create(w http.ResponseWriter, r *http.Request) {
	var req createServiceRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeValidationErrors(w, proxies.ValidationErrors{
			{Key: "body", Message: "invalid json body"},
		})
		return
	}

	existing, err := h.provider.List(r.Context())
	if err != nil {
		logger.Stderr.Error().Err(err).Msg("list services for create")
		WriteError(w, http.StatusInternalServerError, CodeUnexpected, "failed to create service")
		return
	}

	svc := proxies.Service{
		Name:        req.Name,
		SourcePort:  req.SourcePort,
		TargetAddr:  req.TargetAddr,
		TargetPort:  req.TargetPort,
		Protocol:    req.Protocol,
		HTTPS:       req.HTTPS,
		Enabled:     req.Enabled,
		AllowUsers:  req.AllowUsers,
		AllowNodes:  req.AllowNodes,
		AllowTags:   req.AllowTags,
		MaxConns:    req.MaxConns,
		IdleSeconds: req.IdleSeconds,
	}
	svc.Normalize()

	if err := proxies.ValidateService(svc, existing); err != nil {
		if writeConflict(w, err) {
			return
		}
		writeValidationErrors(w, err)
		return
	}

	created, err := h.provider.Create(r.Context(), svc)
	if err != nil {
		if writeConflict(w, err) {
			return
		}
		logger.Stderr.Error().Err(err).Msg("create service")
		WriteError(w, http.StatusInternalServerError, CodeUnexpected, "failed to create service")
		return
	}

	WriteJSON(w, http.StatusCreated, created)
}

func (h *ServiceHandler) Update(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")

	var req updateServiceRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeValidationErrors(w, proxies.ValidationErrors{
			{Key: "body", Message: "invalid json body"},
		})
		return
	}

	existing, err := h.provider.List(r.Context())
	if err != nil {
		logger.Stderr.Error().Err(err).Msg("list services for update")
		WriteError(w, http.StatusInternalServerError, CodeUnexpected, "failed to update service")
		return
	}

	var current proxies.Service
	found := false
	var others []proxies.Service
	for _, s := range existing {
		if s.ID == id {
			current = s
			found = true
			continue
		}
		others = append(others, s)
	}

	if !found {
		WriteErrorExtra(w, http.StatusNotFound, CodeServiceNotFound, "service not found", map[string]any{"service_id": id})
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
	if req.Protocol != nil {
		current.Protocol = *req.Protocol
	}
	if req.HTTPS != nil {
		current.HTTPS = *req.HTTPS
	}
	if req.Enabled != nil {
		current.Enabled = *req.Enabled
	}
	if req.AllowUsers != nil {
		current.AllowUsers = *req.AllowUsers
	}
	if req.AllowNodes != nil {
		current.AllowNodes = *req.AllowNodes
	}
	if req.AllowTags != nil {
		current.AllowTags = *req.AllowTags
	}
	if req.MaxConns != nil {
		current.MaxConns = *req.MaxConns
	}
	if req.IdleSeconds != nil {
		current.IdleSeconds = *req.IdleSeconds
		current.IdleTimeout = 0
	}
	current.Normalize()

	if err := proxies.ValidateService(current, others); err != nil {
		if writeConflict(w, err) {
			return
		}
		writeValidationErrors(w, err)
		return
	}

	updated, err := h.provider.Update(r.Context(), current)
	if err != nil {
		if writeConflict(w, err) {
			return
		}
		if errors.Is(err, proxies.ErrNotFound) {
			WriteErrorExtra(w, http.StatusNotFound, CodeServiceNotFound, "service not found", map[string]any{"service_id": id})
			return
		}
		logger.Stderr.Error().Err(err).Str("service_id", id).Msg("update service")
		WriteError(w, http.StatusInternalServerError, CodeUnexpected, "failed to update service")
		return
	}

	WriteJSON(w, http.StatusOK, updated)
}

func (h *ServiceHandler) Delete(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")

	if err := h.provider.Delete(r.Context(), id); err != nil {
		if errors.Is(err, proxies.ErrNotFound) {
			WriteErrorExtra(w, http.StatusNotFound, CodeServiceNotFound, "service not found", map[string]any{"service_id": id})
			return
		}
		logger.Stderr.Error().Err(err).Str("service_id", id).Msg("delete service")
		WriteError(w, http.StatusInternalServerError, CodeUnexpected, "failed to delete service")
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func DisabledHandler(w http.ResponseWriter, _ *http.Request) {
	WriteError(w, http.StatusServiceUnavailable, CodeServiceUnavailable, "management API is only available when CONTROL_SOURCE=postgres")
}

func writeConflict(w http.ResponseWriter, err error) bool {
	if errors.Is(err, proxies.ErrSourcePortInUse) {
		WriteError(w, http.StatusConflict, CodeSourcePortInUse, "source port already in use")
		return true
	}
	if errors.Is(err, proxies.ErrNameInUse) {
		WriteError(w, http.StatusConflict, CodeNameInUse, "name already in use")
		return true
	}
	return false
}

func decodeJSON(w http.ResponseWriter, r *http.Request, dst any) error {
	r.Body = http.MaxBytesReader(w, r.Body, maxRequestBodyBytes)
	defer r.Body.Close()
	return json.NewDecoder(r.Body).Decode(dst)
}

// Reconciler applies a set of services to the live listeners after writes.
type Reconciler interface {
	Reconcile(ctx context.Context, services []proxies.Service) error
}

type ReconcilingHandler struct {
	inner     *ServiceHandler
	reconcile Reconciler
}

func NewReconcilingHandler(inner *ServiceHandler, r Reconciler) *ReconcilingHandler {
	return &ReconcilingHandler{inner: inner, reconcile: r}
}

func (h *ReconcilingHandler) List(w http.ResponseWriter, r *http.Request) {
	h.inner.List(w, r)
}

func (h *ReconcilingHandler) Get(w http.ResponseWriter, r *http.Request) {
	h.inner.Get(w, r)
}

func (h *ReconcilingHandler) Create(w http.ResponseWriter, r *http.Request) {
	rec := newBufferedResponseWriter()
	h.inner.Create(rec, r)
	if !rec.success() {
		rec.commit(w)
		return
	}
	if err := h.reconcileAfterWrite(r); err != nil {
		h.writeReconcileError(w, err)
		return
	}
	rec.commit(w)
}

func (h *ReconcilingHandler) Update(w http.ResponseWriter, r *http.Request) {
	rec := newBufferedResponseWriter()
	h.inner.Update(rec, r)
	if !rec.success() {
		rec.commit(w)
		return
	}
	if err := h.reconcileAfterWrite(r); err != nil {
		h.writeReconcileError(w, err)
		return
	}
	rec.commit(w)
}

func (h *ReconcilingHandler) Delete(w http.ResponseWriter, r *http.Request) {
	rec := newBufferedResponseWriter()
	h.inner.Delete(rec, r)
	if !rec.success() {
		rec.commit(w)
		return
	}
	if err := h.reconcileAfterWrite(r); err != nil {
		h.writeReconcileError(w, err)
		return
	}
	rec.commit(w)
}

func (h *ReconcilingHandler) Reapply(w http.ResponseWriter, r *http.Request) {
	if err := h.reconcileAfterWrite(r); err != nil {
		h.writeReconcileError(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (h *ReconcilingHandler) reconcileAfterWrite(r *http.Request) error {
	services, err := h.inner.provider.List(r.Context())
	if err != nil {
		return err
	}
	return h.reconcile.Reconcile(r.Context(), services)
}

func (h *ReconcilingHandler) writeReconcileError(w http.ResponseWriter, err error) {
	logger.Stderr.Error().Err(err).Msg("reconcile listeners after write")
	WriteError(w, http.StatusInternalServerError, CodeReconcileFailed, "service updated but listeners could not be reconciled")
}
