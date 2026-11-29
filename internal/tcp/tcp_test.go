package tcp

import (
	"bytes"
	"context"
	"io"
	"net"
	"testing"
	"time"
)

func startEchoServer(t *testing.T) (addr string, port int) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	t.Cleanup(func() { ln.Close() })

	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go func(c net.Conn) {
				defer c.Close()
				_, _ = io.Copy(c, c)
			}(conn)
		}
	}()

	tcpAddr := ln.Addr().(*net.TCPAddr)
	return "127.0.0.1", tcpAddr.Port
}

func TestForwardEcho(t *testing.T) {
	targetHost, targetPort := startEchoServer(t)

	srcLn, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	defer srcLn.Close()

	forwardDone := make(chan error, 1)
	go func() {
		conn, err := srcLn.Accept()
		if err != nil {
			forwardDone <- err
			return
		}
		forwardDone <- Forward(context.Background(), conn, targetHost, targetPort)
	}()

	client, err := net.Dial("tcp", srcLn.Addr().String())
	if err != nil {
		t.Fatalf("dial source: %v", err)
	}
	defer client.Close()

	payload := []byte("hello through the proxy")
	if _, err := client.Write(payload); err != nil {
		t.Fatalf("write: %v", err)
	}

	_ = client.SetReadDeadline(time.Now().Add(5 * time.Second))
	echoed := make([]byte, len(payload))
	if _, err := io.ReadFull(client, echoed); err != nil {
		t.Fatalf("read echo: %v", err)
	}

	if !bytes.Equal(echoed, payload) {
		t.Fatalf("echo mismatch: got %q, want %q", echoed, payload)
	}

	client.Close()

	select {
	case err := <-forwardDone:
		if err != nil {
			t.Fatalf("forward returned error: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("forward did not return after both sides closed")
	}
}

func TestForwardTargetDown(t *testing.T) {
	probe, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	closedPort := probe.Addr().(*net.TCPAddr).Port
	probe.Close()

	srcLn, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	defer srcLn.Close()

	done := make(chan error, 1)
	go func() {
		conn, err := srcLn.Accept()
		if err != nil {
			done <- err
			return
		}
		done <- Forward(context.Background(), conn, "127.0.0.1", closedPort)
	}()

	client, err := net.Dial("tcp", srcLn.Addr().String())
	if err != nil {
		t.Fatalf("dial source: %v", err)
	}
	defer client.Close()

	select {
	case err := <-done:
		if err == nil {
			t.Fatal("expected error forwarding to closed port")
		}
	case <-time.After(10 * time.Second):
		t.Fatal("forward to closed port did not fail")
	}
}

func TestForwardClientClose(t *testing.T) {
	targetHost, targetPort := startEchoServer(t)

	srcLn, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	defer srcLn.Close()

	forwardDone := make(chan error, 1)
	go func() {
		conn, err := srcLn.Accept()
		if err != nil {
			forwardDone <- err
			return
		}
		forwardDone <- Forward(context.Background(), conn, targetHost, targetPort)
	}()

	client, err := net.Dial("tcp", srcLn.Addr().String())
	if err != nil {
		t.Fatalf("dial source: %v", err)
	}

	// Close the client without writing anything; the copy loop must notice
	// the EOF and unwind both directions.
	client.Close()

	select {
	case err := <-forwardDone:
		if err != nil {
			t.Fatalf("forward returned error after clean close: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("forward did not return after client close")
	}
}

func TestIsExpectedCopyError(t *testing.T) {
	tests := []struct {
		name string
		err  error
		want bool
	}{
		{name: "nil", err: nil, want: true},
		{name: "eof", err: net.ErrClosed, want: true},
		{name: "timeout", err: &net.OpError{Err: &timeoutError{}}, want: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := isExpectedCopyError(tt.err)
			if got != tt.want {
				t.Errorf("isExpectedCopyError(%v) = %v, want %v", tt.err, got, tt.want)
			}
		})
	}
}

type timeoutError struct{}

func (e *timeoutError) Error() string   { return "i/o timeout" }
func (e *timeoutError) Timeout() bool   { return true }
func (e *timeoutError) Temporary() bool { return false }

func TestForwardClosesSessionWhenContextIsCancelled(t *testing.T) {
	targetHost, targetPort := startEchoServer(t)

	srcLn, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	t.Cleanup(func() { srcLn.Close() })

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		conn, err := srcLn.Accept()
		if err != nil {
			done <- err
			return
		}
		done <- Forward(ctx, conn, targetHost, targetPort)
	}()

	client, err := net.Dial("tcp", srcLn.Addr().String())
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	t.Cleanup(func() { client.Close() })

	if _, err := client.Write([]byte("ping")); err != nil {
		t.Fatalf("write: %v", err)
	}
	buf := make([]byte, 4)
	if _, err := io.ReadFull(client, buf); err != nil {
		t.Fatalf("read echo: %v", err)
	}

	cancel()

	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("Forward returned %v", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("Forward did not return after context cancellation")
	}
	_ = client.SetReadDeadline(time.Now().Add(2 * time.Second))
	if _, err := client.Read(buf); err == nil {
		t.Fatal("expected the client connection to be closed")
	}
}
