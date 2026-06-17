package httpserver

import (
	"fmt"
	"net/http"
	"time"

	"main/internal/proxies"
	"main/pkg/logger"
)

var mux *http.ServeMux

func Start(provider proxies.Provider, r reconciler, mode string) *http.Server {
	SetupRouter(provider, r, mode)

	addr := fmt.Sprintf(":%d", 8080)

	srv := &http.Server{
		Addr:         addr,
		Handler:      mux,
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
