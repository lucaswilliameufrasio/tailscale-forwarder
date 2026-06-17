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

		mux.HandleFunc("GET /v1/services", h.List)
		mux.HandleFunc("POST /v1/services", h.Create)
		mux.HandleFunc("GET /v1/services/{id}", h.Get)
		mux.HandleFunc("PUT /v1/services/{id}", h.Update)
		mux.HandleFunc("DELETE /v1/services/{id}", h.Delete)
	} else {
		mux.HandleFunc("/v1/", handlers.DisabledHandler)
	}

	mux.HandleFunc("GET /healthz", handlers.Health)
}
