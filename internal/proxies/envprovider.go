package proxies

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
)

type mappingEnv struct {
	SourcePort  int
	TargetAddr  string
	TargetPort  int
	Protocol    string
	HTTPS       bool
	AllowUsers  []string
	AllowNodes  []string
	AllowTags   []string
	MaxConns    int
	IdleTimeout time.Duration
}

type EnvProvider struct {
	mu       sync.RWMutex
	mappings []Service
	file     string
}

func NewEnvProvider() (*EnvProvider, error) {
	return NewEnvProviderFrom("", os.Environ())
}

// NewEnvProviderFrom loads mappings from file when path is set, otherwise from environ.
func NewEnvProviderFrom(path string, environ []string) (*EnvProvider, error) {
	provider := &EnvProvider{file: path}
	if err := provider.load(environ); err != nil {
		return nil, err
	}
	return provider, nil
}

// Reload re-reads MAPPINGS_FILE when configured, otherwise the process environment.
func (p *EnvProvider) Reload() error {
	return p.load(os.Environ())
}

func (p *EnvProvider) load(environ []string) error {
	source := environ
	if p.file != "" {
		lines, err := readMappingFile(p.file)
		if err != nil {
			return err
		}
		source = lines
	}
	services, err := servicesFromEnv(source)
	if err != nil {
		return err
	}
	p.mu.Lock()
	p.mappings = services
	p.mu.Unlock()
	return nil
}

func (p *EnvProvider) List(_ context.Context) ([]Service, error) {
	p.mu.RLock()
	defer p.mu.RUnlock()
	out := make([]Service, len(p.mappings))
	copy(out, p.mappings)
	return out, nil
}

func (p *EnvProvider) Get(_ context.Context, id string) (Service, error) {
	p.mu.RLock()
	defer p.mu.RUnlock()
	for _, s := range p.mappings {
		if s.ID == id {
			return s, nil
		}
	}
	return Service{}, fmt.Errorf("service %q: %w", id, ErrNotFound)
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

func readMappingFile(path string) ([]string, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open mappings file: %w", err)
	}
	defer file.Close()

	var lines []string
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		lines = append(lines, line)
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("read mappings file: %w", err)
	}
	return lines, nil
}

func servicesFromEnv(env []string) ([]Service, error) {
	mappings, err := parseConnectionMappings("CONNECTION_MAPPING_", env)
	if err != nil {
		return nil, err
	}
	if err := applyConnectionPolicy(mappings, env); err != nil {
		return nil, err
	}

	services := make([]Service, 0, len(mappings))
	var others []Service
	for _, m := range mappings {
		service := Service{
			ID:          fmt.Sprintf("env-%d", m.SourcePort),
			Name:        fmt.Sprintf("env-%d", m.SourcePort),
			SourcePort:  m.SourcePort,
			TargetAddr:  m.TargetAddr,
			TargetPort:  m.TargetPort,
			Protocol:    m.Protocol,
			HTTPS:       m.HTTPS,
			Enabled:     true,
			AllowUsers:  m.AllowUsers,
			AllowNodes:  m.AllowNodes,
			AllowTags:   m.AllowTags,
			MaxConns:    m.MaxConns,
			IdleTimeout: m.IdleTimeout,
		}
		service.Normalize()
		if err := ValidateService(service, others); err != nil {
			return nil, fmt.Errorf("connection mapping %d: %w", m.SourcePort, err)
		}
		others = append(others, service)
		services = append(services, service)
	}
	return services, nil
}

func parseConnectionMappings(prefix string, env []string) ([]*mappingEnv, error) {
	var mappings []*mappingEnv
	for _, envVar := range env {
		key, value, ok := strings.Cut(envVar, "=")
		if !ok || !strings.HasPrefix(key, prefix) {
			continue
		}
		mapping, err := parseConnectionMapping(value)
		if err != nil {
			return nil, err
		}
		mappings = append(mappings, mapping)
	}
	if len(mappings) == 0 {
		return nil, fmt.Errorf("%w: no %s[n] mappings found", errInvalidConnectionMapping, prefix)
	}
	seen := map[int]struct{}{}
	for _, mapping := range mappings {
		if _, exists := seen[mapping.SourcePort]; exists {
			return nil, fmt.Errorf("%w: %d", errDuplicateSourcePort, mapping.SourcePort)
		}
		seen[mapping.SourcePort] = struct{}{}
	}
	return mappings, nil
}

