package proxies

import (
	"fmt"
	"net"
	"strings"
)

// FieldError is a single structured validation problem tied to a request field.
type FieldError struct {
	Key     string `json:"key"`
	Message string `json:"message"`
}

// ValidationErrors is the ordered set of validation problems for a payload.
type ValidationErrors []FieldError

func (v ValidationErrors) Error() string {
	msgs := make([]string, 0, len(v))
	for _, fe := range v {
		msgs = append(msgs, fe.Message)
	}
	return strings.Join(msgs, "; ")
}

func ValidateService(s Service, others []Service) error {
	for _, other := range others {
		if other.SourcePort == s.SourcePort {
			return fmt.Errorf("%w: %d", ErrSourcePortInUse, s.SourcePort)
		}
		if other.Name != "" && other.Name == s.Name {
			return fmt.Errorf("%w: %s", ErrNameInUse, s.Name)
		}
	}

	var errs ValidationErrors

	if strings.TrimSpace(s.Name) == "" {
		errs = append(errs, FieldError{Key: "name", Message: "name is required"})
	}

	if s.SourcePort < minPort || s.SourcePort > maxPort {
		errs = append(errs, FieldError{
			Key:     "source_port",
			Message: fmt.Sprintf("source_port must be between %d and %d", minPort, maxPort),
		})
	}

	if s.TargetPort < minPort || s.TargetPort > maxPort {
		errs = append(errs, FieldError{
			Key:     "target_port",
			Message: fmt.Sprintf("target_port must be between %d and %d", minPort, maxPort),
		})
	}

	protocol := s.Protocol
	if protocol == "" {
		protocol = ProtocolTCP
	}
	if protocol != ProtocolTCP && protocol != ProtocolUDP {
		errs = append(errs, FieldError{Key: "protocol", Message: "protocol must be tcp or udp"})
	}
	if s.HTTPS && protocol == ProtocolUDP {
		errs = append(errs, FieldError{Key: "https", Message: "https is only valid for tcp"})
	}
	if s.MaxConns < 0 {
		errs = append(errs, FieldError{Key: "max_conns", Message: "max_conns must be zero or positive"})
	}
	if s.IdleSeconds < 0 {
		errs = append(errs, FieldError{Key: "idle_timeout_seconds", Message: "idle_timeout_seconds must be zero or positive"})
	}

	if strings.TrimSpace(s.TargetAddr) == "" {
		errs = append(errs, FieldError{Key: "target_addr", Message: "target_addr is required"})
	} else if net.ParseIP(s.TargetAddr) == nil && !isValidHostname(s.TargetAddr) {
		errs = append(errs, FieldError{
			Key:     "target_addr",
			Message: fmt.Sprintf("target_addr %q is not a valid IP address or hostname", s.TargetAddr),
		})
	} else if isForbiddenTarget(s.TargetAddr) {
		errs = append(errs, FieldError{
			Key:     "target_addr",
			Message: "target_addr must not be a loopback, unspecified, link-local or multicast address",
		})
	}

	if len(errs) == 0 {
		return nil
	}

	return errs
}

func isValidHostname(host string) bool {
	if len(host) == 0 || len(host) > 253 {
		return false
	}

	trimmed := strings.TrimSuffix(host, ".")
	if trimmed == "" {
		return false
	}

	for _, label := range strings.Split(trimmed, ".") {
		if !isValidHostnameLabel(label) {
			return false
		}
	}

	return true
}

func isValidHostnameLabel(label string) bool {
	if len(label) == 0 || len(label) > 63 {
		return false
	}
	if label[0] == '-' || label[len(label)-1] == '-' {
		return false
	}
	for i := 0; i < len(label); i++ {
		if !isAllowedHostnameLabelChar(label[i]) {
			return false
		}
	}
	return true
}

func isAllowedHostnameLabelChar(c byte) bool {
	return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '-'
}

// isForbiddenTarget reports whether a management-API target would let a key
// holder reach the forwarder's own host (loopback, its management listener) or
// link-local services such as cloud metadata, instead of the intended private
// upstream. Private (RFC 1918 / ULA) ranges stay allowed: they are the purpose
// of the forwarder.
func isForbiddenTarget(host string) bool {
	trimmed := strings.TrimSuffix(strings.ToLower(host), ".")
	if trimmed == "localhost" || strings.HasSuffix(trimmed, ".localhost") {
		return true
	}
	ip := net.ParseIP(trimmed)
	if ip == nil {
		return false
	}
	return ForbiddenIP(ip)
}

// ForbiddenIP reports addresses a forwarded connection must not reach.
// Private ranges stay allowed. Loopback is rejected so a hostname cannot be
// redirected at the forwarder itself or at cloud metadata on link-local.
func ForbiddenIP(ip net.IP) bool {
	if ip == nil {
		return true
	}
	return ip.IsLoopback() || ip.IsUnspecified() || ip.IsLinkLocalUnicast() ||
		ip.IsLinkLocalMulticast() || ip.IsMulticast()
}
