package httpserver

import (
	"crypto/subtle"
	"net/http"

	"github.com/lucaswilliameufrasio/tailscale-forwarder/internal/httpserver/handlers"
)

func requireAPIKey(apiKey string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		key := r.Header.Get("X-API-Key")
		if key == "" {
			handlers.WriteError(w, http.StatusUnauthorized, handlers.CodeMissingAPIKey, "missing X-API-Key header")
			return
		}
		if subtle.ConstantTimeCompare([]byte(key), []byte(apiKey)) != 1 {
			handlers.WriteError(w, http.StatusUnauthorized, handlers.CodeInvalidAPIKey, "invalid API key")
			return
		}
		next.ServeHTTP(w, r)
	})
}
