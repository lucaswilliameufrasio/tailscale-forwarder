package tailscale

import (
	"context"
	"fmt"

	"github.com/lucaswilliameufrasio/tailscale-forwarder/internal/config"
	"github.com/lucaswilliameufrasio/tailscale-forwarder/pkg/logger"

	"tailscale.com/tsnet"
)

func StartServer(ctx context.Context, cfg *config.Config) (*tsnet.Server, error) {
	ts := &tsnet.Server{
		Hostname:     cfg.TSHostname,
		AuthKey:      cfg.TSAuthKey,
		ControlURL:   cfg.TSControlURL,
		Dir:          cfg.TSStateDir,
		RunWebClient: false,
		Ephemeral:    cfg.TSEphemeral,
		UserLogf: func(format string, v ...any) {
			logger.Stdout.Info().Msgf(format, v...)
		},
	}

	if _, err := ts.Up(ctx); err != nil {
		return nil, fmt.Errorf("ts.Up: %w", err)
	}

	logger.Stdout.Info().
		Str("hostname", cfg.TSHostname).
		Msg("tailscale server started")

	return ts, nil
}
