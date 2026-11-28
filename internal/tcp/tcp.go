package tcp

import (
	"context"
	"fmt"
	"io"
	"net"
	"sync"
	"time"

	"github.com/lucaswilliameufrasio/tailscale-forwarder/internal/metrics"
)

// Forward pipes sourceConn to the target until either side ends or ctx is
// cancelled. Cancelling ctx closes both connections, so removing or disabling a
// service also terminates its established sessions.
func Forward(ctx context.Context, sourceConn net.Conn, targetAddr string, targetPort int) error {
	defer sourceConn.Close()
	metrics.TCPConnections.Inc()

	dialer := net.Dialer{Timeout: dialTimeout}
	dialStart := time.Now()
	targetConn, err := dialer.DialContext(ctx, "tcp", net.JoinHostPort(targetAddr, fmt.Sprintf("%d", targetPort)))
	metrics.TCPDialSeconds.Observe(time.Since(dialStart).Seconds())
	if err != nil {
		return fmt.Errorf("failed to dial target: %w", err)
	}

	defer targetConn.Close()

	if tcpConn, ok := targetConn.(*net.TCPConn); ok {
		_ = tcpConn.SetKeepAlive(true)
		_ = tcpConn.SetKeepAlivePeriod(30 * time.Second)
	}

	once := sync.Once{}

	closeBoth := func() {
		once.Do(func() {
			sourceConn.Close()
			targetConn.Close()
		})
	}

	stop := context.AfterFunc(ctx, closeBoth)
	defer stop()

	var (
		wg      sync.WaitGroup
		errOnce sync.Once
		copyErr error
	)

	wg.Add(2)

	pipe := func(dst, src net.Conn) {
		defer wg.Done()
		defer closeBoth()

		buf := make([]byte, copyBufferSize)
		if _, err := io.CopyBuffer(dst, src, buf); err != nil && !isExpectedCopyError(err) {
			errOnce.Do(func() { copyErr = err })
		}
	}

	go pipe(targetConn, sourceConn)
	go pipe(sourceConn, targetConn)

	wg.Wait()

	if copyErr != nil {
		return fmt.Errorf("failed to copy data: %w", copyErr)
	}

	return nil
}
