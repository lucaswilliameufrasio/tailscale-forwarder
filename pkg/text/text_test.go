package text

import (
	"testing"
)

func TestSanitizeString(t *testing.T) {
	tests := []struct {
		input string
		want  string
	}{
		{input: "Hello World", want: "hello-world"},
		{input: "  spaces  ", want: "spaces"},
		{input: "UPPERCASE", want: "uppercase"},
		{input: "special!@#$%^&*()", want: "special"},
		{input: "a--b", want: "a-b"},
		{input: "---", want: ""},
		{input: "abc123", want: "abc123"},
		{input: "Project Name-Environment-Service", want: "project-name-environment-service"},
	}

	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			got := SanitizeString(tt.input)
			if got != tt.want {
				t.Errorf("SanitizeString(%q) = %q, want %q", tt.input, got, tt.want)
			}
		})
	}
}
