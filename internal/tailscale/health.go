package tailscale

import (
	"context"
	"fmt"
	"net"
	"strings"

	"github.com/lucaswilliameufrasio/tailscale-forwarder/internal/metrics"
	"tailscale.com/client/local"
)

const backendRunning = "Running"

// Backend is the subset of tsnet.Server that the forwarder depends on.
type Backend interface {
	Close() error
	Listen(network, addr string) (net.Listener, error)
	ListenTLS(network, addr string) (net.Listener, error)
	ListenPacket(network, addr string) (net.PacketConn, error)
	LocalClient() (*local.Client, error)
}

// HealthChecker reports the liveness of the embedded tailscale node.
type HealthChecker struct {
	ts Backend
}

func NewHealthChecker(ts Backend) *HealthChecker {
	return &HealthChecker{ts: ts}
}

func (h *HealthChecker) Healthy(ctx context.Context) error {
	lc, err := h.ts.LocalClient()
	if err != nil {
		metrics.TailscaleUnhealthy.Inc()
		return fmt.Errorf("local client: %w", err)
	}

	st, err := lc.Status(ctx)
	if err != nil {
		metrics.TailscaleUnhealthy.Inc()
		return fmt.Errorf("status: %w", err)
	}

	if st.BackendState != backendRunning {
		metrics.TailscaleUnhealthy.Inc()
		return fmt.Errorf("tailscale backend state: %s", st.BackendState)
	}

	if len(st.Health) > 0 {
		metrics.TailscaleUnhealthy.Inc()
		return fmt.Errorf("tailscale unhealthy: %s", strings.Join(st.Health, ", "))
	}

	return nil
}
