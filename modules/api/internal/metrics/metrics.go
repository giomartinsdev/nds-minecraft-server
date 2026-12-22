// Package metrics exposes the API's own traffic in Prometheus format.
//
// ## Why a separate listener, and not a route on :8099
//
// The Ingress publishes `path: /` for `minecraft-api.giomartins.dev`, so anything
// registered on the app's port is reachable from the internet. A `/metrics` route
// there would publish request counts, route names and latency to anyone who asks
// — and would also be scraped by every crawler that finds the host. The metrics
// listener on `:9090` is a ClusterIP-only port: Prometheus reaches it by the
// Service name, and the Ingress never routes to it.
//
// ## Why the route label is the chi pattern, and not the URL path
//
// `/v1/screens/nds` and `/v1/screens/shop:uuid` are the same route, and
// `/v1/sales/9f3.../refund` is unbounded. Labelling by raw path would make one
// series per screen id and per sale id — cardinality growth with player activity,
// which is the one resource Loki and Prometheus cannot buy back. `RoutePattern`
// gives `/v1/screens/{id}`.
//
// ## Where the labels come from
//
// Prometheus scrapes this port directly; there is no remote-write and no OTel
// collector in the path. The `job` label comes from the scrape config, so it is
// not set here.
package metrics

import (
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

// Metrics owns the registry and the two instruments the dashboard reads.
type Metrics struct {
	reg      *prometheus.Registry
	requests *prometheus.CounterVec
	duration *prometheus.HistogramVec
}

// New builds an empty registry with Go runtime and process metrics included.
//
// The runtime collectors are free and answer what an external scrape cannot:
// goroutine count, heap in use, GC pauses, open file descriptors. Without them,
// "a API está com vazamento?" would need a debug endpoint that opens the process
// to the network.
func New() *Metrics {
	reg := prometheus.NewRegistry()
	reg.MustRegister(
		collectors.NewGoCollector(),
		collectors.NewProcessCollector(collectors.ProcessCollectorOpts{}),
	)

	m := &Metrics{
		reg: reg,
		requests: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "minecraft_api_http_requests_total",
			Help: "Requisições HTTP atendidas, por método, rota e status.",
		}, []string{"method", "route", "status"}),
		duration: prometheus.NewHistogramVec(prometheus.HistogramOpts{
			Name: "minecraft_api_http_request_duration_seconds",
			Help: "Duração das requisições HTTP, por método e rota.",
			// Buckets around what this API actually does: a menu render is a
			// handful of Postgres queries and lands in single-digit ms; a click
			// that touches the shop can take longer. The default buckets
			// (up to 10s) would put almost every request in the first one and
			// make p95 useless.
			Buckets: []float64{0.001, 0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1, 2.5},
		}, []string{"method", "route"}),
	}
	reg.MustRegister(m.requests, m.duration)
	return m
}

// Handler is what the metrics listener serves.
func (m *Metrics) Handler() http.Handler {
	return promhttp.HandlerFor(m.reg, promhttp.HandlerOpts{})
}

// Middleware records every request and writes one log line.
//
// ## It must run INSIDE the chi router
//
// `chi.RouteContext(r.Context()).RoutePattern()` is only populated in the context
// chi stores when it enters the mux. A middleware wrapped around the router from
// the outside receives the ORIGINAL request context, so `RoutePattern()` is
// empty and every series would be labelled `unmatched` — measured here, and the
// label is the whole point of the panel. NewRouter therefore registers this with
// `router.Use`, which still wraps the 404 path and still sees the final status.
func (m *Metrics) Middleware(log Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			start := time.Now()
			rec := &recorder{ResponseWriter: w, status: http.StatusOK}
			next.ServeHTTP(rec, r)

			route := chi.RouteContext(r.Context()).RoutePattern()
			if route == "" {
				// No route matched. Recording the raw path here would create one
				// series per 404 URL a scanner tries.
				route = "unmatched"
			}
			elapsed := time.Since(start)

			// `/healthz` is called by the kubelet every 15 seconds, forever. It
			// would be the busiest route in the dashboard and would flatten the
			// scale of the ones that matter. Neither counted nor logged.
			if route == "/healthz" {
				return
			}

			m.requests.WithLabelValues(r.Method, route, strconv.Itoa(rec.status)).Inc()
			m.duration.WithLabelValues(r.Method, route).Observe(elapsed.Seconds())

			if log != nil {
				// No query string and no headers, on purpose: the query carries
				// the player UUID and the `st_*` statistics, and the header
				// carries the API key. A log line with either is either personal
				// data or a leaked secret.
				log.Info("request",
					"method", r.Method,
					"route", route,
					"status", rec.status,
					"duration_ms", fmt.Sprintf("%.1f", float64(elapsed.Microseconds())/1000.0),
					"bytes", rec.bytes,
				)
			}
		})
	}
}

// Logger is the slice of slog.Logger this package needs. Declared here so the
// metrics package does not depend on slog in its signature — tests can pass a
// recorder.
type Logger interface {
	Info(msg string, args ...any)
}

// recorder captures the status code and body size without touching the handler.
// `WriteHeader` is called at most once, and a handler that never calls it is
// implicitly 200 — the default in the struct.
type recorder struct {
	http.ResponseWriter
	status int
	bytes  int
}

func (r *recorder) WriteHeader(code int) {
	r.status = code
	r.ResponseWriter.WriteHeader(code)
}

func (r *recorder) Write(b []byte) (int, error) {
	n, err := r.ResponseWriter.Write(b)
	r.bytes += n
	return n, err
}
