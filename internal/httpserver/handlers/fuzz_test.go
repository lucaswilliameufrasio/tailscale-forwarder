package handlers

import (
	"encoding/json"
	"testing"

	"github.com/lucaswilliameufrasio/tailscale-forwarder/internal/proxies"
)

// FuzzDecodeService ensures decoding an arbitrary JSON payload into a
// proxies.Service never panics.
func FuzzDecodeService(f *testing.F) {
	seeds := []string{
		`{"name":"db","source_port":5432,"target_addr":"db.internal","target_port":5432}`,
		`{}`,
		`{"source_port":-1,"target_port":70000}`,
		`not-json`,
		`{"name":123}`,
	}
	for _, s := range seeds {
		f.Add(s)
	}

	f.Fuzz(func(_ *testing.T, data string) {
		var svc proxies.Service
		_ = json.Unmarshal([]byte(data), &svc)
	})
}
