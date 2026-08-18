package tailscale

import (
	"context"
	"net"
	"sync/atomic"
	"testing"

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
