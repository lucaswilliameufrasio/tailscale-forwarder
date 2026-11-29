package proxies

import "testing"

func TestServiceAllows(t *testing.T) {
	open := Service{}
	if !open.Allows(Peer{User: "anyone@example.com"}) {
		t.Fatal("empty allowlist should allow any peer")
	}

	restricted := Service{
		AllowUsers: []string{"db@example.com"},
		AllowNodes: []string{"laptop"},
		AllowTags:  []string{"tag:db"},
	}
	if !restricted.Restricted() {
		t.Fatal("expected restricted service")
	}
	cases := []struct {
		name string
		peer Peer
		want bool
	}{
		{name: "user", peer: Peer{User: "db@example.com"}, want: true},
		{name: "node", peer: Peer{Node: "laptop"}, want: true},
		{name: "short node only", peer: Peer{NodeDNS: "laptop.tailnet.ts.net."}, want: false},
		{name: "tag", peer: Peer{Tags: []string{"tag:db"}}, want: true},
		{name: "other", peer: Peer{User: "other@example.com", Node: "phone", Tags: []string{"tag:web"}}, want: false},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			if got := restricted.Allows(tt.peer); got != tt.want {
				t.Fatalf("Allows = %v, want %v", got, tt.want)
			}
		})
	}

	fqdn := Service{AllowNodes: []string{"laptop.tailnet.ts.net"}}
	if !fqdn.Allows(Peer{NodeDNS: "laptop.tailnet.ts.net."}) {
		t.Fatal("expected a trailing dot on the node DNS name to still match")
	}
}
