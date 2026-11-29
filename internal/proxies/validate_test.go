package proxies

import (
	"errors"
	"testing"
)

func TestValidateService(t *testing.T) {
	valid := Service{
		Name:       "test-db",
		SourcePort: 5432,
		TargetAddr: "db.internal",
		TargetPort: 5432,
		Enabled:    true,
	}

	t.Run("valid service", func(t *testing.T) {
		err := ValidateService(valid, nil)
		if err != nil {
			t.Fatalf("expected no error, got: %v", err)
		}
	})

	t.Run("missing name", func(t *testing.T) {
		s := valid
		s.Name = ""
		err := ValidateService(s, nil)
		assertFieldError(t, err, "name", "name is required")
	})

	t.Run("source port out of range", func(t *testing.T) {
		s := valid
		s.SourcePort = 0
		err := ValidateService(s, nil)
		assertFieldError(t, err, "source_port", "")
	})

	t.Run("source port duplicate", func(t *testing.T) {
		err := ValidateService(valid, []Service{{Name: "other", SourcePort: 5432}})
		if !errors.Is(err, ErrSourcePortInUse) {
			t.Fatalf("expected ErrSourcePortInUse, got: %v", err)
		}
	})

	t.Run("target port out of range", func(t *testing.T) {
		s := valid
		s.TargetPort = 70000
		err := ValidateService(s, nil)
		assertFieldError(t, err, "target_port", "")
	})

	t.Run("empty target address", func(t *testing.T) {
		s := valid
		s.TargetAddr = ""
		err := ValidateService(s, nil)
		assertFieldError(t, err, "target_addr", "target_addr is required")
	})

	t.Run("invalid target address", func(t *testing.T) {
		s := valid
		s.TargetAddr = "invalid host name!"
		err := ValidateService(s, nil)
		assertFieldError(t, err, "target_addr", "")
	})

	t.Run("multiple errors", func(t *testing.T) {
		err := ValidateService(Service{}, nil)
		var verrs ValidationErrors
		if !errors.As(err, &verrs) {
			t.Fatalf("expected ValidationErrors, got: %v", err)
		}
		if len(verrs) < 3 {
			t.Fatalf("expected at least 3 validation errors, got %d: %v", len(verrs), verrs)
		}
	})

	t.Run("conflict takes precedence over validation", func(t *testing.T) {
		err := ValidateService(Service{Name: "", SourcePort: 5432}, []Service{{SourcePort: 5432}})
		if !errors.Is(err, ErrSourcePortInUse) {
			t.Fatalf("expected ErrSourcePortInUse, got: %v", err)
		}
	})

	t.Run("skip existing port check when updating own port", func(t *testing.T) {
		err := ValidateService(valid, []Service{})
		if err != nil {
			t.Fatalf("expected no error: %v", err)
		}
	})

	t.Run("duplicate name", func(t *testing.T) {
		err := ValidateService(valid, []Service{{Name: valid.Name, SourcePort: 15432}})
		if !errors.Is(err, ErrNameInUse) {
			t.Fatalf("expected ErrNameInUse, got: %v", err)
		}
	})

	t.Run("https on udp", func(t *testing.T) {
		s := valid
		s.Protocol = ProtocolUDP
		s.HTTPS = true
		err := ValidateService(s, nil)
		assertFieldError(t, err, "https", "https is only valid for tcp")
	})

	t.Run("unknown protocol", func(t *testing.T) {
		s := valid
		s.Protocol = "sctp"
		err := ValidateService(s, nil)
		assertFieldError(t, err, "protocol", "protocol must be tcp or udp")
	})
}

func TestIsValidHostname(t *testing.T) {
	tests := []struct {
		host string
		want bool
	}{
		{host: "db.internal", want: true},
		{host: "web", want: true},
		{host: "a-b.c-d.internal", want: true},
		{host: "db.internal.", want: true},
		{host: "10.0.0.1", want: true},
		{host: "", want: false},
		{host: "has space.internal", want: false},
		{host: "símbolo.com", want: false},
		{host: "-leading.internal", want: false},
		{host: "trailing-.internal", want: false},
		{host: "consecutive..dots", want: false},
		{host: ".leading-dot", want: false},
		{host: "under_score.internal", want: false},
		{host: "a", want: true},
	}

	for _, tt := range tests {
		t.Run(tt.host, func(t *testing.T) {
			got := isValidHostname(tt.host)
			if got != tt.want {
				t.Errorf("isValidHostname(%q) = %v, want %v", tt.host, got, tt.want)
			}
		})
	}
}

func assertFieldError(t *testing.T, err error, key, wantMsg string) {
	t.Helper()
	var verrs ValidationErrors
	if !errors.As(err, &verrs) {
		t.Fatalf("expected ValidationErrors, got: %v", err)
	}
	for _, fe := range verrs {
		if fe.Key == key {
			if wantMsg != "" && fe.Message != wantMsg {
				t.Fatalf("expected message %q for key %q, got %q", wantMsg, key, fe.Message)
			}
			return
		}
	}
	t.Fatalf("expected validation error for key %q, got: %v", key, verrs)
}

func TestValidateServiceRejectsForbiddenTargets(t *testing.T) {
	for _, target := range []string{
		"127.0.0.1", "::1", "0.0.0.0", "::", "169.254.169.254", "fe80::1",
		"224.0.0.1", "localhost", "LOCALHOST.", "api.localhost",
	} {
		s := Service{Name: "x", SourcePort: 5432, TargetAddr: target, TargetPort: 5432}
		err := ValidateService(s, nil)
		var ve ValidationErrors
		if !errors.As(err, &ve) {
			t.Fatalf("%q: expected validation errors, got %v", target, err)
		}
	}
	for _, target := range []string{"10.1.2.3", "192.168.0.5", "fd12:3456::1", "db.railway.internal", "example.com"} {
		s := Service{Name: "x", SourcePort: 5432, TargetAddr: target, TargetPort: 5432}
		if err := ValidateService(s, nil); err != nil {
			t.Fatalf("%q: expected allowed, got %v", target, err)
		}
	}
}
