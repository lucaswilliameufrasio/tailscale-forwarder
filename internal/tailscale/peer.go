package tailscale

import (
	"context"
	"fmt"

	"github.com/lucaswilliameufrasio/tailscale-forwarder/internal/proxies"
)

// NewPeerResolver identifies connections through the node's local API.
func NewPeerResolver(ts Backend) PeerResolver {
	return func(ctx context.Context, remoteAddr string) (proxies.Peer, error) {
		client, err := ts.LocalClient()
		if err != nil {
			return proxies.Peer{}, fmt.Errorf("local client: %w", err)
		}
		who, err := client.WhoIs(ctx, remoteAddr)
		if err != nil {
			return proxies.Peer{}, fmt.Errorf("whois: %w", err)
		}
		peer := proxies.Peer{}
		if who == nil {
			return peer, nil
		}
		if who.UserProfile != nil {
			peer.User = who.UserProfile.LoginName
		}
		if who.Node != nil {
			peer.Node = who.Node.ComputedName
			peer.NodeDNS = who.Node.Name
			peer.Tags = append([]string{}, who.Node.Tags...)
		}
		return peer, nil
	}
}
