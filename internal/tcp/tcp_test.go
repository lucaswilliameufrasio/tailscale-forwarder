package tcp

import (
	"net"
	"testing"
)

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
