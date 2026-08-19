package proxies

import (
	"testing"
)

// FuzzValidateService ensures ValidateService never panics on arbitrary
// input, including malformed hostnames, out-of-range ports, and empty fields.
func FuzzValidateService(f *testing.F) {
	seeds := []struct {
		name, targetAddr string
		source, target   int
	}{
		{"db", "db.internal", 5432, 5432},
		{"", "bad host!", 0, 70000},
		{"a", "10.0.0.1", 1, 1},
		{"-bad", ".leading", -1, 99999},
		{"x", "símbolo.com", 65535, 65535},
	}
	for _, s := range seeds {
		f.Add(s.name, s.targetAddr, s.source, s.target)
	}

	f.Fuzz(func(_ *testing.T, name, targetAddr string, source, target int) {
		svc := Service{
			Name:       name,
			SourcePort: source,
			TargetAddr: targetAddr,
			TargetPort: target,
			Enabled:    true,
		}
		// Must never panic; only the validated error type is expected.
		_ = ValidateService(svc, []int{})
	})
}

// FuzzIsValidHostname ensures hostname validation never panics on arbitrary
// byte input.
func FuzzIsValidHostname(f *testing.F) {
	seeds := []string{
		"db.internal", "web", "a-b.c-d.internal", "db.internal.",
		"", "has space.internal", "símbolo.com", "-leading.internal",
		"trailing-.internal", "consecutive..dots", "10.0.0.1",
	}
	for _, s := range seeds {
		f.Add(s)
	}

	f.Fuzz(func(_ *testing.T, host string) {
		_ = isValidHostname(host)
	})
}
