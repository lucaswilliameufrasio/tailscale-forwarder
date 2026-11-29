package tcp

import (
	"context"
	"net"
	"testing"
)

func TestDialAddrSkipsForbiddenResolution(t *testing.T) {
	previous := lookupIP
	t.Cleanup(func() { lookupIP = previous })

	lookupIP = func(context.Context, string) ([]net.IP, error) {
		return []net.IP{
			net.ParseIP("127.0.0.1"),
			net.ParseIP("169.254.169.254"),
			net.ParseIP("10.1.2.3"),
		}, nil
	}

	got, err := dialAddr(context.Background(), "db.internal", 5432)
	if err != nil {
		t.Fatalf("dialAddr: %v", err)
	}
	if got != "10.1.2.3:5432" {
		t.Fatalf("dialed %q, want the first allowed address", got)
	}
}

func TestDialAddrRejectsOnlyForbiddenResolution(t *testing.T) {
	previous := lookupIP
	t.Cleanup(func() { lookupIP = previous })

	lookupIP = func(context.Context, string) ([]net.IP, error) {
		return []net.IP{net.ParseIP("127.0.0.1"), net.ParseIP("::1")}, nil
	}

	_, err := dialAddr(context.Background(), "db.internal", 5432)
	if err == nil {
		t.Fatal("expected a hostname that resolves only to loopback to fail")
	}
}

func TestDialAddrKeepsLiteralIP(t *testing.T) {
	got, err := dialAddr(context.Background(), "127.0.0.1", 9)
	if err != nil {
		t.Fatalf("dialAddr: %v", err)
	}
	if got != "127.0.0.1:9" {
		t.Fatalf("literal dial address %q", got)
	}
}
