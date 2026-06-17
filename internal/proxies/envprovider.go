package proxies

import (
	"context"
	"fmt"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/caarlos0/env/v11"
)

type mappingEnv struct {
	SourcePort int
	TargetAddr string
	TargetPort int
	HTTPS      bool
}

type EnvProvider struct {
	mappings []Service
}

func NewEnvProvider() (*EnvProvider, error) {
	var cfg struct {
		TSHostname string `env:"TS_HOSTNAME,required"`
		TSAuthKey  string `env:"TS_AUTHKEY,required"`
	}

	if err := env.Parse(&cfg); err != nil {
		return nil, fmt.Errorf("parse env: %w", err)
	}

	mappings, err := parseConnectionMappings("CONNECTION_MAPPING_", os.Environ())
	if err != nil {
		return nil, err
	}

	services := make([]Service, 0, len(mappings))
	for _, m := range mappings {
		services = append(services, Service{
			ID:         fmt.Sprintf("env-%d", m.SourcePort),
			Name:       fmt.Sprintf("env-%d", m.SourcePort),
			SourcePort: m.SourcePort,
			TargetAddr: m.TargetAddr,
			TargetPort: m.TargetPort,
			HTTPS:      m.HTTPS,
			Enabled:    true,
			CreatedAt:  time.Time{},
			UpdatedAt:  time.Time{},
		})
	}

	return &EnvProvider{mappings: services}, nil
}

func (p *EnvProvider) List(_ context.Context) ([]Service, error) {
	out := make([]Service, len(p.mappings))
	copy(out, p.mappings)
	return out, nil
}

func (p *EnvProvider) Get(_ context.Context, id string) (Service, error) {
	for _, s := range p.mappings {
		if s.ID == id {
			return s, nil
		}
	}
	return Service{}, fmt.Errorf("service %q not found", id)
}

func (p *EnvProvider) Create(_ context.Context, _ Service) (Service, error) {
	return Service{}, fmt.Errorf("cannot manage services via API in env mode")
}

func (p *EnvProvider) Update(_ context.Context, _ Service) (Service, error) {
	return Service{}, fmt.Errorf("cannot manage services via API in env mode")
}

func (p *EnvProvider) Delete(_ context.Context, _ string) error {
	return fmt.Errorf("cannot manage services via API in env mode")
}

func parseConnectionMappings(prefix string, env []string) ([]mappingEnv, error) {
	var mappings []mappingEnv

	for _, envVar := range env {
		kv := strings.SplitN(envVar, "=", 2)

		if len(kv) != 2 {
			continue
		}

		if !strings.HasPrefix(kv[0], prefix) {
			continue
		}

		mapping, err := parseConnectionMapping(kv[1])
		if err != nil {
			return nil, err
		}

		mappings = append(mappings, mapping)
	}

	if len(mappings) == 0 {
		return nil, fmt.Errorf("%w: no %s[n] mappings found", errInvalidConnectionMapping, prefix)
	}

	sourcePorts := []int{}

	for _, mapping := range mappings {
		if slices.Contains(sourcePorts, mapping.SourcePort) {
			return nil, fmt.Errorf("%w: %d", errDuplicateSourcePort, mapping.SourcePort)
		}

		sourcePorts = append(sourcePorts, mapping.SourcePort)
	}

	return mappings, nil
}

func parseConnectionMapping(value string) (mappingEnv, error) {
	original := value
	https := false

	end := 0
	for end < len(value) && isASCIILetter(value[end]) {
		end++
	}

	if end > 0 && end < len(value) && value[end] == ':' {
		candidate := value[end+1:]
		if strings.EqualFold(value[:end], "https") {
			https = true
			value = candidate
		} else if strings.Count(candidate, ":") == 2 {
			value = candidate
		}
	}

	parts := strings.Split(value, ":")

	if len(parts) != 3 {
		return mappingEnv{}, fmt.Errorf("%w: %s (expected [https:]<source_port>:<target_host>:<target_port>)", errInvalidConnectionMapping, original)
	}

	sourcePort, err := strconv.Atoi(parts[0])
	if err != nil {
		return mappingEnv{}, fmt.Errorf("%w: %s", errInvalidSourcePort, parts[0])
	}
	if sourcePort < minPort || sourcePort > maxPort {
		return mappingEnv{}, fmt.Errorf("invalid source port: %w: %d", errPortOutOfRange, sourcePort)
	}

	targetPort, err := strconv.Atoi(parts[2])
	if err != nil {
		return mappingEnv{}, fmt.Errorf("%w: %s", errInvalidTargetPort, parts[2])
	}
	if targetPort < minPort || targetPort > maxPort {
		return mappingEnv{}, fmt.Errorf("invalid target port: %w: %d", errPortOutOfRange, targetPort)
	}

	return mappingEnv{
		SourcePort: sourcePort,
		TargetAddr: parts[1],
		TargetPort: targetPort,
		HTTPS:      https,
	}, nil
}

func isASCIILetter(c byte) bool {
	return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
}
