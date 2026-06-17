package tailscale

import (
	"context"
	"fmt"
	"log/slog"

	"main/internal/config"
	"main/pkg/logger"

	"tailscale.com/tsnet"
)

func StartServer(ctx context.Context) (*tsnet.Server, error) {
	ts := &tsnet.Server{
		Hostname:     config.Cfg.TSHostname,
		AuthKey:      config.Cfg.TSAuthKey,
		ControlURL:   config.Cfg.TSControlURL,
		Dir:          config.Cfg.TSStateDir,
		RunWebClient: false,
		Ephemeral:    config.Cfg.TSEphemeral,
		UserLogf: func(format string, v ...any) {
			logger.Stdout.Info(fmt.Sprintf(format, v...))
		},
	}

	if _, err := ts.Up(ctx); err != nil {
		return nil, fmt.Errorf("ts.Up: %w", err)
	}

	if err := ts.Start(); err != nil {
		return nil, fmt.Errorf("ts.Start: %w", err)
	}

	logger.Stdout.Info("tailscale server started",
		slog.String("hostname", config.Cfg.TSHostname),
	)

	return ts, nil
}
