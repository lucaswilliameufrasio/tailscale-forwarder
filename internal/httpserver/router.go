package httpserver

import (
	"context"
	"net/http"

	"main/internal/httpserver/handlers"
	"main/internal/proxies"
)

type reconciler interface {
	Reconcile(ctx context.Context, services []proxies.Service) error
}

func SetupRouter(provider proxies.Provider, r reconciler, mode string) {
	mux = http.NewServeMux()

	if mode == "postgres" {
		inner := handlers.NewServiceHandler(provider)
		h := handlers.NewReconcilingHandler(inner, r)

		mux.Handle("GET /v1/services", requireAPIKey(http.HandlerFunc(h.List)))
		mux.Handle("POST /v1/services", requireAPIKey(http.HandlerFunc(h.Create)))
		mux.Handle("GET /v1/services/{id}", requireAPIKey(http.HandlerFunc(h.Get)))
		mux.Handle("PUT /v1/services/{id}", requireAPIKey(http.HandlerFunc(h.Update)))
		mux.Handle("DELETE /v1/services/{id}", requireAPIKey(http.HandlerFunc(h.Delete)))
	} else {
		mux.Handle("/v1/", requireAPIKey(http.HandlerFunc(handlers.DisabledHandler)))
	}

	mux.HandleFunc("GET /healthz", handlers.Health)
}
