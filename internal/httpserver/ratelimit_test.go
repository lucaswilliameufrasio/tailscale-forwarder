package httpserver

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestRateLimitAllowsBurstThenRejects(t *testing.T) {
	ok := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	// burst=3, refill 0.1 token/s -> only the first 3 are allowed back to back.
	h := rateLimit(0.1, 3, ok)

	for i := 0; i < 3; i++ {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/", nil))
		if w.Code != http.StatusOK {
			t.Fatalf("request %d: expected 200, got %d", i+1, w.Code)
		}
	}

	// 4th within the same second is rate limited.
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/", nil))
	if w.Code != http.StatusTooManyRequests {
		t.Fatalf("expected 429, got %d", w.Code)
	}
	if got := w.Header().Get("Retry-After"); got == "" {
		t.Fatal("expected Retry-After header on rate limit response")
	}
}

func TestRateLimitIsPerClientIP(t *testing.T) {
	ok := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	// burst=1: each IP gets its own bucket.
	h := rateLimit(1, 1, ok)

	reqA := httptest.NewRequest(http.MethodGet, "/", nil)
	reqA.RemoteAddr = "10.0.0.1:1234"
	reqB := httptest.NewRequest(http.MethodGet, "/", nil)
	reqB.RemoteAddr = "10.0.0.2:1234"

	// Both IPs can make their first request.
	for _, req := range []*http.Request{reqA, reqB} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		if w.Code != http.StatusOK {
			t.Fatalf("expected 200 for first request from %s, got %d", req.RemoteAddr, w.Code)
		}
	}

	// Second request from the same IP is limited, but a new IP is not.
	wA2 := httptest.NewRecorder()
	h.ServeHTTP(wA2, reqA)
	if wA2.Code != http.StatusTooManyRequests {
		t.Fatalf("expected 429 for repeat IP, got %d", wA2.Code)
	}

	reqC := httptest.NewRequest(http.MethodGet, "/", nil)
	reqC.RemoteAddr = "10.0.0.3:1234"
	wC := httptest.NewRecorder()
	h.ServeHTTP(wC, reqC)
	if wC.Code != http.StatusOK {
		t.Fatalf("expected 200 for fresh IP, got %d", wC.Code)
	}
}
