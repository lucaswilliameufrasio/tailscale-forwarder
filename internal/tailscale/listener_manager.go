package tailscale

import (
	"context"
	"errors"
	"fmt"
	"net"
	"sync"
	"sync/atomic"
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
	packet   net.PacketConn
	wg       sync.WaitGroup
	slots    chan struct{}
	mu       sync.Mutex
	sessions map[string]*liveSession
	flows    map[string]*udpFlow
}

type liveSession struct {
	peer proxies.Peer
	sent atomic.Int64
	recv atomic.Int64
}

type udpFlow struct {
	upstream net.Conn
}

type ListenerManager struct {
	ts       tsnetServer
	mu       sync.RWMutex
	cur      map[int]*activeListener
	maxConns int
	idle     time.Duration
	resolve  PeerResolver
}

// PeerResolver looks up the Tailscale identity of a remote address.
type PeerResolver func(ctx context.Context, remoteAddr string) (proxies.Peer, error)

type tsnetServer interface {
	Listen(network, addr string) (net.Listener, error)
	ListenTLS(network, addr string) (net.Listener, error)
	ListenPacket(network, addr string) (net.PacketConn, error)
}

func NewListenerManager(ts tsnetServer) *ListenerManager {
	return &ListenerManager{
		ts:       ts,
		cur:      make(map[int]*activeListener),
		maxConns: 512,
	}
}

// SetDefaults configures the connection cap and idle timeout used when a
// service does not set its own.
func (m *ListenerManager) SetDefaults(maxConns int, idle time.Duration) {
	if maxConns > 0 {
		m.maxConns = maxConns
	}
	m.idle = idle
}

// SetPeerResolver registers how accepted connections are identified.
func (m *ListenerManager) SetPeerResolver(resolver PeerResolver) {
	m.resolve = resolver
}

func (m *ListenerManager) Reconcile(ctx context.Context, services []proxies.Service) error {
	desired := make(map[int]proxies.Service, len(services))
	for _, service := range services {
		service.Normalize()
		if service.Enabled {
			desired[service.SourcePort] = service
		}
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	var errs []error
	for port, svc := range desired {
		cur, ok := m.cur[port]
		if ok && sameBinding(cur.serviceSnapshot(), svc, m.maxConns) {
			cur.setService(svc)
			continue
		}

		if ok {
			cur.stop()
			delete(m.cur, port)
		}

		listener, err := m.startListener(ctx, svc)
		if err != nil {
			metrics.ReconcileErrors.Inc()
			errs = append(errs, fmt.Errorf("start listener on %d: %w", port, err))
			continue
		}
		m.cur[port] = listener
	}

	for port, cur := range m.cur {
		if _, ok := desired[port]; ok {
			continue
		}
		cur.stop()
		delete(m.cur, port)
		logger.Stdout.Info().
			Int("source_port", port).
			Str("target_addr", cur.serviceSnapshot().TargetAddr).
			Int("target_port", cur.serviceSnapshot().TargetPort).
			Msg("stopped listener")
	}

	metrics.ListenersActive.Set(float64(len(m.cur)))
	return errors.Join(errs...)
}

func sameBinding(cur, svc proxies.Service, fallbackMax int) bool {
	return cur.TargetAddr == svc.TargetAddr &&
		cur.TargetPort == svc.TargetPort &&
		cur.HTTPS == svc.HTTPS &&
		cur.Protocol == svc.Protocol &&
		cur.EffectiveMaxConns(fallbackMax) == svc.EffectiveMaxConns(fallbackMax)
}

func (m *ListenerManager) startListener(ctx context.Context, svc proxies.Service) (*activeListener, error) {
	lCtx, cancel := context.WithCancel(ctx)
	al := &activeListener{
		ctx:      lCtx,
		cancel:   cancel,
		service:  svc,
		slots:    make(chan struct{}, svc.EffectiveMaxConns(m.maxConns)),
		sessions: map[string]*liveSession{},
		flows:    map[string]*udpFlow{},
	}

	addr := fmt.Sprintf(":%d", svc.SourcePort)
	if svc.Protocol == proxies.ProtocolUDP {
		packet, err := m.ts.ListenPacket("udp", addr)
		if err != nil {
			cancel()
			return nil, fmt.Errorf("listen on %s: %w", addr, err)
		}
		al.packet = packet
		go al.serveUDP(m)
	} else {
		listen := m.ts.Listen
		if svc.HTTPS {
			listen = m.ts.ListenTLS
		}
		ln, err := listen("tcp", addr)
		if err != nil {
			cancel()
			return nil, fmt.Errorf("listen on %s: %w", addr, err)
		}
		al.listener = ln
		go al.serveTCP(m)
	}

	logger.Stdout.Info().
		Int("source_port", svc.SourcePort).
		Str("protocol", svc.Protocol).
		Bool("https", svc.HTTPS).
		Str("target_addr", svc.TargetAddr).
		Int("target_port", svc.TargetPort).
		Msg("started listener")

	return al, nil
}

func (al *activeListener) serviceSnapshot() proxies.Service {
	al.mu.Lock()
	defer al.mu.Unlock()
	return al.service
}

func (al *activeListener) setService(svc proxies.Service) {
	al.mu.Lock()
	al.service = svc
	al.mu.Unlock()
}

func (al *activeListener) stop() {
	al.cancel()
	if al.listener != nil {
		_ = al.listener.Close()
	}
	if al.packet != nil {
		_ = al.packet.Close()
	}
	al.mu.Lock()
	for _, flow := range al.flows {
		_ = flow.upstream.Close()
	}
	al.mu.Unlock()
}

func (al *activeListener) serveTCP(m *ListenerManager) {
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
				Int("source_port", al.serviceSnapshot().SourcePort).
				Err(err).
				Msg("accept error")
			failures++
			select {
			case <-al.ctx.Done():
				return
			case <-time.After(acceptBackoff(failures)):
			}
			continue
		}
		failures = 0
		al.acceptTCP(m, conn)
	}
}

