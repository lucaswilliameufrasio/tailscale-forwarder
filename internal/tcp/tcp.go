package tcp

import (
	"context"
	"fmt"
	"net"
	"sync"
	"time"

	"github.com/lucaswilliameufrasio/tailscale-forwarder/internal/metrics"
)

// Stream counts bytes and records which service they belong to.
type Stream struct {
	Service    string
	SourcePort int
	Idle       time.Duration
	OnBytes    func(direction string, n int)
}

// Forward pipes sourceConn to the target until either side ends or ctx is
// cancelled. Cancelling ctx closes both connections, so removing or disabling a
// service also terminates its established sessions.
func Forward(ctx context.Context, sourceConn net.Conn, targetAddr string, targetPort int) error {
	return ForwardStream(ctx, sourceConn, targetAddr, targetPort, Stream{})
}

// ForwardStream is Forward with idle timeout and byte accounting.
func ForwardStream(ctx context.Context, sourceConn net.Conn, targetAddr string, targetPort int, stream Stream) error {
	defer sourceConn.Close()
	metrics.TCPConnections.WithLabelValues(stream.Service, fmt.Sprintf("%d", stream.SourcePort)).Inc()

	addr, err := dialAddr(ctx, targetAddr, targetPort)
	if err != nil {
		return err
	}

	dialer := net.Dialer{Timeout: dialTimeout}
	dialStart := time.Now()
	targetConn, err := dialer.DialContext(ctx, "tcp", addr)
	metrics.TCPDialSeconds.WithLabelValues(stream.Service, fmt.Sprintf("%d", stream.SourcePort)).Observe(time.Since(dialStart).Seconds())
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

	pipe := func(dst, src net.Conn, direction string) {
		defer wg.Done()
		defer closeBoth()

		buf := make([]byte, copyBufferSize)
		written, err := copyBuffer(dst, src, buf, stream.Idle)
		if stream.OnBytes != nil && written > 0 {
			stream.OnBytes(direction, written)
		}
		metrics.BytesTotal.WithLabelValues(stream.Service, fmt.Sprintf("%d", stream.SourcePort), direction).Add(float64(written))
		if err != nil && !isExpectedCopyError(err) {
			errOnce.Do(func() { copyErr = err })
		}
	}

	go pipe(targetConn, sourceConn, "sent")
	go pipe(sourceConn, targetConn, "received")

	wg.Wait()

	if copyErr != nil {
		return fmt.Errorf("failed to copy data: %w", copyErr)
	}

	return nil
}
