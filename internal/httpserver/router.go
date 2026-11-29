package httpserver

import (
	"net/http"

	"github.com/lucaswilliameufrasio/tailscale-forwarder/internal/httpserver/handlers"
	"github.com/lucaswilliameufrasio/tailscale-forwarder/internal/metrics"
	"github.com/lucaswilliameufrasio/tailscale-forwarder/internal/proxies"
)

func newRouter(provider proxies.Provider, r handlers.Reconciler, mode string, ks *KeyStore, healthCheck handlers.HealthCheck, metricsKS *KeyStore, status handlers.StatusFunc) http.Handler {
	mux := http.NewServeMux()

	if mode == "postgres" {
		inner := handlers.NewServiceHandler(provider)
		h := handlers.NewReconcilingHandler(inner, r)

		mux.Handle("GET /v1/services", rateLimit(20, 40, requireAPIKey(ks, http.HandlerFunc(h.List))))
		mux.Handle("POST /v1/services", rateLimit(20, 40, requireAPIKey(ks, http.HandlerFunc(h.Create))))
		mux.Handle("POST /v1/services/reconcile", rateLimit(20, 40, requireAPIKey(ks, http.HandlerFunc(h.Reapply))))
		mux.Handle("GET /v1/services/{id}", rateLimit(20, 40, requireAPIKey(ks, http.HandlerFunc(h.Get))))
		mux.Handle("PUT /v1/services/{id}", rateLimit(20, 40, requireAPIKey(ks, http.HandlerFunc(h.Update))))
		mux.Handle("DELETE /v1/services/{id}", rateLimit(20, 40, requireAPIKey(ks, http.HandlerFunc(h.Delete))))
	} else {
		mux.Handle("/v1/", http.HandlerFunc(handlers.DisabledHandler))
		if reloader, ok := provider.(interface{ Reload() error }); ok {
			mux.Handle("POST /v1/reload", rateLimit(20, 40, requireAPIKey(credentialStore(ks, metricsKS), reloadHandler(reloader, r))))
		}
	}

	mux.HandleFunc("GET /healthz", handlers.Health(healthCheck))
	mux.HandleFunc("GET /readyz", handlers.Health(healthCheck))
	mux.HandleFunc("GET /livez", handlers.Live)
	protected := credentialStore(ks, metricsKS)
	mux.Handle("GET /metrics", protectedMetrics(protected))
	mux.Handle("GET /status", requireAPIKey(protected, handlers.Status(status)))

	return withRequestID(withMetrics(mux))
}

func credentialStore(apiKeys, metricsKeys *KeyStore) *KeyStore {
	if apiKeys != nil && apiKeys.HasKeys() {
		return apiKeys
	}
	return metricsKeys
}

func protectedMetrics(ks *KeyStore) http.Handler {
	if ks == nil || !ks.HasKeys() {
		return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			handlers.WriteError(w, http.StatusUnauthorized, handlers.CodeMissingAPIKey, "metrics require API_KEY, API_KEYS, or METRICS_TOKEN")
		})
	}
	return requireAPIKey(ks, metrics.Handler())
}

func reloadHandler(reloader interface{ Reload() error }, reconciler handlers.Reconciler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if err := reloader.Reload(); err != nil {
			handlers.WriteError(w, http.StatusInternalServerError, handlers.CodeUnexpected, "failed to reload mappings")
			return
		}
		if reconciler == nil {
			handlers.WriteJSON(w, http.StatusOK, map[string]string{"status": "ok"})
			return
		}
		provider, ok := reloader.(proxies.Provider)
		if !ok {
			handlers.WriteJSON(w, http.StatusOK, map[string]string{"status": "ok"})
			return
		}
		services, err := provider.List(r.Context())
		if err != nil {
			handlers.WriteError(w, http.StatusInternalServerError, handlers.CodeReconcileFailed, "mappings reloaded but could not be listed")
			return
		}
		if err := reconciler.Reconcile(r.Context(), services); err != nil {
			handlers.WriteError(w, http.StatusInternalServerError, handlers.CodeReconcileFailed, "mappings reloaded but listeners could not be reconciled")
			return
		}
		handlers.WriteJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	}
}
