package app

import (
	"context"
	"errors"
	"net"
	"sync/atomic"
	"testing"

	"github.com/lucaswilliameufrasio/tailscale-forwarder/internal/config"
	"github.com/lucaswilliameufrasio/tailscale-forwarder/internal/tailscale"

	"tailscale.com/client/local"
)

type fakeBackend struct {
	closed atomic.Bool
	opened atomic.Int32
}

func (f *fakeBackend) Close() error {
	f.closed.Store(true)
	return nil
}

func (f *fakeBackend) Listen(_, _ string) (net.Listener, error) {
	f.opened.Add(1)
	return net.Listen("tcp", "127.0.0.1:0")
}

func (f *fakeBackend) ListenTLS(network, addr string) (net.Listener, error) {
	return f.Listen(network, addr)
}

func (f *fakeBackend) ListenPacket(_, addr string) (net.PacketConn, error) {
	f.opened.Add(1)
	return net.ListenPacket("udp", addr)
}

func (f *fakeBackend) LocalClient() (*local.Client, error) {
	return nil, errors.New("not available in tests")
}

func newTestApp(cfg *config.Config, starter func() (tailscale.Backend, error)) *App {
	if cfg == nil {
		cfg = &config.Config{
			TSHostname:    "test-forwarder",
			ControlSource: "env",
			HTTPAddr:      ":0",
		}
	}
	if cfg.HTTPAddr == "" {
		cfg.HTTPAddr = ":0"
	}

	ctx, cancel := context.WithCancel(context.Background())
	return &App{
		ctx:    ctx,
		cancel: cancel,
		cfg:    cfg,
		startTailscale: func(context.Context, *config.Config) (tailscale.Backend, error) {
			return starter()
		},
	}
}

func TestRunEnvMode(t *testing.T) {
	ts := &fakeBackend{}
	a := newTestApp(nil, func() (tailscale.Backend, error) { return ts, nil })
	t.Setenv("CONNECTION_MAPPING_01", "25432:db.internal:5432")

	if err := a.Run(); err != nil {
		t.Fatalf("Run: %v", err)
	}

	if a.lm == nil {
		t.Fatal("expected listener manager to be initialized")
	}
	if got := ts.opened.Load(); got != 1 {
		t.Fatalf("expected 1 listener opened, got %d", got)
	}
	if a.httpSrv == nil {
		t.Fatal("expected http server to be started")
	}

	a.Shutdown()
	if !ts.closed.Load() {
		t.Fatal("expected tailscale backend to be closed on shutdown")
	}
}

func TestRunStartTailscaleError(t *testing.T) {
	a := newTestApp(nil, func() (tailscale.Backend, error) {
		return nil, errors.New("ts.Up: boom")
	})

	err := a.Run()
	if err == nil {
		t.Fatal("expected error from failed tailscale start")
	}
	if a.lm != nil || a.httpSrv != nil {
		t.Fatal("expected no listeners or http server on start failure")
	}
}

func TestRunUnknownControlSource(t *testing.T) {
	ts := &fakeBackend{}
	a := newTestApp(&config.Config{
		TSHostname:    "test-forwarder",
		ControlSource: "invalid",
		HTTPAddr:      ":0",
	}, func() (tailscale.Backend, error) { return ts, nil })

	err := a.Run()
	if err == nil {
		t.Fatal("expected error for unknown control source")
	}
	if !ts.closed.Load() {
		t.Fatal("expected tailscale backend to be closed on error")
	}
}

func TestRunEnvProviderErrorClosesBackend(t *testing.T) {
	ts := &fakeBackend{}
	a := newTestApp(nil, func() (tailscale.Backend, error) { return ts, nil })
	t.Setenv("CONNECTION_MAPPING_01", "invalid-mapping")

	err := a.Run()
	if err == nil {
		t.Fatal("expected error from invalid connection mapping")
	}
	if !ts.closed.Load() {
		t.Fatal("expected tailscale backend to be closed on provider error")
	}
}

func TestShutdownWithoutRun(_ *testing.T) {
	a := newTestApp(nil, func() (tailscale.Backend, error) { return &fakeBackend{}, nil })

	a.Shutdown()
}

func TestShutdownClosesProvider(t *testing.T) {
	ts := &fakeBackend{}
	a := newTestApp(nil, func() (tailscale.Backend, error) { return ts, nil })
	t.Setenv("CONNECTION_MAPPING_01", "25432:db.internal:5432")

	closed := false
	a.closer = func() { closed = true }

	if err := a.Run(); err != nil {
		t.Fatalf("Run: %v", err)
	}

	a.Shutdown()

	if !closed {
		t.Fatal("expected provider closer to be invoked on shutdown")
	}
	if !ts.closed.Load() {
		t.Fatal("expected tailscale backend to be closed on shutdown")
	}
}

func TestNewConfigError(t *testing.T) {
	t.Setenv("TS_HOSTNAME", "")
	t.Setenv("TS_AUTHKEY", "")

	_, err := New()
	if err == nil {
		t.Fatal("expected error for missing required config")
	}
}

func TestNewValidConfig(t *testing.T) {
	t.Setenv("TS_HOSTNAME", "my-forwarder")
	t.Setenv("TS_AUTHKEY", "tskey-test")
	t.Setenv("CONTROL_SOURCE", "env")

	a, err := New()
	if err != nil {
		t.Fatalf("expected no error, got: %v", err)
	}
	if a.cfg == nil {
		t.Fatal("expected config to be loaded")
	}
}
