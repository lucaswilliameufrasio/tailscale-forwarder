package logger

import (
	"bytes"
	"encoding/json"
	"os"
	"strings"
	"testing"
)

func TestNewLoggerJSON(t *testing.T) {
	var buf bytes.Buffer
	l := newLogger(&buf, "json", false)

	l.Info().Str("k", "v").Msg("hello")

	var entry map[string]any
	if err := json.Unmarshal(buf.Bytes(), &entry); err != nil {
		t.Fatalf("expected valid JSON log line, got: %v", err)
	}
	if entry["level"] != "info" {
		t.Fatalf("expected level info, got %v", entry["level"])
	}
	if entry["message"] != "hello" {
		t.Fatalf("expected message hello, got %v", entry["message"])
	}
	if entry["k"] != "v" {
		t.Fatalf("expected field k=v, got %v", entry["k"])
	}
}

func TestNewLoggerConsole(t *testing.T) {
	var buf bytes.Buffer
	l := newLogger(&buf, "console", false)

	l.Info().Msg("hello")

	if !strings.Contains(buf.String(), "hello") {
		t.Fatalf("expected console log to contain message, got %q", buf.String())
	}
}

func TestGetEnv(t *testing.T) {
	os.Setenv("LOGGER_TEST_VAR", "value")
	defer os.Unsetenv("LOGGER_TEST_VAR")

	if got := getEnv("LOGGER_TEST_VAR", "default"); got != "value" {
		t.Fatalf("expected value, got %q", got)
	}
	if got := getEnv("LOGGER_MISSING_VAR", "default"); got != "default" {
		t.Fatalf("expected default, got %q", got)
	}
}
