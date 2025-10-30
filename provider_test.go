package metricsprometheus

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/ygrebnov/metrics"
)

func newTestProvider(t *testing.T, opts ...Option) (*Provider, *prometheus.Registry) {
	t.Helper()
	reg := prometheus.NewRegistry()
	p := NewProvider(append(opts, WithRegisterer(reg, reg))...)
	return p, reg
}

func TestHandler_UsesCustomGatherer(t *testing.T) {
	p, reg := newTestProvider(t)
	// Register a simple constant gauge directly in the custom registry to verify the handler uses it
	g := prometheus.NewGauge(prometheus.GaugeOpts{Name: "test_constant_gauge"})
	g.Set(42)
	if err := reg.Register(g); err != nil {
		t.Fatalf("register gauge: %v", err)
	}

	req := httptest.NewRequest("GET", "/metrics", http.NoBody)
	rr := httptest.NewRecorder()
	p.Handler().ServeHTTP(rr, req)
	body := rr.Body.String()
	if !strings.Contains(body, "test_constant_gauge 42") {
		t.Fatalf("handler did not use custom gatherer; body=\n%s", body)
	}
}

func TestOptions_NamespaceSubsystemConstLabelsBuckets(t *testing.T) {
	p, _ := newTestProvider(t,
		WithNamespace("workers"),
		WithSubsystem("controller"),
		WithConstLabels(prometheus.Labels{"pool_type": "dynamic"}),
		WithBuckets([]float64{0.1, 0.2, 0.5}),
	)

	// Histogram to verify buckets cloning and FQName
	h := p.Histogram("exec_time_seconds")
	h.Record(0.2)

	req := httptest.NewRequest("GET", "/metrics", http.NoBody)
	rr := httptest.NewRecorder()
	p.Handler().ServeHTTP(rr, req)
	out := rr.Body.String()

	// Check FQName workers_controller_exec_time_seconds_sum/count in exposition
	if !strings.Contains(out, "workers_controller_exec_time_seconds_sum") {
		t.Fatalf("expected namespaced histogram in exposition, got:\n%s", out)
	}
	if !strings.Contains(out, "workers_controller_exec_time_seconds_count") {
		t.Fatalf("expected histogram _count in exposition, got:\n%s", out)
	}
}

func TestCounter_CreationCachingAndNegativeIgnored(t *testing.T) {
	p, _ := newTestProvider(t)
	c1 := p.Counter("tasks_enqueued_total", metrics.WithDescription("enqueued"))
	c2 := p.Counter("tasks_enqueued_total") // should hit cache
	if c1 == nil || c2 == nil {
		t.Fatal("expected non-nil counters")
	}
	// Negative should be ignored, then +3
	c1.Add(-5)
	c2.Add(3)

	req := httptest.NewRequest("GET", "/metrics", http.NoBody)
	rr := httptest.NewRecorder()
	p.Handler().ServeHTTP(rr, req)
	body := rr.Body.String()
	// Expect exactly value 3
	if !strings.Contains(body, "tasks_enqueued_total 3") {
		t.Fatalf("counter value mismatch, got:\n%s", body)
	}
}

func TestUpDownCounter_PositiveNegativeZero(t *testing.T) {
	p, _ := newTestProvider(t)
	u := p.UpDownCounter("inflight_current", metrics.WithDescription("inflight"))
	u.Add(+5)
	u.Add(0)
	u.Add(-2)

	req := httptest.NewRequest("GET", "/metrics", http.NoBody)
	rr := httptest.NewRecorder()
	p.Handler().ServeHTTP(rr, req)
	out := rr.Body.String()
	if !strings.Contains(out, "inflight_current 3") {
		t.Fatalf("gauge value mismatch, got:\n%s", out)
	}
}

func TestHistogram_RecordAndBucketsCopy(t *testing.T) {
	b := []float64{0.1, 0.5, 1}
	p, _ := newTestProvider(t, WithBuckets(b))
	h := p.Histogram("latency_seconds")
	h.Record(0.2)
	h.Record(0.7)

	// Mutate original slice to ensure provider copied it
	b[0] = 999

	req := httptest.NewRequest("GET", "/metrics", http.NoBody)
	rr := httptest.NewRecorder()
	p.Handler().ServeHTTP(rr, req)
	text := rr.Body.String()
	// Should include _sum and _count; bucket lines will reflect original buckets (0.1,0.5,1)
	if !strings.Contains(text, "latency_seconds_count 2") {
		t.Fatalf("expected histogram count=2, got:\n%s", text)
	}
}

