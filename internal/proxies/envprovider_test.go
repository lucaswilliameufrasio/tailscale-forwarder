package proxies

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestParseConnectionMapping(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		want    mappingEnv
		wantErr error
	}{
		{
			name:  "plain tcp default",
			input: "5432:db.internal:5432",
			want:  mappingEnv{SourcePort: 5432, TargetAddr: "db.internal", TargetPort: 5432, Protocol: ProtocolTCP},
		},
		{
			name:  "https prefix lowercase",
			input: "https:443:web.internal:8080",
			want:  mappingEnv{SourcePort: 443, TargetAddr: "web.internal", TargetPort: 8080, Protocol: ProtocolTCP, HTTPS: true},
		},
		{
			name:  "https prefix uppercase",
			input: "HTTPS:443:web.internal:8080",
			want:  mappingEnv{SourcePort: 443, TargetAddr: "web.internal", TargetPort: 8080, Protocol: ProtocolTCP, HTTPS: true},
		},
		{
			name:  "https prefix mixed case",
			input: "HtTpS:443:web.internal:8080",
			want:  mappingEnv{SourcePort: 443, TargetAddr: "web.internal", TargetPort: 8080, Protocol: ProtocolTCP, HTTPS: true},
		},
		{
			name:  "short hostname",
			input: "https:443:web:8080",
			want:  mappingEnv{SourcePort: 443, TargetAddr: "web", TargetPort: 8080, Protocol: ProtocolTCP, HTTPS: true},
		},
		{
			name:    "unrecognized protocol",
			input:   "ftp:443:web.internal:8080",
			wantErr: errInvalidConnectionMapping,
		},
		{
			name:  "ipv4 target",
			input: "5432:10.0.0.1:5432",
			want:  mappingEnv{SourcePort: 5432, TargetAddr: "10.0.0.1", TargetPort: 5432, Protocol: ProtocolTCP},
		},
		{
			name:    "missing target entirely",
			input:   "5432",
			wantErr: errInvalidConnectionMapping,
		},
		{
			name:    "missing target port",
			input:   "5432:db.internal",
			wantErr: errInvalidConnectionMapping,
		},
		{
			name:    "missing target port after https prefix",
			input:   "https:443:web.internal",
			wantErr: errInvalidConnectionMapping,
		},
		{
			name:    "non-numeric source port",
			input:   "12a:db.internal:5432",
			wantErr: errInvalidSourcePort,
		},
		{
			name:    "non-numeric target port",
			input:   "5432:db.internal:abc",
			wantErr: errInvalidTargetPort,
		},
		{
			name:    "empty value",
			input:   "",
			wantErr: errInvalidConnectionMapping,
		},
		{
			name:    "extra segment between source and host",
			input:   "8080:http:web.internal:5432",
			wantErr: errInvalidConnectionMapping,
		},
		{
			name:    "trailing colon",
			input:   "5432:host:5432:",
			wantErr: errInvalidConnectionMapping,
		},
		{
			name:  "max valid ports",
			input: "65535:host:65535",
			want:  mappingEnv{SourcePort: 65535, TargetAddr: "host", TargetPort: 65535, Protocol: ProtocolTCP},
		},
		{
			name:  "min valid ports",
			input: "1:host:1",
			want:  mappingEnv{SourcePort: 1, TargetAddr: "host", TargetPort: 1, Protocol: ProtocolTCP},
		},
		{
			name:    "source port zero",
			input:   "0:host:5432",
			wantErr: errPortOutOfRange,
		},
		{
			name:    "source port negative",
			input:   "-1:host:5432",
			wantErr: errPortOutOfRange,
		},
		{
			name:    "source port above 65535",
			input:   "65536:host:5432",
			wantErr: errPortOutOfRange,
		},
		{
			name:    "target port zero",
			input:   "5432:host:0",
			wantErr: errPortOutOfRange,
		},
		{
			name:    "target port above 65535",
			input:   "5432:host:65536",
			wantErr: errPortOutOfRange,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parseConnectionMapping(tt.input)

			if tt.wantErr != nil {
				if !errors.Is(err, tt.wantErr) {
					t.Fatalf("expected error %v, got %v", tt.wantErr, err)
				}
				return
			}

			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			if !reflect.DeepEqual(*got, tt.want) {
				t.Errorf("got %+v, want %+v", *got, tt.want)
			}
		})
	}
}

