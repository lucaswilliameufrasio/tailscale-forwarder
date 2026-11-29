package app

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"github.com/lucaswilliameufrasio/tailscale-forwarder/internal/config"
	"github.com/lucaswilliameufrasio/tailscale-forwarder/internal/httpserver"
	"github.com/lucaswilliameufrasio/tailscale-forwarder/internal/proxies"
	"github.com/lucaswilliameufrasio/tailscale-forwarder/internal/proxies/postgres"
	"github.com/lucaswilliameufrasio/tailscale-forwarder/internal/tailscale"
	"github.com/lucaswilliameufrasio/tailscale-forwarder/pkg/logger"
)

type App struct {
	ctx    context.Context
	cancel context.CancelFunc
	cfg    *config.Config

	startTailscale func(ctx context.Context, cfg *config.Config) (tailscale.Backend, error)

	tsServer tailscale.Backend
	lm       *tailscale.ListenerManager
	provider proxies.Provider
	closer   func()
	httpSrv  *http.Server
}

func New() (*App, error) {
	cfg, err := config.Load()
	if err != nil {
		return nil, fmt.Errorf("load config: %w", err)
	}

	ctx, cancel := context.WithCancel(context.Background())

	return &App{
		ctx:            ctx,
		cancel:         cancel,
		cfg:            cfg,
		startTailscale: tailscale.StartServer,
	}, nil
}

func (a *App) Run() error {
	ts, err := a.startTailscale(a.ctx, a.cfg)
	if err != nil {
		return fmt.Errorf("start tailscale: %w", err)
	}
	a.tsServer = ts

	logger.Stdout.Info().
		Str("ts-hostname", a.cfg.TSHostname).
		Str("control-source", a.cfg.ControlSource).
		Msg("starting tailscale forwarder")

	a.lm = tailscale.NewListenerManager(ts)
	a.lm.SetDefaults(a.cfg.MaxConnsPerListener, a.cfg.TCPIdleTimeout)
	a.lm.SetPeerResolver(tailscale.NewPeerResolver(ts))

	switch a.cfg.ControlSource {
	case "env":
		provider, err := proxies.NewEnvProviderFrom(a.cfg.MappingsFile, os.Environ())
		if err != nil {
			ts.Close()
			return fmt.Errorf("env provider: %w", err)
		}
		a.provider = provider
	case "postgres":
		provider, err := postgres.NewRepository(a.ctx, a.cfg.DatabaseURL)
		if err != nil {
			ts.Close()
			return fmt.Errorf("postgres repository: %w", err)
		}
		a.provider = provider
		a.closer = provider.Close
	default:
		ts.Close()
		return fmt.Errorf("unknown control source: %s", a.cfg.ControlSource)
	}

	services, err := a.provider.List(a.ctx)
	if err != nil {
		a.cleanup()
		return fmt.Errorf("list initial services: %w", err)
	}

	if err := a.lm.Reconcile(a.ctx, services); err != nil {
		a.cleanup()
		return fmt.Errorf("initial reconcile: %w", err)
	}

	metricKeys := append([]string{}, a.cfg.EffectiveAPIKeys()...)
	if a.cfg.MetricsToken != "" {
		metricKeys = append(metricKeys, a.cfg.MetricsToken)
	}
	a.httpSrv = httpserver.Start(
		a.cfg.HTTPAddr,
		a.provider,
		a.lm,
		a.cfg.ControlSource,
		httpserver.NewKeyStore(a.cfg.EffectiveAPIKeys()),
		httpserver.NewKeyStore(metricKeys),
		tailscale.NewHealthChecker(ts).Healthy,
		a.lm.Snapshot,
	)

	return nil
}

func (a *App) Wait() {
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM, syscall.SIGHUP)
	for {
		select {
		case sig := <-sigCh:
			if sig == syscall.SIGHUP {
				a.reloadMappings()
				continue
			}
			logger.Stdout.Info().Str("signal", sig.String()).Msg("received signal")
			return
		case <-a.ctx.Done():
			return
		}
	}
}

func (a *App) reloadMappings() {
	reloader, ok := a.provider.(interface{ Reload() error })
	if !ok {
		logger.Stdout.Info().Msg("sighup ignored: control source has no mapping file reload")
		return
	}
	if err := reloader.Reload(); err != nil {
		logger.Stderr.Error().Err(err).Msg("reload mappings")
		return
	}
	services, err := a.provider.List(a.ctx)
	if err != nil {
		logger.Stderr.Error().Err(err).Msg("list mappings after reload")
		return
	}
	if err := a.lm.Reconcile(a.ctx, services); err != nil {
		logger.Stderr.Error().Err(err).Msg("reconcile mappings after reload")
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
			if err := a.httpSrv.Shutdown(shutdownCtx); err != nil {
				logger.Stderr.Error().Err(err).Msg("http server shutdown")
			}
		}()
	}

	if a.lm != nil {
		a.lm.StopAll(30 * time.Second)
	}

	if a.closer != nil {
		a.closer()
	}

	if a.tsServer != nil {
		a.tsServer.Close()
	}

	wg.Wait()
	logger.Stdout.Info().Msg("shutdown complete")
}

func (a *App) cleanup() {
	if a.closer != nil {
		a.closer()
	}
	if a.tsServer != nil {
		a.tsServer.Close()
	}
}
