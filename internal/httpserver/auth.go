package httpserver

import (
	"encoding/json"
	"net/http"

	"main/internal/config"
)

type authError struct {
	Error string `json:"error"`
}

func requireAPIKey(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		key := r.Header.Get("X-API-Key")
		if key == "" || key != config.Cfg.APIKey {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusUnauthorized)
			json.NewEncoder(w).Encode(authError{Error: "missing or invalid X-API-Key"})
			return
		}
		next.ServeHTTP(w, r)
	})
}
