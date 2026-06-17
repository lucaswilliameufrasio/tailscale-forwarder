package tailscale

import (
	"context"
	"fmt"
	"log/slog"
	"net"
	"sync"

	"main/internal/proxies"
	"main/internal/tcp"
	"main/pkg/logger"
)

type activeListener struct {
	service  proxies.Service
	listener net.Listener
	cancel   context.CancelFunc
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
			return fmt.Errorf("start listener on %d: %w", port, err)
		}

		m.cur[port] = listener
	}

	for port, cur := range m.cur {
		if _, ok := desired[port]; !ok {
			cur.cancel()
			cur.listener.Close()
			delete(m.cur, port)

			logger.Stdout.Info("stopped listener",
				slog.Int("source_port", port),
				slog.String("target_addr", cur.service.TargetAddr),
				slog.Int("target_port", cur.service.TargetPort),
			)
		}
	}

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

	go m.serve(lCtx, l, svc)

	logger.Stdout.Info("started listener",
		slog.Int("source_port", svc.SourcePort),
		slog.Bool("https", svc.HTTPS),
		slog.String("target_addr", svc.TargetAddr),
		slog.Int("target_port", svc.TargetPort),
	)

	return &activeListener{
		service:  svc,
		listener: l,
		cancel:   cancel,
	}, nil
}

func (m *ListenerManager) serve(ctx context.Context, l net.Listener, svc proxies.Service) {
	for {
		conn, err := l.Accept()
		if err != nil {
			select {
			case <-ctx.Done():
				return
			default:
				logger.Stderr.Error("accept error",
					slog.Int("source_port", svc.SourcePort),
					logger.ErrAttr(err),
				)
				continue
			}
		}

		go func() {
			if err := tcp.Forward(conn, svc.TargetAddr, svc.TargetPort); err != nil {
				logger.Stderr.Error("forward error",
					slog.Int("source_port", svc.SourcePort),
					slog.String("target_addr", svc.TargetAddr),
					slog.Int("target_port", svc.TargetPort),
					logger.ErrAttr(err),
				)
			}
		}()
	}
}

func (m *ListenerManager) StopAll() {
	m.mu.Lock()
	defer m.mu.Unlock()

	for port, cur := range m.cur {
		cur.cancel()
		cur.listener.Close()
		delete(m.cur, port)
	}
}
