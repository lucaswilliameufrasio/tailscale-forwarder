package httpserver

import (
	"net/http"

	"github.com/lucaswilliameufrasio/tailscale-forwarder/internal/httpserver/handlers"
	"github.com/lucaswilliameufrasio/tailscale-forwarder/internal/metrics"
	"github.com/lucaswilliameufrasio/tailscale-forwarder/internal/proxies"
)

func newRouter(provider proxies.Provider, r handlers.Reconciler, mode string, ks *KeyStore, healthCheck handlers.HealthCheck) http.Handler {
	mux := http.NewServeMux()

	if mode == "postgres" {
		inner := handlers.NewServiceHandler(provider)
		h := handlers.NewReconcilingHandler(inner, r)

		mux.Handle("GET /v1/services", rateLimit(20, 40, requireAPIKey(ks, http.HandlerFunc(h.List))))
		mux.Handle("POST /v1/services", rateLimit(20, 40, requireAPIKey(ks, http.HandlerFunc(h.Create))))
		mux.Handle("GET /v1/services/{id}", rateLimit(20, 40, requireAPIKey(ks, http.HandlerFunc(h.Get))))
		mux.Handle("PUT /v1/services/{id}", rateLimit(20, 40, requireAPIKey(ks, http.HandlerFunc(h.Update))))
		mux.Handle("DELETE /v1/services/{id}", rateLimit(20, 40, requireAPIKey(ks, http.HandlerFunc(h.Delete))))
	} else {
		mux.Handle("/v1/", http.HandlerFunc(handlers.DisabledHandler))
	}

	mux.HandleFunc("GET /healthz", handlers.Health(healthCheck))
	mux.HandleFunc("GET /readyz", handlers.Health(healthCheck))
	mux.HandleFunc("GET /livez", handlers.Live)
	mux.Handle("GET /metrics", metrics.Handler())

	return withRequestID(withMetrics(mux))
}
