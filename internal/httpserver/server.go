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
		logger.Stdout.Info("http server listening", "addr", addr)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			logger.Stderr.Error("http server error", logger.ErrAttr(err))
		}
	}()

	return srv
}
