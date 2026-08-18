package handlers

import (
	"context"
	"net/http"
)

// HealthCheck reports whether the service is ready to serve traffic.
type HealthCheck func(ctx context.Context) error

type HealthResponse struct {
	Status string `json:"status"`
}

// Live reports process liveness. It always returns 200 while the process is
// running and serves requests, regardless of backend readiness.
func Live(w http.ResponseWriter, _ *http.Request) {
	WriteJSON(w, http.StatusOK, HealthResponse{Status: "ok"})
}

// Health reports readiness, delegating to healthCheck when provided.
func Health(healthCheck HealthCheck) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if healthCheck != nil {
			if err := healthCheck(r.Context()); err != nil {
				WriteJSON(w, http.StatusServiceUnavailable, HealthResponse{Status: "unhealthy"})
				return
			}
		}
		WriteJSON(w, http.StatusOK, HealthResponse{Status: "ok"})
	}
}
