package tests

import (
	"bytes"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"

	"github.com/cucumber/godog"

	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/metrics"
)

// registerObservabilitySteps wires the metrics/log scenarios.
//
// The metrics handler and the slog sink live on the world because a scenario
// reads them AFTER making requests — the counter is the effect, and the log line
// is the second source that survives a pod restart.
func registerObservabilitySteps(sc *godog.ScenarioContext, w *world) {
	sc.Step(`^I read the API metrics$`, func() error {
		return w.readMetrics()
	})

	sc.Step(`^the metrics have the route "([^"]*)" with at least (\d+) requests$`, func(methodRoute string, min int) error {
		method, route := splitMethodRoute(methodRoute)
		got, ok := w.metricCount(method, route, "")
		if !ok {
			return fmt.Errorf("route %q does not appear in /metrics:\n%s", methodRoute, w.metricsBody)
		}
		if got < float64(min) {
			return fmt.Errorf("route %q has %.0f requests, expected at least %d", methodRoute, got, min)
		}
		return nil
	})

	sc.Step(`^the metrics have the route "([^"]*)" with status "([^"]*)"$`, func(methodRoute, status string) error {
		method, route := splitMethodRoute(methodRoute)
		_, ok := w.metricCount(method, route, status)
		if !ok {
			return fmt.Errorf("route %q with status %s does not appear in /metrics:\n%s", methodRoute, status, w.metricsBody)
		}
		return nil
	})

	sc.Step(`^the metrics do not have the route "([^"]*)"$`, func(methodRoute string) error {
		_, route := splitMethodRoute(methodRoute)
		// The label is matched with quotes so `/healthz` does not match a longer
		// route that merely starts with it.
		if strings.Contains(w.metricsBody, `route="`+route+`"`) {
			return fmt.Errorf("route %q appears in /metrics and should not:\n%s", methodRoute, w.metricsBody)
		}
		return nil
	})

	sc.Step(`^I call the API without the key$`, func() error {
		return w.callWithoutKey()
	})

	sc.Step(`^I call healthz$`, func() error {
		return w.callHealthz()
	})

	sc.Step(`^there is a request log line with method "([^"]*)" and status (\d+)$`, func(method string, status int) error {
		want := fmt.Sprintf(`method=%s`, method)
		for _, line := range w.logLines() {
			if strings.Contains(line, want) && strings.Contains(line, fmt.Sprintf("status=%d", status)) {
				return nil
			}
		}
		return fmt.Errorf("no log line with %s and status=%d; log:\n%s", want, status, strings.Join(w.logLines(), "\n"))
	})

	sc.Step(`^the request log does not contain the API key$`, func() error {
		for _, line := range w.logLines() {
			if strings.Contains(line, apiKey) {
				return fmt.Errorf("the API key appears in the log: %s", line)
			}
		}
		return nil
	})

	sc.Step(`^the request log does not contain the player\'s uuid$`, func() error {
		for _, line := range w.logLines() {
			if strings.Contains(strings.ToLower(line), uuidAlex) {
				return fmt.Errorf("the player's uuid appears in the log: %s", line)
			}
		}
		return nil
	})
}

/* ------------------------------------------------------------------ helpers */

// syncBuffer is a bytes.Buffer safe for concurrent writes: slog writes from the
// HTTP goroutine while the scenario reads from the test goroutine.
type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

func (b *syncBuffer) Reset() {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.buf.Reset()
}

// readMetrics scrapes the real handler and keeps the body for the assertions.
func (w *world) readMetrics() error {
	if w.metrics == nil {
		return fmt.Errorf("the world has no metrics; the scenario ran without instrumentation")
	}
	rec := httptest.NewRecorder()
	w.metrics.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	w.metricsBody = rec.Body.String()
	return nil
}

// metricCount parses the exposition text for one series and returns its value.
//
// Parsed by hand instead of pulling in the Prometheus text parser: the format
// here is one sample per line and the test asserts presence, not a full schema.
// A line looks like:
//
//	minecraft_api_http_requests_total{method="GET",route="/v1/screens/{id}",status="200"} 3
func (w *world) metricCount(method, route, status string) (float64, bool) {
	for _, line := range strings.Split(w.metricsBody, "\n") {
		if strings.HasPrefix(line, "#") || !strings.Contains(line, "minecraft_api_http_requests_total{") {
			continue
		}
		if method != "" && !strings.Contains(line, `method="`+method+`"`) {
			continue
		}
		if !strings.Contains(line, `route="`+route+`"`) {
			continue
		}
		if status != "" && !strings.Contains(line, `status="`+status+`"`) {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		var v float64
		if _, err := fmt.Sscanf(fields[len(fields)-1], "%g", &v); err != nil {
			continue
		}
		return v, true
	}
	return 0, false
}

// splitMethodRoute turns `GET /v1/screens/{id}` into its two labels. The feature
// writes the pair together because that is how a route reads in a sentence; the
// metric stores them separately.
func splitMethodRoute(s string) (method, route string) {
	if i := strings.IndexByte(s, ' '); i > 0 {
		return s[:i], s[i+1:]
	}
	return "", s
}

func (w *world) logLines() []string {
	if w.logSink == nil {
		return nil
	}
	out := []string{}
	for _, line := range strings.Split(w.logSink.String(), "\n") {
		if strings.TrimSpace(line) != "" {
			out = append(out, line)
		}
	}
	return out
}

func (w *world) callWithoutKey() error {
	resp, err := http.Get(w.server.URL + "/v1/screens/nds")
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	w.status = resp.StatusCode
	return nil
}

func (w *world) callHealthz() error {
	resp, err := http.Get(w.server.URL + "/healthz")
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	w.status = resp.StatusCode
	return nil
}

// metricsForTests builds the instrumented router the scenarios run against. It is
// called from the world reset so every scenario starts with a fresh registry —
// otherwise a request from the previous scenario would satisfy the assertion.
func (w *world) metricsForTests() *metrics.Metrics {
	return metrics.New()
}
