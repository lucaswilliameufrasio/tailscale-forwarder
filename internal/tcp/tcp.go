package tcp

import (
	"fmt"
	"io"
	"net"
	"sync"
	"time"
)

func Forward(sourceConn net.Conn, targetAddr string, targetPort int) error {
	defer sourceConn.Close()

	dialer := net.Dialer{Timeout: dialTimeout}
	targetConn, err := dialer.Dial("tcp", net.JoinHostPort(targetAddr, fmt.Sprintf("%d", targetPort)))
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
