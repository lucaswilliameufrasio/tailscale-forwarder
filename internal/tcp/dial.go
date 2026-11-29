package tcp

import (
	"context"
	"net"
)

// Dial resolves host the same way TCP forwarding does, then connects.
func Dial(ctx context.Context, network, host string, port int) (net.Conn, error) {
	addr, err := dialAddr(ctx, host, port)
	if err != nil {
		return nil, err
	}
	dialer := net.Dialer{Timeout: dialTimeout}
	return dialer.DialContext(ctx, network, addr)
}
