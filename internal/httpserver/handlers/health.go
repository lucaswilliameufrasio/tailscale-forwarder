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
