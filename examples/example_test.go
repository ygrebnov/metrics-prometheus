package examples

import (
	"fmt"
	"net/http/httptest"
	"strings"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/ygrebnov/metrics"

	"github.com/ygrebnov/metrics-prometheus"
)

// ExampleNewProvider_basic shows how to create a provider, record a counter,
// and expose it via the HTTP handler for Prometheus scraping.
func ExampleNewProvider_basic() {
	p := metricsprometheus.NewProvider()

	// Create (or get) a counter and add 3.
	c := p.Counter("requests_total", metrics.WithDescription("HTTP requests"))
	c.Add(1)
	c.Add(2)

	// Scrape the exposition using an in-memory HTTP server.
	req := httptest.NewRequest("GET", "/metrics", nil)
	rr := httptest.NewRecorder()
	p.Handler().ServeHTTP(rr, req)

	body := rr.Body.String()
	// We expect to find "requests_total 3" in the exposition text format.
	fmt.Println(strings.Contains(body, "requests_total 3"))
	// Output:
	// true
}

// ExampleProvider_Counter demonstrates the monotonic behavior: negative adds are ignored.
func ExampleProvider_Counter() {
	p := metricsprometheus.NewProvider()
	c := p.Counter("tasks_enqueued_total", metrics.WithDescription("Total enqueued tasks"))

	c.Add(-5) // ignored for counters
	c.Add(5)  // applied

	req := httptest.NewRequest("GET", "/metrics", nil)
	rr := httptest.NewRecorder()
	p.Handler().ServeHTTP(rr, req)

	out := rr.Body.String()
	fmt.Println(strings.Contains(out, "tasks_enqueued_total 5"))
	// Output:
	// true
}

// ExampleProvider_UpDownCounter shows positive/negative increments using a Gauge.
func ExampleProvider_UpDownCounter() {
	p := metricsprometheus.NewProvider()
	g := p.UpDownCounter("inflight_current", metrics.WithDescription("In-flight requests"))

	g.Add(+10)
	g.Add(-4) // net 6

	req := httptest.NewRequest("GET", "/metrics", nil)
	rr := httptest.NewRecorder()
	p.Handler().ServeHTTP(rr, req)

	out := rr.Body.String()
	fmt.Println(strings.Contains(out, "inflight_current 6"))
	// Output:
	// true
}

// ExampleProvider_Histogram shows recording values into a histogram and verifying
// the exposition includes _count and _sum lines.
func ExampleProvider_Histogram() {
	p := metricsprometheus.NewProvider(
		metricsprometheus.WithBuckets([]float64{0.1, 0.5, 1.0}),
	)
	h := p.Histogram("latency_seconds", metrics.WithDescription("Request latency"), metrics.WithUnit("seconds"))
	h.Record(0.2)
	h.Record(0.7)

	req := httptest.NewRequest("GET", "/metrics", nil)
	rr := httptest.NewRecorder()
	p.Handler().ServeHTTP(rr, req)
	text := rr.Body.String()

	ok := strings.Contains(text, "latency_seconds_count 2") && strings.Contains(text, "latency_seconds_sum ")
	fmt.Println(ok)
	// Output:
	// true
}

// ExampleProvider_WithNamespaceSubsystemConstLabels shows namespacing, subsystem,
// and constant labels applied to all instruments.
func ExampleProvider_withNamespaceSubsystemConstLabels() {
	p := metricsprometheus.NewProvider(
		metricsprometheus.WithNamespace("workers"),
		metricsprometheus.WithSubsystem("controller"),
		metricsprometheus.WithConstLabels(prometheus.Labels{"env": "test"}),
	)

	p.Counter("close_total", metrics.WithDescription("Close calls")).Add(1)

	req := httptest.NewRequest("GET", "/metrics", nil)
	rr := httptest.NewRecorder()
	p.Handler().ServeHTTP(rr, req)
	body := rr.Body.String()

	// Expect fully-qualified metric name with namespace + subsystem and const label.
	okName := strings.Contains(body, "workers_controller_close_total{env=\"test\"} 1")
	fmt.Println(okName)
	// Output:
	// true
}

// ExampleProvider_customRegistry demonstrates using a dedicated registry/gatherer,
// which is useful for tests or when you want to isolate metrics per component.
func ExampleProvider_customRegistry() {
	reg := prometheus.NewRegistry()

	p := metricsprometheus.NewProvider(
		metricsprometheus.WithRegisterer(reg, reg),
		metricsprometheus.WithNamespace("demo"),
	)

	p.UpDownCounter("active_current").Add(3)

	req := httptest.NewRequest("GET", "/metrics", nil)
	rr := httptest.NewRecorder()
	p.Handler().ServeHTTP(rr, req)
	out := rr.Body.String()

	// Confirm we are scraping from our custom registry (namespace present).
	fmt.Println(strings.Contains(out, "demo_active_current 3"))
	// Output:
	// true
}

// ExampleProvider_caching shows that requesting the same instrument by name
// returns the cached collector (no duplicate registrations).
func ExampleProvider_caching() {
	p := metricsprometheus.NewProvider()

	c1 := p.Counter("dup_total")
	c2 := p.Counter("dup_total") // should reuse the same underlying counter
	c1.Add(2)
	c2.Add(1)

	req := httptest.NewRequest("GET", "/metrics", nil)
	rr := httptest.NewRecorder()
	p.Handler().ServeHTTP(rr, req)
	body := rr.Body.String()

	fmt.Println(strings.Contains(body, "dup_total 3"))
	// Output:
	// true
}
