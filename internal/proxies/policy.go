package proxies

import "strings"

// Peer is the Tailscale identity observed on an accepted connection.
type Peer struct {
	User    string
	Node    string
	NodeDNS string
	Tags    []string
}

// Restricted reports whether the service adds an allowlist on top of tailnet ACLs.
func (s Service) Restricted() bool {
	return len(s.AllowUsers) > 0 || len(s.AllowNodes) > 0 || len(s.AllowTags) > 0
}

// Allows reports whether peer may use the service. An empty allowlist allows
// any peer that already passed the tailnet ACL.
func (s Service) Allows(peer Peer) bool {
	if !s.Restricted() {
		return true
	}
	for _, user := range s.AllowUsers {
		if user == peer.User {
			return true
		}
	}
	for _, node := range s.AllowNodes {
		if node == peer.Node || node == peer.NodeDNS || node == strings.TrimSuffix(peer.NodeDNS, ".") {
			return true
		}
	}
	for _, tag := range s.AllowTags {
		for _, have := range peer.Tags {
			if tag == have {
				return true
			}
		}
	}
	return false
}

// RuntimeSession is one live proxied connection.
type RuntimeSession struct {
	PeerUser      string `json:"peer_user,omitempty"`
	PeerNode      string `json:"peer_node,omitempty"`
	BytesSent     int64  `json:"bytes_sent"`
	BytesReceived int64  `json:"bytes_received"`
}

// RuntimeListener is the live view of one source port.
type RuntimeListener struct {
	Name           string           `json:"name"`
	SourcePort     int              `json:"source_port"`
	Protocol       string           `json:"protocol"`
	TargetAddr     string           `json:"target_addr"`
	TargetPort     int              `json:"target_port"`
	HTTPS          bool             `json:"https"`
	ActiveSessions int              `json:"active_sessions"`
	Sessions       []RuntimeSession `json:"sessions"`
}
