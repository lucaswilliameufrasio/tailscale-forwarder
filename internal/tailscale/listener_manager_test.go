package tailscale

import (
	"context"
	"errors"
	"io"
	"net"
	"strconv"
	"sync/atomic"
	"testing"
	"time"

	"github.com/lucaswilliameufrasio/tailscale-forwarder/internal/proxies"
)

type fakeTSListener struct {
	net.Listener
	onClose func()
	closed  atomic.Bool
}

func (l *fakeTSListener) Close() error {
	if l.closed.CompareAndSwap(false, true) {
		l.onClose()
	}
	return l.Listener.Close()
}

type fakeTS struct {
	opened int32
	closed int32
}

func newFakeTS() *fakeTS {
	return &fakeTS{}
}

func (f *fakeTS) Listen(_, addr string) (net.Listener, error) {
	l, err := net.Listen("tcp", addr)
	if err != nil {
		return nil, err
	}
	atomic.AddInt32(&f.opened, 1)
	return &fakeTSListener{
		Listener: l,
		onClose: func() {
			atomic.AddInt32(&f.closed, 1)
		},
	}, nil
}

func (f *fakeTS) ListenTLS(network, addr string) (net.Listener, error) {
	return f.Listen(network, addr)
}

func (f *fakeTS) ListenPacket(_, addr string) (net.PacketConn, error) {
	conn, err := net.ListenPacket("udp", addr)
	if err != nil {
		return nil, err
	}
	atomic.AddInt32(&f.opened, 1)
	return &fakePacket{PacketConn: conn, onClose: func() {
		atomic.AddInt32(&f.closed, 1)
	}}, nil
}

type fakePacket struct {
	net.PacketConn
	onClose func()
	closed  atomic.Bool
}

func (p *fakePacket) Close() error {
	if p.closed.CompareAndSwap(false, true) {
		p.onClose()
	}
	return p.PacketConn.Close()
}

func (f *fakeTS) activeCount() int {
	return int(atomic.LoadInt32(&f.opened) - atomic.LoadInt32(&f.closed))
}

func TestReconcileAddListeners(t *testing.T) {
	ts := newFakeTS()
	lm := NewListenerManager(ts)
	defer lm.StopAll(0)

	services := []proxies.Service{
		{Name: "db", SourcePort: 25432, TargetAddr: "db.internal", TargetPort: 5432, Enabled: true},
		{Name: "redis", SourcePort: 26379, TargetAddr: "redis.internal", TargetPort: 6379, Enabled: true},
	}

	ctx := context.Background()
	if err := lm.Reconcile(ctx, services); err != nil {
		t.Fatalf("Reconcile failed: %v", err)
	}

	if n := ts.activeCount(); n != 2 {
		t.Fatalf("expected 2 active listeners, got %d", n)
	}
}

func TestReconcileRemoveListener(t *testing.T) {
	ts := newFakeTS()
	lm := NewListenerManager(ts)
	defer lm.StopAll(0)

	ctx := context.Background()

	services := []proxies.Service{
		{Name: "db", SourcePort: 25432, TargetAddr: "db.internal", TargetPort: 5432, Enabled: true},
		{Name: "redis", SourcePort: 26379, TargetAddr: "redis.internal", TargetPort: 6379, Enabled: true},
	}

	if err := lm.Reconcile(ctx, services); err != nil {
		t.Fatalf("first reconcile failed: %v", err)
	}

	services = []proxies.Service{
		{Name: "db", SourcePort: 25432, TargetAddr: "db.internal", TargetPort: 5432, Enabled: true},
	}

	if err := lm.Reconcile(ctx, services); err != nil {
		t.Fatalf("second reconcile failed: %v", err)
	}

	if n := ts.activeCount(); n != 1 {
		t.Fatalf("expected 1 active listener, got %d", n)
	}
}

func TestReconcileDisabledService(t *testing.T) {
	ts := newFakeTS()
	lm := NewListenerManager(ts)
	defer lm.StopAll(0)

	ctx := context.Background()

	services := []proxies.Service{
		{Name: "db", SourcePort: 25432, TargetAddr: "db.internal", TargetPort: 5432, Enabled: false},
	}

	if err := lm.Reconcile(ctx, services); err != nil {
		t.Fatalf("Reconcile failed: %v", err)
	}

	if n := ts.activeCount(); n != 0 {
		t.Fatalf("expected 0 active listeners for disabled service, got %d", n)
	}
}

func TestReconcileUpdateListener(t *testing.T) {
	ts := newFakeTS()
	lm := NewListenerManager(ts)
	defer lm.StopAll(0)

	ctx := context.Background()

	services := []proxies.Service{
		{Name: "db", SourcePort: 25432, TargetAddr: "db.internal", TargetPort: 5432, Enabled: true},
	}

	if err := lm.Reconcile(ctx, services); err != nil {
		t.Fatalf("first reconcile failed: %v", err)
	}

	services = []proxies.Service{
		{Name: "db", SourcePort: 25432, TargetAddr: "db2.internal", TargetPort: 5432, Enabled: true},
	}

	if err := lm.Reconcile(ctx, services); err != nil {
		t.Fatalf("second reconcile failed: %v", err)
	}

	if n := ts.activeCount(); n != 1 {
		t.Fatalf("expected 1 active listener after update, got %d", n)
	}
}

