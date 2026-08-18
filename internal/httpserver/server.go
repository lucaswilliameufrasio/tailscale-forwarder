package httpserver

import (
	"fmt"
	"net/http"
	"time"

	"github.com/lucaswilliameufrasio/tailscale-forwarder/internal/httpserver/handlers"
	"github.com/lucaswilliameufrasio/tailscale-forwarder/internal/proxies"
	"github.com/lucaswilliameufrasio/tailscale-forwarder/pkg/logger"
)

func Start(provider proxies.Provider, r handlers.Reconciler, mode, apiKey string, healthCheck handlers.HealthCheck) *http.Server {
	addr := fmt.Sprintf(":%d", 8080)

	srv := &http.Server{
		Addr:         addr,
		Handler:      newRouter(provider, r, mode, apiKey, healthCheck),
		ReadTimeout:  10 * time.Second,
		WriteTimeout: 10 * time.Second,
		IdleTimeout:  60 * time.Second,
	}

	go func() {
		logger.Stdout.Info().Str("addr", addr).Msg("http server listening")
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			logger.Stderr.Error().Err(err).Msg("http server error")
		}
	}()

	return srv
}
