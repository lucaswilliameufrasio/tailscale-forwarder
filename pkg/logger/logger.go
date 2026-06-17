package logger

import (
	"os"

	"log/slog"
)

var (
	Stdout = slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{}))
	StdoutWithSource = slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{AddSource: true}))
	Stderr = slog.New(slog.NewJSONHandler(os.Stderr, &slog.HandlerOptions{}))
	StderrWithSource = slog.New(slog.NewJSONHandler(os.Stderr, &slog.HandlerOptions{AddSource: true}))
)
