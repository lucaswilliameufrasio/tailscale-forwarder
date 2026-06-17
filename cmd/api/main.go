package main

import (
	"os"

	"main/internal/app"
	"main/pkg/logger"
)

func main() {
	a, err := app.New()
	if err != nil {
		logger.Stderr.Error().Err(err).Msg("failed to create app")
		os.Exit(1)
	}

	if err := a.Run(); err != nil {
		logger.Stderr.Error().Err(err).Msg("failed to run app")
		os.Exit(1)
	}

	a.Wait()
	a.Shutdown()
}
