//nolint:dupl // ignore similar code for different instrument types
package metricsprometheus

import (
	"errors"
	"fmt"
	"net/http"
	"sync"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"github.com/ygrebnov/metrics"
)

// Provider implements metrics.Provider using Prometheus collectors.
// Safe for concurrent use. Instruments are lazily created and cached.
type Provider struct {
	reg       prometheus.Registerer
	gath      prometheus.Gatherer
	namespace string
	subsystem string
	constLbls prometheus.Labels
	buckets   []float64

	counters   sync.Map // map[string]prometheus.Counter
	updowns    sync.Map // map[string]prometheus.Gauge
	histograms sync.Map // map[string]prometheus.Histogram
}

// Option configures the Prometheus provider.
type Option func(*Provider)

// WithRegisterer sets a custom Prometheus Registerer/Gatherer (e.g., a local *prometheus.Registry).
func WithRegisterer(r prometheus.Registerer, g prometheus.Gatherer) Option {
	return func(p *Provider) {
		if r != nil {
			p.reg = r
		}
		if g != nil {
			p.gath = g
		}
	}
}

// WithNamespace sets the Prometheus namespace prefix.
func WithNamespace(ns string) Option { return func(p *Provider) { p.namespace = ns } }

// WithSubsystem sets the Prometheus subsystem prefix.
func WithSubsystem(ss string) Option { return func(p *Provider) { p.subsystem = ss } }

// WithConstLabels applies constant labels to all instruments created by this provider.
func WithConstLabels(lbls prometheus.Labels) Option { return func(p *Provider) { p.constLbls = lbls } }

// WithBuckets sets default buckets for new histograms (default: prometheus.DefBuckets).
func WithBuckets(b []float64) Option {
	return func(p *Provider) {
		if len(b) > 0 {
			cp := make([]float64, len(b))
			copy(cp, b)
			p.buckets = cp
		}
	}
}

// NewProvider creates a Prometheus metrics provider.
// By default, it uses the global registry/gatherer and prometheus.DefBuckets.
func NewProvider(opts ...Option) *Provider {
	p := &Provider{
		reg:     prometheus.DefaultRegisterer,
		gath:    prometheus.DefaultGatherer,
		buckets: prometheus.DefBuckets,
	}
	for _, o := range opts {
		o(p)
	}
	return p
}

// Handler returns an HTTP handler suitable for /metrics.
// If you supplied a custom gatherer via WithRegisterer, it will be used.
func (p *Provider) Handler() http.Handler {
	return promhttp.HandlerFor(p.gath, promhttp.HandlerOpts{})
}

// --------------------------- metrics.Provider --------------------------------

// Counter returns a monotonically increasing counter.
// Negative adds are ignored (counters cannot decrement).
func (p *Provider) Counter(name string, opts ...metrics.InstrumentOption) metrics.Counter {
	if v, ok := p.counters.Load(name); ok {
		return &promCounter{c: v.(prometheus.Counter)}
	}
	cfg := applyInstrumentOptions(opts...)
	full := prometheus.BuildFQName(p.namespace, p.subsystem, name)

	c := prometheus.NewCounter(prometheus.CounterOpts{
		Namespace:   p.namespace,
		Subsystem:   p.subsystem,
		Name:        name,
		Help:        helpFrom(cfg),
		ConstLabels: p.constLbls,
	})
	c = p.registerOrGetCounter(full, c)
	if actual, loaded := p.counters.LoadOrStore(name, c); loaded {
		return &promCounter{c: actual.(prometheus.Counter)}
	}
	return &promCounter{c: c}
}

// UpDownCounter returns a signed counter implemented as a Gauge (+/-).
func (p *Provider) UpDownCounter(name string, opts ...metrics.InstrumentOption) metrics.UpDownCounter {
	if v, ok := p.updowns.Load(name); ok {
		return &promUpDown{g: v.(prometheus.Gauge)}
	}
	cfg := applyInstrumentOptions(opts...)
	full := prometheus.BuildFQName(p.namespace, p.subsystem, name)

	g := prometheus.NewGauge(prometheus.GaugeOpts{
		Namespace:   p.namespace,
		Subsystem:   p.subsystem,
		Name:        name,
		Help:        helpFrom(cfg),
		ConstLabels: p.constLbls,
	})
	g = p.registerOrGetGauge(full, g)
	if actual, loaded := p.updowns.LoadOrStore(name, g); loaded {
		return &promUpDown{g: actual.(prometheus.Gauge)}
	}
	return &promUpDown{g: g}
}

