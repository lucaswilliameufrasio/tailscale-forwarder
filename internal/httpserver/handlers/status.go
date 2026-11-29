package handlers

import (
	"net/http"

	"github.com/lucaswilliameufrasio/tailscale-forwarder/internal/proxies"
)

// StatusFunc returns the live listeners and their sessions.
type StatusFunc func() []proxies.RuntimeListener

func Status(status StatusFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		listeners := []proxies.RuntimeListener{}
		if status != nil {
			if got := status(); got != nil {
				listeners = got
			}
		}
		WriteJSON(w, http.StatusOK, map[string]any{"listeners": listeners})
	}
}