func TestReconcileDuplicatePort(t *testing.T) {
	ts := newFakeTS()
	lm := NewListenerManager(ts)
	defer lm.StopAll(0)

	ctx := context.Background()

	services := []proxies.Service{
		{Name: "db", SourcePort: 25432, TargetAddr: "db.internal", TargetPort: 5432, Enabled: true},
		{Name: "db2", SourcePort: 25432, TargetAddr: "db2.internal", TargetPort: 5432, Enabled: true},
	}

	if err := lm.Reconcile(ctx, services); err != nil {
		t.Fatalf("Reconcile with duplicate port should succeed (last wins): %v", err)
	}

	if n := ts.activeCount(); n != 1 {
		t.Fatalf("expected 1 active listener for duplicate port, got %d", n)
	}
}

func TestReconcileNoChange(t *testing.T) {
	ts := newFakeTS()
	lm := NewListenerManager(ts)
	defer lm.StopAll(0)

	ctx := context.Background()

	services := []proxies.Service{
		{Name: "db", SourcePort: 25432, TargetAddr: "db.internal", TargetPort: 5432, Enabled: true},
	}

	if err := lm.Reconcile(ctx, services); err != nil {
		t.Fatalf("first reconcile failed: %v", err)
	}

	if err := lm.Reconcile(ctx, services); err != nil {
		t.Fatalf("second reconcile (no change) failed: %v", err)
	}

	if n := ts.activeCount(); n != 1 {
		t.Fatalf("expected 1 active listener after no-op reconcile, got %d", n)
	}
}

type failingTS struct {
	*fakeTS
	failAddr string
}

func (f *failingTS) Listen(network, addr string) (net.Listener, error) {
	if addr == f.failAddr {
		return nil, errors.New("listen failed")
	}
	return f.fakeTS.Listen(network, addr)
}

func (f *failingTS) ListenTLS(network, addr string) (net.Listener, error) {
	return f.Listen(network, addr)
}

func TestReconcileContinuesAfterListenFailure(t *testing.T) {
	base := newFakeTS()
	ts := &failingTS{fakeTS: base}
	lm := NewListenerManager(ts)
	defer lm.StopAll(time.Second)

	ctx := context.Background()
	initial := []proxies.Service{
		{Name: "db", SourcePort: 35432, TargetAddr: "10.1.2.3", TargetPort: 5432, Protocol: proxies.ProtocolTCP, Enabled: true},
		{Name: "redis", SourcePort: 36379, TargetAddr: "10.1.2.4", TargetPort: 6379, Protocol: proxies.ProtocolTCP, Enabled: true},
	}
	if err := lm.Reconcile(ctx, initial); err != nil {
		t.Fatalf("initial reconcile: %v", err)
	}

	ts.failAddr = ":35432"
	next := []proxies.Service{
		{Name: "db", SourcePort: 35432, TargetAddr: "10.1.2.9", TargetPort: 5432, Protocol: proxies.ProtocolTCP, Enabled: true},
	}
	err := lm.Reconcile(ctx, next)
	if err == nil {
		t.Fatal("expected the replacement listen to fail")
	}
	if base.activeCount() != 0 {
		t.Fatalf("expected the failed port and the removed port to be closed, active=%d", base.activeCount())
	}
}

func TestAuthorizeFailClosed(t *testing.T) {
	lm := NewListenerManager(newFakeTS())
	restricted := proxies.Service{Name: "db", SourcePort: 1, AllowUsers: []string{"db@example.com"}}
	if _, ok := lm.authorize(context.Background(), "100.64.0.2:1", restricted); ok {
		t.Fatal("restricted service without a resolver must fail closed")
	}

	lm.SetPeerResolver(func(context.Context, string) (proxies.Peer, error) {
		return proxies.Peer{}, errors.New("whois down")
	})
	if _, ok := lm.authorize(context.Background(), "100.64.0.2:1", restricted); ok {
		t.Fatal("restricted service must fail closed when lookup fails")
	}
	open := proxies.Service{Name: "web", SourcePort: 2}
	if _, ok := lm.authorize(context.Background(), "100.64.0.2:1", open); !ok {
		t.Fatal("unrestricted service should stay open when lookup fails")
	}

	lm.SetPeerResolver(func(context.Context, string) (proxies.Peer, error) {
		return proxies.Peer{User: "other@example.com"}, nil
	})
	if _, ok := lm.authorize(context.Background(), "100.64.0.2:1", restricted); ok {
		t.Fatal("peer outside the allowlist must be rejected")
	}
	lm.SetPeerResolver(func(context.Context, string) (proxies.Peer, error) {
		return proxies.Peer{User: "db@example.com", Node: "laptop"}, nil
	})
	peer, ok := lm.authorize(context.Background(), "100.64.0.2:1", restricted)
	if !ok || peer.User != "db@example.com" {
		t.Fatalf("expected the allowed peer, ok=%v peer=%+v", ok, peer)
	}
}

