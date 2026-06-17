package logger

import (
	"io"
	"os"
	"time"

	"github.com/rs/zerolog"
	"github.com/rs/zerolog/log"
)

var (
	Stdout zerolog.Logger
	Stderr zerolog.Logger
)

func init() {
	level := getEnv("LOG_LEVEL", "info")
	l, err := zerolog.ParseLevel(level)
	if err != nil {
		l = zerolog.InfoLevel
	}
	zerolog.SetGlobalLevel(l)

	zerolog.TimeFieldFormat = time.RFC3339Nano

	format := getEnv("LOG_FORMAT", "json")
	showCaller := getEnv("LOG_CALLER", "false") == "true"

	Stdout = newLogger(os.Stdout, format, showCaller)
	Stderr = newLogger(os.Stderr, format, showCaller)

	log.Logger = Stdout
}

func newLogger(w io.Writer, format string, showCaller bool) zerolog.Logger {
	var out io.Writer = w
	if format == "console" {
		out = zerolog.ConsoleWriter{
			Out:        w,
			TimeFormat: time.RFC3339Nano,
		}
	}

	l := zerolog.New(out).With().Timestamp().Logger()
	if showCaller {
		l = l.With().Caller().Logger()
	}
	return l
}

func getEnv(key, defaultVal string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return defaultVal
}
