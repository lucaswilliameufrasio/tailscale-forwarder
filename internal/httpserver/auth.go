package httpserver

import (
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"net/http"

	"github.com/lucaswilliameufrasio/tailscale-forwarder/internal/httpserver/handlers"
)

// KeyStore holds only the SHA-256 hashes of the accepted API keys, never the
// plaintext keys themselves, and verifies requests against those hashes in
// constant time. Storing hashes means the keys can be rotated by deploying a
// new value without persisting secrets at rest in plaintext.
type KeyStore struct {
	hashes [][]byte
}

// NewKeyStore builds a KeyStore from the plaintext keys. Empty keys are
// ignored. Keys are hashed once at startup and never retained in plaintext.
func NewKeyStore(keys []string) *KeyStore {
	ks := &KeyStore{}
	seen := make(map[string]struct{})
	for _, k := range keys {
		if k == "" {
			continue
		}
		sum := sha256.Sum256([]byte(k))
		encoded := hex.EncodeToString(sum[:])
		if _, dup := seen[encoded]; dup {
			continue
		}
		seen[encoded] = struct{}{}
		ks.hashes = append(ks.hashes, sum[:])
	}
	return ks
}

func (ks *KeyStore) valid(key string) bool {
	sum := sha256.Sum256([]byte(key))
	for _, h := range ks.hashes {
		if subtle.ConstantTimeCompare(sum[:], h) == 1 {
			return true
		}
	}
	return false
}

func requireAPIKey(ks *KeyStore, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		key := r.Header.Get("X-API-Key")
		if key == "" {
			handlers.WriteError(w, http.StatusUnauthorized, handlers.CodeMissingAPIKey, "missing X-API-Key header")
			return
		}
		if ks == nil || !ks.valid(key) {
			handlers.WriteError(w, http.StatusUnauthorized, handlers.CodeInvalidAPIKey, "invalid API key")
			return
		}
		next.ServeHTTP(w, r)
	})
}