func TestRegisterHelpers_AlreadyRegisteredBranches(t *testing.T) {
	reg := prometheus.NewRegistry()
	p := NewProvider(WithRegisterer(reg, reg))

	// Pre-register a counter with the same name; provider should reuse it
	preC := prometheus.NewCounter(prometheus.CounterOpts{Name: "dup_counter"})
	if err := reg.Register(preC); err != nil {
		t.Fatalf("pre-register counter: %v", err)
	}
	c := p.Counter("dup_counter")
	c.Add(1)

	// Pre-register a gauge with the same name
	preG := prometheus.NewGauge(prometheus.GaugeOpts{Name: "dup_gauge"})
	if err := reg.Register(preG); err != nil {
		t.Fatalf("pre-register gauge: %v", err)
	}
	u := p.UpDownCounter("dup_gauge")
	u.Add(+2)
	u.Add(-1)

	// Pre-register a histogram with the same name
	preH := prometheus.NewHistogram(prometheus.HistogramOpts{Name: "dup_hist"})
	if err := reg.Register(preH); err != nil {
		t.Fatalf("pre-register histogram: %v", err)
	}
	h := p.Histogram("dup_hist")
	h.Record(0.3)

	req := httptest.NewRequest("GET", "/metrics", http.NoBody)
	rr := httptest.NewRecorder()
	p.Handler().ServeHTTP(rr, req)
	out := rr.Body.String()
	if !strings.Contains(out, "dup_counter 1") {
		t.Fatalf("counter not reused or value mismatch, got:\n%s", out)
	}
	if !strings.Contains(out, "dup_gauge 1") { // +2 then -1
		t.Fatalf("gauge not reused or value mismatch, got:\n%s", out)
	}
	if !strings.Contains(out, "dup_hist_count 1") {
		t.Fatalf("hist not reused or count mismatch, got:\n%s", out)
	}
}

func TestOptionTranslatorAndHelpFrom(t *testing.T) {
	// Both
	cfg := applyInstrumentOptions(metrics.WithDescription("desc"), metrics.WithUnit("s"))
	help := helpFrom(cfg)
	if help != "desc [unit=s]" {
		t.Fatalf("help(both) = %q", help)
	}
	// Only desc
	cfg = applyInstrumentOptions(metrics.WithDescription("hello"))
	help = helpFrom(cfg)
	if help != "hello" {
		t.Fatalf("help(desc) = %q", help)
	}
	// Only unit
	cfg = applyInstrumentOptions(metrics.WithUnit("bytes"))
	help = helpFrom(cfg)
	if help != "unit=bytes" {
		t.Fatalf("help(unit) = %q", help)
	}
	// None
	cfg = applyInstrumentOptions()
	help = helpFrom(cfg)
	if help != "" {
		t.Fatalf("help(none) = %q", help)
	}
}

func TestCopyBuckets_IsDeepCopy(t *testing.T) {
	in := []float64{0.1, 0.2}
	cp := copyBuckets(in)
	if &in[0] == &cp[0] {
		t.Fatal("expected different underlying arrays")
	}
	in[0] = 999
	if cp[0] == 999 {
		t.Fatal("expected copy not to change when source mutated")
	}
}

// Additional sanity test: ensure Handler exposes provider-created metrics with namespace/subsystem
func TestEndToEndExposure(t *testing.T) {
	p, _ := newTestProvider(t, WithNamespace("ns"), WithSubsystem("sub"))
	p.Counter("requests_total").Add(5)

	r := httptest.NewRequest("GET", "/metrics", http.NoBody)
	w := httptest.NewRecorder()
	p.Handler().ServeHTTP(w, r)
	out := w.Body.String()
	if !strings.Contains(out, "ns_sub_requests_total 5") {
		t.Fatalf("exposed text missing expected fqname/value, got:\n%s", out)
	}
}
