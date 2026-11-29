package tcp

import (
	"io"
	"net"
	"time"
)

// copyBuffer copies until EOF or error. When idle is positive, each read
// extends the source deadline so a quiet connection is closed.
func copyBuffer(dst io.Writer, src net.Conn, buf []byte, idle time.Duration) (int, error) {
	written := 0
	for {
		if idle > 0 {
			if err := src.SetReadDeadline(time.Now().Add(idle)); err != nil {
				return written, err
			}
		}
		nr, err := src.Read(buf)
		if nr > 0 {
			nw, writeErr := dst.Write(buf[:nr])
			written += nw
			if writeErr != nil {
				return written, writeErr
			}
			if nw != nr {
				return written, io.ErrShortWrite
			}
		}
		if err != nil {
			if err == io.EOF {
				return written, nil
			}
			return written, err
		}
	}
}
