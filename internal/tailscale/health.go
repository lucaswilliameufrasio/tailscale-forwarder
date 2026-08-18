package tailscale

import (
	"context"
	"fmt"
	"strings"

	"tailscale.com/tsnet"
)

const backendRunning = "Running"

// HealthChecker reports the liveness of the embedded tailscale node.
type HealthChecker struct {
	ts *tsnet.Server
}

func NewHealthChecker(ts *tsnet.Server) *HealthChecker {
	return &HealthChecker{ts: ts}
}

func (h *HealthChecker) Healthy(ctx context.Context) error {
	lc, err := h.ts.LocalClient()
	if err != nil {
		return fmt.Errorf("local client: %w", err)
	}

	st, err := lc.Status(ctx)
	if err != nil {
		return fmt.Errorf("status: %w", err)
	}

	if st.BackendState != backendRunning {
		return fmt.Errorf("tailscale backend state: %s", st.BackendState)
	}

	if len(st.Health) > 0 {
		return fmt.Errorf("tailscale unhealthy: %s", strings.Join(st.Health, ", "))
	}

	return nil
}
