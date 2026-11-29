package proxies

import "time"

const (
	ProtocolTCP = "tcp"
	ProtocolUDP = "udp"
)

type Service struct {
	ID          string        `json:"id"`
	Name        string        `json:"name"`
	SourcePort  int           `json:"source_port"`
	TargetAddr  string        `json:"target_addr"`
	TargetPort  int           `json:"target_port"`
	Protocol    string        `json:"protocol"`
	HTTPS       bool          `json:"https"`
	Enabled     bool          `json:"enabled"`
	AllowUsers  []string      `json:"allow_users,omitempty"`
	AllowNodes  []string      `json:"allow_nodes,omitempty"`
	AllowTags   []string      `json:"allow_tags,omitempty"`
	MaxConns    int           `json:"max_conns,omitempty"`
	IdleTimeout time.Duration `json:"-"`
	IdleSeconds int           `json:"idle_timeout_seconds,omitempty"`
	CreatedAt   time.Time     `json:"created_at"`
	UpdatedAt   time.Time     `json:"updated_at"`
}

// Normalize fills defaults that callers and stored rows may omit.
func (s *Service) Normalize() {
	if s.Protocol == "" {
		s.Protocol = ProtocolTCP
	}
	if s.IdleTimeout == 0 && s.IdleSeconds > 0 {
		s.IdleTimeout = time.Duration(s.IdleSeconds) * time.Second
	}
	if s.IdleTimeout > 0 {
		s.IdleSeconds = int(s.IdleTimeout / time.Second)
	}
}

// EffectiveIdle returns the service idle timeout, or fallback when unset.
func (s Service) EffectiveIdle(fallback time.Duration) time.Duration {
	if s.IdleTimeout > 0 {
		return s.IdleTimeout
	}
	return fallback
}

// EffectiveMaxConns returns the service connection cap, or fallback when unset.
func (s Service) EffectiveMaxConns(fallback int) int {
	if s.MaxConns > 0 {
		return s.MaxConns
	}
	if fallback > 0 {
		return fallback
	}
	return 512
}
