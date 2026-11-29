package tcp

import (
	"context"
	"fmt"
	"net"
	"strconv"

	"github.com/lucaswilliameufrasio/tailscale-forwarder/internal/proxies"
)

// lookupIP resolves a hostname. Tests replace it.
var lookupIP = func(ctx context.Context, host string) ([]net.IP, error) {
	return net.DefaultResolver.LookupIP(ctx, "ip", host)
}

// dialAddr returns the address to dial. Literal IPs are used as given so
// tests and explicit addresses stay stable. Hostnames are resolved first and
// dialed by an allowed IP, which closes the window where DNS changes between
// validation and connect.
func dialAddr(ctx context.Context, host string, port int) (string, error) {
	if ip := net.ParseIP(host); ip != nil {
		return net.JoinHostPort(ip.String(), strconv.Itoa(port)), nil
	}

	ips, err := lookupIP(ctx, host)
	if err != nil {
		return "", fmt.Errorf("resolve %s: %w", host, err)
	}

	for _, ip := range ips {
		if proxies.ForbiddenIP(ip) {
			continue
		}
		return net.JoinHostPort(ip.String(), strconv.Itoa(port)), nil
	}

	return "", fmt.Errorf("target %q resolves only to a forbidden address", host)
}
