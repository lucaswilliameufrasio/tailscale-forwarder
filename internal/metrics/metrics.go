package metrics

import (
	"net/http"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

var (
	// registry is the process-wide Prometheus registry.
	registry = prometheus.NewRegistry()

	ListenersActive = prometheus.NewGauge(prometheus.GaugeOpts{
		Name: "forwarder_listeners_active",
		Help: "Number of active Tailscale listeners.",
	})

	ReconcileErrors = prometheus.NewCounter(prometheus.CounterOpts{
		Name: "forwarder_reconcile_errors_total",
		Help: "Total number of listener reconcile errors.",
	})

	streamLabels = []string{"service", "source_port"}

	TCPConnections = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "forwarder_tcp_connections_total",
		Help: "Total number of TCP proxy connections accepted.",
	}, streamLabels)

	TCPRejected = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "forwarder_tcp_rejected_total",
		Help: "Total number of connections refused because a listener was at its concurrency limit.",
	}, streamLabels)

	TCPDialSeconds = prometheus.NewHistogramVec(prometheus.HistogramOpts{
		Name:    "forwarder_tcp_dial_seconds",
		Help:    "Time taken to dial the target TCP endpoint.",
		Buckets: prometheus.DefBuckets,
	}, streamLabels)

	ActiveSessions = prometheus.NewGaugeVec(prometheus.GaugeOpts{
		Name: "forwarder_sessions_active",
		Help: "Proxied sessions currently open.",
	}, streamLabels)

	BytesTotal = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "forwarder_bytes_total",
		Help: "Bytes copied through proxied sessions.",
	}, []string{"service", "source_port", "direction"})

	HTTPRequests = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "forwarder_http_requests_total",
		Help: "Total number of HTTP requests by method and status.",
	}, []string{"method", "status"})

	TailscaleUnhealthy = prometheus.NewCounter(prometheus.CounterOpts{
		Name: "forwarder_tailscale_unhealthy_total",
		Help: "Total number of times the Tailscale health check failed.",
	})
)

func init() {
	registry.MustRegister(
		ListenersActive,
		ReconcileErrors,
		TCPConnections,
		TCPRejected,
		TCPDialSeconds,
		ActiveSessions,
		BytesTotal,
		HTTPRequests,
		TailscaleUnhealthy,
	)
}

// Handler returns the HTTP handler exposing Prometheus metrics.
func Handler() http.Handler {
	return promhttp.HandlerFor(registry, promhttp.HandlerOpts{})
}