func applyConnectionPolicy(mappings []*mappingEnv, env []string) error {
	byPort := map[int]*mappingEnv{}
	for _, mapping := range mappings {
		byPort[mapping.SourcePort] = mapping
	}
	for _, envVar := range env {
		key, value, ok := strings.Cut(envVar, "=")
		if !ok {
			continue
		}
		var prefix string
		switch {
		case strings.HasPrefix(key, "CONNECTION_ALLOW_"):
			prefix = "CONNECTION_ALLOW_"
		case strings.HasPrefix(key, "CONNECTION_LIMIT_"):
			prefix = "CONNECTION_LIMIT_"
		case strings.HasPrefix(key, "CONNECTION_IDLE_"):
			prefix = "CONNECTION_IDLE_"
		default:
			continue
		}
		port, err := strconv.Atoi(strings.TrimPrefix(key, prefix))
		if err != nil {
			return fmt.Errorf("%s: %w", key, errInvalidSourcePort)
		}
		mapping, found := byPort[port]
		if !found {
			return fmt.Errorf("%s: no connection mapping for source port %d", key, port)
		}
		switch prefix {
		case "CONNECTION_ALLOW_":
			users, nodes, tags, err := parseAllowList(value)
			if err != nil {
				return fmt.Errorf("%s: %w", key, err)
			}
			mapping.AllowUsers = users
			mapping.AllowNodes = nodes
			mapping.AllowTags = tags
		case "CONNECTION_LIMIT_":
			limit, err := strconv.Atoi(value)
			if err != nil || limit < 0 {
				return fmt.Errorf("%s: max connections must be zero or positive", key)
			}
			mapping.MaxConns = limit
		case "CONNECTION_IDLE_":
			idle, err := time.ParseDuration(value)
			if err != nil || idle < 0 {
				return fmt.Errorf("%s: idle timeout must be a valid duration", key)
			}
			mapping.IdleTimeout = idle
		}
	}
	return nil
}

func parseAllowList(value string) (users, nodes, tags []string, err error) {
	if strings.TrimSpace(value) == "" {
		return nil, nil, nil, nil
	}
	for _, part := range strings.Split(value, ",") {
		item := strings.TrimSpace(part)
		if item == "" {
			continue
		}
		kind, rest, ok := strings.Cut(item, ":")
		if !ok || rest == "" {
			return nil, nil, nil, fmt.Errorf("%w: %q", errInvalidConnectionMapping, item)
		}
		switch strings.ToLower(kind) {
		case "user":
			users = append(users, rest)
		case "node":
			nodes = append(nodes, rest)
		case "tag":
			if strings.HasPrefix(rest, "tag:") {
				tags = append(tags, rest)
			} else {
				tags = append(tags, "tag:"+rest)
			}
		default:
			return nil, nil, nil, fmt.Errorf("%w: %q", errInvalidConnectionMapping, item)
		}
	}
	return users, nodes, tags, nil
}

func parseConnectionMapping(value string) (*mappingEnv, error) {
	original := value
	https := false
	protocol := ProtocolTCP

	end := 0
	for end < len(value) && isASCIILetter(value[end]) {
		end++
	}

	if end > 0 && end < len(value) && value[end] == ':' {
		word := value[:end]
		candidate := value[end+1:]
		switch strings.ToLower(word) {
		case "https":
			https = true
			value = candidate
		case "udp":
			protocol = ProtocolUDP
			value = candidate
		default:
			return nil, fmt.Errorf("%w: unknown protocol %q", errInvalidConnectionMapping, word)
		}
	}

	parts := strings.Split(value, ":")
	if len(parts) != 3 {
		return nil, fmt.Errorf("%w: %s (expected [udp:|https:]<source_port>:<target_host>:<target_port>)", errInvalidConnectionMapping, original)
	}

	sourcePort, err := strconv.Atoi(parts[0])
	if err != nil {
		return nil, fmt.Errorf("%w: %s", errInvalidSourcePort, parts[0])
	}
	if sourcePort < minPort || sourcePort > maxPort {
		return nil, fmt.Errorf("invalid source port: %w: %d", errPortOutOfRange, sourcePort)
	}

	targetPort, err := strconv.Atoi(parts[2])
	if err != nil {
		return nil, fmt.Errorf("%w: %s", errInvalidTargetPort, parts[2])
	}
	if targetPort < minPort || targetPort > maxPort {
		return nil, fmt.Errorf("invalid target port: %w: %d", errPortOutOfRange, targetPort)
	}

	return &mappingEnv{
		SourcePort: sourcePort,
		TargetAddr: parts[1],
		TargetPort: targetPort,
		Protocol:   protocol,
		HTTPS:      https,
	}, nil
}

func isASCIILetter(c byte) bool {
	return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
}
