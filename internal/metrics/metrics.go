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

	TCPConnections = prometheus.NewCounter(prometheus.CounterOpts{
		Name: "forwarder_tcp_connections_total",
		Help: "Total number of TCP proxy connections accepted.",
	})

	TCPRejected = prometheus.NewCounter(prometheus.CounterOpts{
		Name: "forwarder_tcp_rejected_total",
		Help: "Total number of connections refused because a listener was at its concurrency limit.",
	})

	TCPDialSeconds = prometheus.NewHistogram(prometheus.HistogramOpts{
		Name:    "forwarder_tcp_dial_seconds",
		Help:    "Time taken to dial the target TCP endpoint.",
		Buckets: prometheus.DefBuckets,
	})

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
		HTTPRequests,
		TailscaleUnhealthy,
	)
}

// Handler returns the HTTP handler exposing Prometheus metrics.
func Handler() http.Handler {
	return promhttp.HandlerFor(registry, promhttp.HandlerOpts{})
}
