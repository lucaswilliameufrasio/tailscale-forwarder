package main

import (
	"os"

	"main/internal/app"
	"main/pkg/logger"
)

func main() {
	a, err := app.New()
	if err != nil {
		logger.Stderr.Error("failed to create app", logger.ErrAttr(err))
		os.Exit(1)
	}

	if err := a.Run(); err != nil {
		logger.Stderr.Error("failed to run app", logger.ErrAttr(err))
		os.Exit(1)
	}

	a.Wait()
	a.Shutdown()
}