func TestParseConnectionMappings(t *testing.T) {
	tests := []struct {
		name    string
		env     []string
		wantLen int
		wantErr error
	}{
		{
			name:    "single mapping",
			env:     []string{"CONNECTION_MAPPING_01=5432:db.internal:5432"},
			wantLen: 1,
		},
		{
			name: "multiple mappings",
			env: []string{
				"CONNECTION_MAPPING_01=5432:db.internal:5432",
				"CONNECTION_MAPPING_02=6379:redis.internal:6379",
			},
			wantLen: 2,
		},
		{
			name:    "no mappings",
			env:     []string{"OTHER_VAR=value"},
			wantErr: errInvalidConnectionMapping,
		},
		{
			name: "duplicate source port",
			env: []string{
				"CONNECTION_MAPPING_01=5432:db1.internal:5432",
				"CONNECTION_MAPPING_02=5432:db2.internal:5432",
			},
			wantErr: errDuplicateSourcePort,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parseConnectionMappings("CONNECTION_MAPPING_", tt.env)

			if tt.wantErr != nil {
				if !errors.Is(err, tt.wantErr) {
					t.Fatalf("expected error %v, got %v", tt.wantErr, err)
				}
				return
			}

			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			if len(got) != tt.wantLen {
				t.Errorf("got %d mappings, want %d", len(got), tt.wantLen)
			}
		})
	}
}

func TestEnvProviderRejectsForbiddenTargets(t *testing.T) {
	for _, mapping := range []string{
		"CONNECTION_MAPPING_01=5432:127.0.0.1:5432",
		"CONNECTION_MAPPING_01=5432:localhost:5432",
		"CONNECTION_MAPPING_01=5432:169.254.169.254:80",
	} {
		_, err := NewEnvProviderFrom("", []string{mapping})
		if err == nil {
			t.Fatalf("%s: expected forbidden target to fail", mapping)
		}
	}

	provider, err := NewEnvProviderFrom("", []string{"CONNECTION_MAPPING_01=5432:10.1.2.3:5432"})
	if err != nil {
		t.Fatalf("private target: %v", err)
	}
	services, err := provider.List(t.Context())
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(services) != 1 || services[0].TargetAddr != "10.1.2.3" {
		t.Fatalf("unexpected services: %+v", services)
	}
}

func TestEnvProviderPolicyAndReload(t *testing.T) {
	env := []string{
		"CONNECTION_MAPPING_01=15432:10.1.2.3:5432",
		"CONNECTION_MAPPING_02=udp:15353:10.1.2.4:53",
		"CONNECTION_ALLOW_15432=user:db@example.com,node:laptop,tag:db",
		"CONNECTION_ALLOW_15353=tag:tag:dns",
		"CONNECTION_LIMIT_15432=8",
		"CONNECTION_IDLE_15432=30s",
	}
	provider, err := NewEnvProviderFrom("", env)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	services, err := provider.List(t.Context())
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(services) != 2 {
		t.Fatalf("expected 2 services, got %d", len(services))
	}
	db := services[0]
	if db.SourcePort != 15432 || db.Protocol != ProtocolTCP {
		t.Fatalf("unexpected tcp service: %+v", db)
	}
	if !reflect.DeepEqual(db.AllowUsers, []string{"db@example.com"}) ||
		!reflect.DeepEqual(db.AllowNodes, []string{"laptop"}) ||
		!reflect.DeepEqual(db.AllowTags, []string{"tag:db"}) {
		t.Fatalf("allowlist: %+v", db)
	}
	if db.MaxConns != 8 || db.IdleTimeout.String() != "30s" {
		t.Fatalf("limits: max=%d idle=%s", db.MaxConns, db.IdleTimeout)
	}
	dns := services[1]
	if dns.Protocol != ProtocolUDP || !reflect.DeepEqual(dns.AllowTags, []string{"tag:dns"}) {
		t.Fatalf("udp policy: %+v", dns)
	}

	_, err = NewEnvProviderFrom("", []string{
		"CONNECTION_MAPPING_01=15432:10.1.2.3:5432",
		"CONNECTION_LIMIT_9=1",
	})
	if err == nil {
		t.Fatal("expected unknown limit port to fail")
	}

	dir := t.TempDir()
	path := filepath.Join(dir, "mappings.env")
	if err := os.WriteFile(path, []byte("CONNECTION_MAPPING_01=15432:10.1.2.3:5432\n"), 0o600); err != nil {
		t.Fatalf("write mappings: %v", err)
	}
	fileProvider, err := NewEnvProviderFrom(path, nil)
	if err != nil {
		t.Fatalf("file provider: %v", err)
	}
	if err := os.WriteFile(path, []byte("CONNECTION_MAPPING_01=udp:15353:10.1.2.4:53\n"), 0o600); err != nil {
		t.Fatalf("rewrite mappings: %v", err)
	}
	if err := fileProvider.Reload(); err != nil {
		t.Fatalf("reload: %v", err)
	}
	reloaded, err := fileProvider.List(t.Context())
	if err != nil {
		t.Fatalf("list reloaded: %v", err)
	}
	if len(reloaded) != 1 || reloaded[0].Protocol != ProtocolUDP || reloaded[0].SourcePort != 15353 {
		t.Fatalf("reload did not apply: %+v", reloaded)
	}
}
