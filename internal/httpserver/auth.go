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
// constant time. Each hash carries a non-sensitive id (a short prefix of the
// hash) used for auditing which key authenticated a request without exposing
// the secret. Storing hashes means the keys can be rotated by deploying a new
// value without persisting secrets at rest in plaintext.
type KeyStore struct {
	keys []keyEntry
}

type keyEntry struct {
	hash []byte
	id   string
}

// keyIDLen is the number of hex chars of the hash exposed as the key id. It
// is enough to distinguish keys for auditing while not revealing the key.
const keyIDLen = 12

// NewKeyStore builds a KeyStore from the plaintext keys. Empty keys are
// ignored and duplicates are dropped. Keys are hashed once at startup and
// never retained in plaintext.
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
		ks.keys = append(ks.keys, keyEntry{hash: sum[:], id: encoded[:keyIDLen]})
	}
	return ks
}

// lookup returns the id of the first stored key whose hash matches key, or an
// empty string if no key matches.
// HasKeys reports whether any credential is configured.
func (ks *KeyStore) HasKeys() bool {
	return ks != nil && len(ks.keys) > 0
}

func (ks *KeyStore) lookup(key string) string {
	sum := sha256.Sum256([]byte(key))
	for _, e := range ks.keys {
		if subtle.ConstantTimeCompare(sum[:], e.hash) == 1 {
			return e.id
		}
	}
	return ""
}

func requireAPIKey(ks *KeyStore, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		key := r.Header.Get("X-API-Key")
		if key == "" {
			handlers.WriteError(w, http.StatusUnauthorized, handlers.CodeMissingAPIKey, "missing X-API-Key header")
			return
		}
		if ks == nil {
			handlers.WriteError(w, http.StatusUnauthorized, handlers.CodeInvalidAPIKey, "invalid API key")
			return
		}
		id := ks.lookup(key)
		if id == "" {
			handlers.WriteError(w, http.StatusUnauthorized, handlers.CodeInvalidAPIKey, "invalid API key")
			return
		}
		w.Header().Set("X-API-Key-Id", id)
		next.ServeHTTP(w, r)
	})
}