func (al *activeListener) acceptTCP(m *ListenerManager, conn net.Conn) {
	svc := al.serviceSnapshot()
	labels := metricLabels(svc)
	peer, ok := m.authorize(al.ctx, conn.RemoteAddr().String(), svc)
	if !ok {
		_ = conn.Close()
		return
	}

	select {
	case al.slots <- struct{}{}:
	default:
		metrics.TCPRejected.WithLabelValues(labels[0], labels[1]).Inc()
		_ = conn.Close()
		return
	}

	id := conn.RemoteAddr().String()
	session := &liveSession{peer: peer}
	al.mu.Lock()
	al.sessions[id] = session
	al.mu.Unlock()
	metrics.ActiveSessions.WithLabelValues(labels[0], labels[1]).Inc()

	logger.Stdout.Info().
		Str("peer_user", peer.User).
		Str("peer_node", peer.Node).
		Int("source_port", svc.SourcePort).
		Str("target_addr", svc.TargetAddr).
		Int("target_port", svc.TargetPort).
		Msg("accepted connection")

	al.wg.Add(1)
	go func() {
		defer al.wg.Done()
		defer func() { <-al.slots }()
		defer func() {
			al.mu.Lock()
			delete(al.sessions, id)
			al.mu.Unlock()
			metrics.ActiveSessions.WithLabelValues(labels[0], labels[1]).Dec()
		}()
		err := tcp.ForwardStream(al.ctx, conn, svc.TargetAddr, svc.TargetPort, tcp.Stream{
			Service:    svc.Name,
			SourcePort: svc.SourcePort,
			Idle:       svc.EffectiveIdle(m.idle),
			OnBytes: func(direction string, n int) {
				if direction == "sent" {
					session.sent.Add(int64(n))
					return
				}
				session.recv.Add(int64(n))
			},
		})
		if err != nil {
			logger.Stderr.Error().
				Int("source_port", svc.SourcePort).
				Str("target_addr", svc.TargetAddr).
				Int("target_port", svc.TargetPort).
				Err(err).
				Msg("forward error")
		}
	}()
}

func (al *activeListener) serveUDP(m *ListenerManager) {
	buf := make([]byte, 64*1024)
	var failures int
	for {
		n, addr, err := al.packet.ReadFrom(buf)
		if err != nil {
			select {
			case <-al.ctx.Done():
				return
			default:
			}
			failures++
			select {
			case <-al.ctx.Done():
				return
			case <-time.After(acceptBackoff(failures)):
			}
			continue
		}
		failures = 0
		payload := append([]byte(nil), buf[:n]...)
		al.dispatchUDP(m, addr, payload)
	}
}

