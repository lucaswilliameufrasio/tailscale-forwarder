package tailscale

import (
	"context"
	"fmt"
	"net"
	"sync"
	"time"

	"github.com/lucaswilliameufrasio/tailscale-forwarder/internal/metrics"
	"github.com/lucaswilliameufrasio/tailscale-forwarder/internal/proxies"
	"github.com/lucaswilliameufrasio/tailscale-forwarder/internal/tcp"
	"github.com/lucaswilliameufrasio/tailscale-forwarder/pkg/logger"
)

type activeListener struct {
	ctx      context.Context
	cancel   context.CancelFunc
	service  proxies.Service
	listener net.Listener
	wg       sync.WaitGroup
	slots    chan struct{}
}

type ListenerManager struct {
	ts  tsnetServer
	mu  sync.RWMutex
	cur map[int]*activeListener
}

type tsnetServer interface {
	Listen(network, addr string) (net.Listener, error)
	ListenTLS(network, addr string) (net.Listener, error)
}

func NewListenerManager(ts tsnetServer) *ListenerManager {
	return &ListenerManager{
		ts:  ts,
		cur: make(map[int]*activeListener),
	}
}

func (m *ListenerManager) Reconcile(ctx context.Context, services []proxies.Service) error {
	desired := make(map[int]proxies.Service, len(services))
	for _, s := range services {
		if s.Enabled {
			desired[s.SourcePort] = s
		}
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	for port, svc := range desired {
		cur, ok := m.cur[port]
		if ok && cur.service.TargetAddr == svc.TargetAddr && cur.service.TargetPort == svc.TargetPort && cur.service.HTTPS == svc.HTTPS {
			cur.service = svc
			continue
		}

		if ok {
			cur.cancel()
			cur.listener.Close()
			delete(m.cur, port)
		}

		listener, err := m.startListener(ctx, svc)
		if err != nil {
			metrics.ReconcileErrors.Inc()
			return fmt.Errorf("start listener on %d: %w", port, err)
		}

		m.cur[port] = listener
		metrics.ListenersActive.Set(float64(len(m.cur)))
	}

	for port, cur := range m.cur {
		if _, ok := desired[port]; !ok {
			cur.cancel()
			cur.listener.Close()
			delete(m.cur, port)

			logger.Stdout.Info().
				Int("source_port", port).
				Str("target_addr", cur.service.TargetAddr).
				Int("target_port", cur.service.TargetPort).
				Msg("stopped listener")
		}
	}

	metrics.ListenersActive.Set(float64(len(m.cur)))

	return nil
}

func (m *ListenerManager) startListener(ctx context.Context, svc proxies.Service) (*activeListener, error) {
	listen := m.ts.Listen
	if svc.HTTPS {
		listen = m.ts.ListenTLS
	}

	addr := fmt.Sprintf(":%d", svc.SourcePort)
	l, err := listen("tcp", addr)
	if err != nil {
		return nil, fmt.Errorf("listen on %s: %w", addr, err)
	}

	lCtx, cancel := context.WithCancel(ctx)

	al := &activeListener{
		ctx:      lCtx,
		cancel:   cancel,
		service:  svc,
		listener: l,
		slots:    make(chan struct{}, maxConnsPerListener),
	}

	go al.serve()

	logger.Stdout.Info().
		Int("source_port", svc.SourcePort).
		Bool("https", svc.HTTPS).
		Str("target_addr", svc.TargetAddr).
		Int("target_port", svc.TargetPort).
		Msg("started listener")

	return al, nil
}

func (al *activeListener) serve() {
	defer al.wg.Wait()

	var failures int
	for {
		conn, err := al.listener.Accept()
		if err != nil {
			select {
			case <-al.ctx.Done():
				return
			default:
			}
			logger.Stderr.Error().
				Int("source_port", al.service.SourcePort).
				Err(err).
				Msg("accept error")
			// Back off so a persistent accept failure cannot spin the CPU or
			// flood the logs.
			failures++
			select {
			case <-al.ctx.Done():
				return
			case <-time.After(acceptBackoff(failures)):
			}
			continue
		}
		failures = 0

		select {
		case al.slots <- struct{}{}:
		default:
			// Bounded concurrency: refuse instead of exhausting descriptors
			// and goroutines for the whole forwarder.
			metrics.TCPRejected.Inc()
			_ = conn.Close()
			continue
		}

		al.wg.Add(1)
		go func() {
			defer al.wg.Done()
			defer func() { <-al.slots }()
			if err := tcp.Forward(al.ctx, conn, al.service.TargetAddr, al.service.TargetPort); err != nil {
				logger.Stderr.Error().
					Int("source_port", al.service.SourcePort).
					Str("target_addr", al.service.TargetAddr).
					Int("target_port", al.service.TargetPort).
					Err(err).
					Msg("forward error")
			}
		}()
	}
}

const (
	maxConnsPerListener = 512
	maxAcceptBackoff    = time.Second
)

func acceptBackoff(failures int) time.Duration {
	d := 10 * time.Millisecond
	for i := 1; i < failures && d < maxAcceptBackoff; i++ {
		d *= 2
	}
	if d > maxAcceptBackoff {
		return maxAcceptBackoff
	}
	return d
}

func (m *ListenerManager) StopAll(timeout time.Duration) {
	m.mu.Lock()
	listeners := make([]*activeListener, 0, len(m.cur))
	for _, al := range m.cur {
		listeners = append(listeners, al)
		al.cancel()
		al.listener.Close()
	}
	m.cur = make(map[int]*activeListener)
	m.mu.Unlock()

	done := make(chan struct{})
	go func() {
		for _, al := range listeners {
			al.wg.Wait()
		}
		close(done)
	}()

	select {
	case <-done:
	case <-time.After(timeout):
	}
}