// Histogram returns a floating-point histogram.
func (p *Provider) Histogram(name string, opts ...metrics.InstrumentOption) metrics.Histogram {
	if v, ok := p.histograms.Load(name); ok {
		return &promHistogram{h: v.(prometheus.Histogram)}
	}
	cfg := applyInstrumentOptions(opts...)
	full := prometheus.BuildFQName(p.namespace, p.subsystem, name)

	h := prometheus.NewHistogram(prometheus.HistogramOpts{
		Namespace:   p.namespace,
		Subsystem:   p.subsystem,
		Name:        name,
		Help:        helpFrom(cfg),
		Buckets:     copyBuckets(p.buckets),
		ConstLabels: p.constLbls,
	})
	h = p.registerOrGetHistogram(full, h)
	if actual, loaded := p.histograms.LoadOrStore(name, h); loaded {
		return &promHistogram{h: actual.(prometheus.Histogram)}
	}
	return &promHistogram{h: h}
}

// --------------------------- registration helpers ----------------------------

func (p *Provider) registerOrGetCounter(fq string, c prometheus.Counter) prometheus.Counter {
	if err := p.reg.Register(c); err != nil {
		var are prometheus.AlreadyRegisteredError
		if errors.As(err, &are) {
			// Reuse existing collector if already registered
			if ec, ok2 := are.ExistingCollector.(prometheus.Counter); ok2 {
				return ec
			}
		}
		// Fall back to a pre-registered, no-op counter (0 cost) if something unexpected happened
		return prometheus.NewCounter(prometheus.CounterOpts{Name: fq})
	}
	return c
}

func (p *Provider) registerOrGetGauge(fq string, g prometheus.Gauge) prometheus.Gauge {
	if err := p.reg.Register(g); err != nil {
		var are prometheus.AlreadyRegisteredError
		if errors.As(err, &are) {
			if eg, ok2 := are.ExistingCollector.(prometheus.Gauge); ok2 {
				return eg
			}
		}
		return prometheus.NewGauge(prometheus.GaugeOpts{Name: fq})
	}
	return g
}

func (p *Provider) registerOrGetHistogram(fq string, h prometheus.Histogram) prometheus.Histogram {
	if err := p.reg.Register(h); err != nil {
		var are prometheus.AlreadyRegisteredError
		if errors.As(err, &are) {
			if eh, ok2 := are.ExistingCollector.(prometheus.Histogram); ok2 {
				return eh
			}
		}
		// create an unregistered throwaway histogram to keep call sites safe
		return prometheus.NewHistogram(prometheus.HistogramOpts{Name: fq})
	}
	return h
}

// --------------------------- instrument wrappers -----------------------------

type promCounter struct{ c prometheus.Counter }

func (pc *promCounter) Add(n int64) {
	if n <= 0 {
		// Prometheus counters cannot decrement; ignore negative values.
		return
	}
	pc.c.Add(float64(n))
}

type promUpDown struct{ g prometheus.Gauge }

func (pu *promUpDown) Add(n int64) {
	if n > 0 {
		pu.g.Add(float64(n))
	} else if n < 0 {
		pu.g.Sub(float64(-n))
	}
	// n == 0 → no-op
}

type promHistogram struct{ h prometheus.Histogram }

func (ph *promHistogram) Record(v float64) {
	ph.h.Observe(v)
}

// --------------------------- option translator --------------------------------

// applyInstrumentOptions builds a local InstrumentConfig by applying options.
func applyInstrumentOptions(opts ...metrics.InstrumentOption) metrics.InstrumentConfig {
	var cfg metrics.InstrumentConfig
	for _, o := range opts {
		if o == nil {
			continue
		}
		o(&cfg)
	}
	return cfg
}

func helpFrom(cfg metrics.InstrumentConfig) string {
	switch {
	case cfg.Description != "" && cfg.Unit != "":
		return fmt.Sprintf("%s [unit=%s]", cfg.Description, cfg.Unit)
	case cfg.Description != "":
		return cfg.Description
	case cfg.Unit != "":
		return fmt.Sprintf("unit=%s", cfg.Unit)
	default:
		return ""
	}
}

func copyBuckets(b []float64) []float64 {
	if len(b) == 0 {
		return nil
	}
	out := make([]float64, len(b))
	copy(out, b)
	return out
}
