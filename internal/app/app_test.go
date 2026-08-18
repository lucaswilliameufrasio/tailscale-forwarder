package app

import (
	"testing"
)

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
