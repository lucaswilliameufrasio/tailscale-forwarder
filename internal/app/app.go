package app

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"main/internal/config"
	"main/internal/httpserver"
	"main/internal/proxies"
	"main/internal/proxies/postgres"
	"main/internal/tailscale"
	"main/pkg/logger"

	"tailscale.com/tsnet"
)

type App struct {
	ctx    context.Context
	cancel context.CancelFunc

	tsServer *tsnet.Server
	lm       *tailscale.ListenerManager
	provider proxies.Provider
	httpSrv  *http.Server
}

func New() (*App, error) {
	config.Load()

	ctx, cancel := context.WithCancel(context.Background())

	return &App{
		ctx:    ctx,
		cancel: cancel,
	}, nil
}

func (a *App) Run() error {
	ts, err := tailscale.StartServer(a.ctx)
	if err != nil {
		return fmt.Errorf("start tailscale: %w", err)
	}
	a.tsServer = ts

	logger.Stdout.Info("starting tailscale forwarder",
		slog.String("ts-hostname", config.Cfg.TSHostname),
		slog.String("control-source", config.Cfg.ControlSource),
	)

	a.lm = tailscale.NewListenerManager(ts)

	switch config.Cfg.ControlSource {
	case "env":
		provider, err := proxies.NewEnvProvider()
		if err != nil {
			return fmt.Errorf("env provider: %w", err)
		}
		a.provider = provider
	case "postgres":
		provider, err := postgres.NewRepository(a.ctx, config.Cfg.DatabaseURL)
		if err != nil {
			return fmt.Errorf("postgres repository: %w", err)
		}
		a.provider = provider
	default:
		return fmt.Errorf("unknown control source: %s", config.Cfg.ControlSource)
	}

	services, err := a.provider.List(a.ctx)
	if err != nil {
		return fmt.Errorf("list initial services: %w", err)
	}

	if err := a.lm.Reconcile(a.ctx, services); err != nil {
		return fmt.Errorf("initial reconcile: %w", err)
	}

	a.httpSrv = httpserver.Start(a.provider, a.lm, config.Cfg.ControlSource)

	return nil
}

func (a *App) Wait() {
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	select {
	case sig := <-sigCh:
		logger.Stdout.Info("received signal", slog.String("signal", sig.String()))
	case <-a.ctx.Done():
	}
}

func (a *App) Shutdown() {
	defer a.cancel()

	var wg sync.WaitGroup

	if a.httpSrv != nil {
		wg.Add(1)
		go func() {
			defer wg.Done()
			shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			a.httpSrv.Shutdown(shutdownCtx)
		}()
	}

	if a.lm != nil {
		a.lm.StopAll()
	}

	if a.tsServer != nil {
		a.tsServer.Close()
	}

	wg.Wait()
	logger.Stdout.Info("shutdown complete")
}