func (al *activeListener) dispatchUDP(m *ListenerManager, addr net.Addr, payload []byte) {
	key := addr.String()
	al.mu.Lock()
	flow := al.flows[key]
	al.mu.Unlock()
	if flow != nil {
		_, _ = flow.upstream.Write(payload)
		return
	}

	svc := al.serviceSnapshot()
	peer, ok := m.authorize(al.ctx, key, svc)
	if !ok {
		return
	}
	select {
	case al.slots <- struct{}{}:
	default:
		labels := metricLabels(svc)
		metrics.TCPRejected.WithLabelValues(labels[0], labels[1]).Inc()
		return
	}

	upstream, err := tcp.Dial(al.ctx, "udp", svc.TargetAddr, svc.TargetPort)
	if err != nil {
		<-al.slots
		logger.Stderr.Error().Err(err).Int("source_port", svc.SourcePort).Msg("udp dial")
		return
	}

	flow = &udpFlow{upstream: upstream}
	al.mu.Lock()
	if existing := al.flows[key]; existing != nil {
		al.mu.Unlock()
		_ = upstream.Close()
		<-al.slots
		_, _ = existing.upstream.Write(payload)
		return
	}
	al.flows[key] = flow
	session := &liveSession{peer: peer}
	al.sessions[key] = session
	al.mu.Unlock()

	labels := metricLabels(svc)
	metrics.ActiveSessions.WithLabelValues(labels[0], labels[1]).Inc()
	logger.Stdout.Info().
		Str("peer_user", peer.User).
		Str("peer_node", peer.Node).
		Int("source_port", svc.SourcePort).
		Str("protocol", "udp").
		Msg("accepted connection")

	if _, err := upstream.Write(payload); err == nil {
		session.sent.Add(int64(len(payload)))
		metrics.BytesTotal.WithLabelValues(labels[0], labels[1], "sent").Add(float64(len(payload)))
	}

	al.wg.Add(1)
	go func() {
		defer al.wg.Done()
		defer func() { <-al.slots }()
		defer func() {
			_ = upstream.Close()
			al.mu.Lock()
			delete(al.flows, key)
			delete(al.sessions, key)
			al.mu.Unlock()
			metrics.ActiveSessions.WithLabelValues(labels[0], labels[1]).Dec()
		}()
		buf := make([]byte, 64*1024)
		idle := svc.EffectiveIdle(m.idle)
		for {
			if idle > 0 {
				if err := upstream.SetReadDeadline(time.Now().Add(idle)); err != nil {
					return
				}
			}
			n, err := upstream.Read(buf)
			if n > 0 {
				if _, writeErr := al.packet.WriteTo(buf[:n], addr); writeErr != nil {
					return
				}
				session.recv.Add(int64(n))
				metrics.BytesTotal.WithLabelValues(labels[0], labels[1], "received").Add(float64(n))
			}
			if err != nil {
				return
			}
		}
	}()
}

func (m *ListenerManager) authorize(ctx context.Context, remote string, svc proxies.Service) (proxies.Peer, bool) {
	if m.resolve == nil {
		if svc.Restricted() {
			logger.Stderr.Error().Int("source_port", svc.SourcePort).Msg("allowlist set but peer lookup is unavailable")
			return proxies.Peer{}, false
		}
		return proxies.Peer{}, true
	}
	peer, err := m.resolve(ctx, remote)
	if err != nil {
		if svc.Restricted() {
			logger.Stderr.Error().Err(err).Int("source_port", svc.SourcePort).Msg("peer lookup failed")
			return proxies.Peer{}, false
		}
		return proxies.Peer{}, true
	}
	if !svc.Allows(peer) {
		logger.Stdout.Info().
			Str("peer_user", peer.User).
			Str("peer_node", peer.Node).
			Int("source_port", svc.SourcePort).
			Msg("rejected connection outside service allowlist")
		return peer, false
	}
	return peer, true
}

func metricLabels(svc proxies.Service) [2]string {
	return [2]string{svc.Name, fmt.Sprintf("%d", svc.SourcePort)}
}

func (m *ListenerManager) Snapshot() []proxies.RuntimeListener {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]proxies.RuntimeListener, 0, len(m.cur))
	for _, al := range m.cur {
		svc := al.serviceSnapshot()
		al.mu.Lock()
		sessions := make([]proxies.RuntimeSession, 0, len(al.sessions))
		for _, session := range al.sessions {
			sessions = append(sessions, proxies.RuntimeSession{
				PeerUser:      session.peer.User,
				PeerNode:      session.peer.Node,
				BytesSent:     session.sent.Load(),
				BytesReceived: session.recv.Load(),
			})
		}
		al.mu.Unlock()
		out = append(out, proxies.RuntimeListener{
			Name:           svc.Name,
			SourcePort:     svc.SourcePort,
			Protocol:       svc.Protocol,
			TargetAddr:     svc.TargetAddr,
			TargetPort:     svc.TargetPort,
			HTTPS:          svc.HTTPS,
			ActiveSessions: len(sessions),
			Sessions:       sessions,
		})
	}
	return out
}

const (
	maxAcceptBackoff = time.Second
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
		al.stop()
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
