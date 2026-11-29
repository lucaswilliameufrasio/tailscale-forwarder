package modversion

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func TestGolangXNetFixesHTMLDoS(t *testing.T) {
	version := moduleVersion(t, "golang.org/x/net")
	if !versionAtLeast(version, 0, 62, 0) {
		t.Fatalf("golang.org/x/net %s is below v0.62.0, which fixes CVE-2026-78661", version)
	}
}

func TestVersionAtLeast(t *testing.T) {
	cases := []struct {
		version string
		want    bool
	}{
		{version: "v0.61.0", want: false},
		{version: "v0.62.0-rc.1", want: false},
		{version: "v0.62.0", want: true},
		{version: "v0.63.0", want: true},
		{version: "v1.0.0", want: true},
		{version: "not-a-version", want: false},
	}
	for _, tt := range cases {
		t.Run(tt.version, func(t *testing.T) {
			if got := versionAtLeast(tt.version, 0, 62, 0); got != tt.want {
				t.Fatalf("versionAtLeast(%q) = %v, want %v", tt.version, got, tt.want)
			}
		})
	}
}

func moduleVersion(t *testing.T, modulePath string) string {
	t.Helper()
	contents, err := os.ReadFile(moduleFile(t))
	if err != nil {
		t.Fatalf("read go.mod: %v", err)
	}
	for _, line := range strings.Split(string(contents), "\n") {
		fields := strings.Fields(line)
		if len(fields) >= 2 && fields[0] == modulePath {
			return fields[1]
		}
		if len(fields) >= 3 && fields[0] == "require" && fields[1] == modulePath {
			return fields[2]
		}
	}
	t.Fatalf("%s is not required by go.mod", modulePath)
	return ""
}

func moduleFile(t *testing.T) string {
	t.Helper()
	directory, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}
	for {
		candidate := filepath.Join(directory, "go.mod")
		info, err := os.Stat(candidate)
		if err == nil && !info.IsDir() {
			return candidate
		}
		parent := filepath.Dir(directory)
		if parent == directory {
			t.Fatal("go.mod not found")
		}
		directory = parent
	}
}

func versionAtLeast(version string, major int, minor int, patch int) bool {
	raw := strings.TrimPrefix(version, "v")
	core, _, prerelease := strings.Cut(raw, "-")
	core, _, _ = strings.Cut(core, "+")
	parts := strings.Split(core, ".")
	numbers := []int{0, 0, 0}
	limit := len(parts)
	if limit > 3 {
		limit = 3
	}
	for i := 0; i < limit; i++ {
		number, err := strconv.Atoi(parts[i])
		if err != nil {
			return false
		}
		numbers[i] = number
	}
	if numbers[0] != major {
		return numbers[0] > major
	}
	if numbers[1] != minor {
		return numbers[1] > minor
	}
	if numbers[2] != patch {
		return numbers[2] > patch
	}
	return !prerelease
}
