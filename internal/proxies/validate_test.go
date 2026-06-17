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
		if err == nil {
			t.Fatal("expected error for empty name")
		}
		if !errors.Is(err, errNameRequired) {
			t.Fatalf("expected errNameRequired, got: %v", err)
		}
	})

	t.Run("source port out of range", func(t *testing.T) {
		s := valid
		s.SourcePort = 0
		err := ValidateService(s, nil)
		if err == nil {
			t.Fatal("expected error for invalid source port")
		}
	})

	t.Run("source port duplicate", func(t *testing.T) {
		err := ValidateService(valid, []int{5432})
		if err == nil {
			t.Fatal("expected error for duplicate source port")
		}
	})

	t.Run("target port out of range", func(t *testing.T) {
		s := valid
		s.TargetPort = 70000
		err := ValidateService(s, nil)
		if err == nil {
			t.Fatal("expected error for invalid target port")
		}
	})

	t.Run("empty target address", func(t *testing.T) {
		s := valid
		s.TargetAddr = ""
		err := ValidateService(s, nil)
		if err == nil {
			t.Fatal("expected error for empty target address")
		}
	})

	t.Run("multiple errors", func(t *testing.T) {
		s := Service{}
		err := ValidateService(s, nil)
		if err == nil {
			t.Fatal("expected multiple errors")
		}
	})

	t.Run("skip existing port check when updating own port", func(t *testing.T) {
		err := ValidateService(valid, []int{})
		if err != nil {
			t.Fatalf("expected no error: %v", err)
		}
	})
}
