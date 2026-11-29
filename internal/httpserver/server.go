package httpserver

import (
	"net/http"
	"time"

	"github.com/lucaswilliameufrasio/tailscale-forwarder/internal/httpserver/handlers"
	"github.com/lucaswilliameufrasio/tailscale-forwarder/internal/proxies"
	"github.com/lucaswilliameufrasio/tailscale-forwarder/pkg/logger"
)

func Start(addr string, provider proxies.Provider, r handlers.Reconciler, mode string, ks *KeyStore, metricsKS *KeyStore, healthCheck handlers.HealthCheck, status handlers.StatusFunc) *http.Server {
	srv := &http.Server{
		Addr:              addr,
		Handler:           newRouter(provider, r, mode, ks, healthCheck, metricsKS, status),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      10 * time.Second,
		IdleTimeout:       60 * time.Second,
		MaxHeaderBytes:    1 << 20,
	}

	go func() {
		logger.Stdout.Info().Str("addr", addr).Msg("http server listening")
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			logger.Stderr.Error().Err(err).Msg("http server error")
		}
	}()

	return srv
}
