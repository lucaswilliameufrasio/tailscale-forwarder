package tailscale

import (
	"testing"
	"time"
)

func TestAcceptBackoffGrowsAndIsCapped(t *testing.T) {
	if got := acceptBackoff(1); got != 10*time.Millisecond {
		t.Fatalf("first failure: got %v", got)
	}
	if acceptBackoff(3) <= acceptBackoff(2) {
		t.Fatal("backoff must grow")
	}
	if got := acceptBackoff(1000); got != maxAcceptBackoff {
		t.Fatalf("expected cap %v, got %v", maxAcceptBackoff, got)
	}
}