func TestTCPAllowlistAndUDPForward(t *testing.T) {
	target, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("target listen: %v", err)
	}
	defer target.Close()
	go func() {
		conn, acceptErr := target.Accept()
		if acceptErr != nil {
			return
		}
		defer conn.Close()
		_, _ = io.Copy(conn, conn)
	}()

	sourcePort := freePort(t)
	targetPort := target.Addr().(*net.TCPAddr).Port
	ts := newFakeTS()
	lm := NewListenerManager(ts)
	defer lm.StopAll(2 * time.Second)
	lm.SetPeerResolver(func(context.Context, string) (proxies.Peer, error) {
		return proxies.Peer{User: "db@example.com", Node: "laptop"}, nil
	})

	ctx := context.Background()
	allowed := proxies.Service{
		Name:       "db",
		SourcePort: sourcePort,
		TargetAddr: "127.0.0.1",
		TargetPort: targetPort,
		Protocol:   proxies.ProtocolTCP,
		Enabled:    true,
		AllowUsers: []string{"db@example.com"},
	}
	if err := lm.Reconcile(ctx, []proxies.Service{allowed}); err != nil {
		t.Fatalf("reconcile allowed: %v", err)
	}

	client, err := net.Dial("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(sourcePort)))
	if err != nil {
		t.Fatalf("dial source: %v", err)
	}
	defer client.Close()
	if _, err := client.Write([]byte("ping")); err != nil {
		t.Fatalf("write: %v", err)
	}
	_ = client.SetReadDeadline(time.Now().Add(2 * time.Second))
	buf := make([]byte, 4)
	if _, err := io.ReadFull(client, buf); err != nil {
		t.Fatalf("read echo: %v", err)
	}
	if string(buf) != "ping" {
		t.Fatalf("echo %q", buf)
	}

	deniedPort := freePort(t)
	denied := allowed
	denied.Name = "other"
	denied.SourcePort = deniedPort
	denied.AllowUsers = []string{"nope@example.com"}
	if err := lm.Reconcile(ctx, []proxies.Service{denied}); err != nil {
		t.Fatalf("reconcile denied: %v", err)
	}
	deniedClient, err := net.Dial("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(deniedPort)))
	if err != nil {
		t.Fatalf("dial denied: %v", err)
	}
	defer deniedClient.Close()
	_ = deniedClient.SetReadDeadline(time.Now().Add(time.Second))
	if _, err := deniedClient.Read(buf); err == nil {
		t.Fatal("expected the denied connection to close")
	}

	echo, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("udp echo: %v", err)
	}
	defer echo.Close()
	go func() {
		packet := make([]byte, 64)
		n, addr, readErr := echo.ReadFrom(packet)
		if readErr != nil {
			return
		}
		_, _ = echo.WriteTo(packet[:n], addr)
	}()
	udpPort := freePort(t)
	udpTarget := echo.LocalAddr().(*net.UDPAddr).Port
	udpService := proxies.Service{
		Name:       "dns",
		SourcePort: udpPort,
		TargetAddr: "127.0.0.1",
		TargetPort: udpTarget,
		Protocol:   proxies.ProtocolUDP,
		Enabled:    true,
	}
	if err := lm.Reconcile(ctx, []proxies.Service{udpService}); err != nil {
		t.Fatalf("reconcile udp: %v", err)
	}
	udpClient, err := net.Dial("udp", net.JoinHostPort("127.0.0.1", strconv.Itoa(udpPort)))
	if err != nil {
		t.Fatalf("dial udp: %v", err)
	}
	defer udpClient.Close()
	if _, err := udpClient.Write([]byte("pong")); err != nil {
		t.Fatalf("udp write: %v", err)
	}
	_ = udpClient.SetReadDeadline(time.Now().Add(2 * time.Second))
	udpBuf := make([]byte, 4)
	n, err := udpClient.Read(udpBuf)
	if err != nil {
		t.Fatalf("udp read: %v", err)
	}
	if string(udpBuf[:n]) != "pong" {
		t.Fatalf("udp echo %q", udpBuf[:n])
	}

	snap := lm.Snapshot()
	if len(snap) != 1 || snap[0].Protocol != proxies.ProtocolUDP || snap[0].Name != "dns" {
		t.Fatalf("snapshot: %+v", snap)
	}
}

func freePort(t *testing.T) int {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("free port: %v", err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	if err := ln.Close(); err != nil {
		t.Fatalf("close free port: %v", err)
	}
	return port
}
