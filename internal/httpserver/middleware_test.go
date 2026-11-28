package httpserver

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestWithRequestIDKeepsSafeAndReplacesUnsafeIDs(t *testing.T) {
	h := withRequestID(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))

	cases := map[string]bool{
		"abc-123_DEF.9":         true,
		"line1 line2":           false,
		"a\\nb":                 false,
		strings.Repeat("a", 65): false,
		"<script>":              false,
	}
	for in, keep := range cases {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.Header.Set(requestIDHeader, in)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		got := rec.Header().Get(requestIDHeader)
		if keep && got != in {
			t.Fatalf("%q: expected kept, got %q", in, got)
		}
		if !keep && (got == in || got == "") {
			t.Fatalf("%q: expected replaced, got %q", in, got)
		}
	}
}
