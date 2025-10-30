// Package metricsprometheus provides a Prometheus-backed implementation of
// the github.com/ygrebnov/metrics.Provider interface.
//
// # Overview
//
// This package implements the metrics.Provider interface using Prometheus
// client primitives. It allows metrics created via the unified `metrics` API
// to be exposed for scraping by Prometheus and visualized in Grafana.
//
// It is designed for applications or libraries that use github.com/ygrebnov/metrics
// for instrumentation and want to export these metrics to Prometheus.
//
// The provider is safe for concurrent use and lazily creates instruments (counters,
// gauges, histograms) when they are first requested.
//
// # Usage Example
//
//	import (
//	    "net/http"
//	    "github.com/ygrebnov/metrics"
//	    "github.com/ygrebnov/metrics-prometheus"
//	)
//
//	func main() {
//	    // Create a Prometheus provider with optional configuration
//	    p := metricsprometheus.NewProvider(
//	        metricsprometheus.WithNamespace("workers"),
//	        metricsprometheus.WithSubsystem("controller"),
//	        metricsprometheus.WithConstLabels(map[string]string{"env": "prod"}),
//	    )
//
//	    // Inject into the metrics system
//	    myCounter := p.Counter("tasks_enqueued_total", metrics.WithDescription("Total enqueued tasks"))
//	    myCounter.Add(1)
//
//	    // Expose /metrics endpoint for Prometheus to scrape
//	    http.Handle("/metrics", p.Handler())
//	    http.ListenAndServe(":8080", nil)
//	}
//
// # Provider Interface
//
// The metrics.Provider interface defines how different metric backends can be plugged in.
//
// Example (simplified for quick reference):
//
//	type Provider interface {
//	    Counter(name string, opts ...InstrumentOption) Counter
//	    UpDownCounter(name string, opts ...InstrumentOption) UpDownCounter
//	    Histogram(name string, opts ...InstrumentOption) Histogram
//	}
//
// The Prometheus implementation maps these instruments as follows:
//   - Counter → prometheus.Counter
//   - UpDownCounter → prometheus.Gauge
//   - Histogram → prometheus.Histogram
//
// # Instrument Interfaces
//
// The core instrument interfaces used by github.com/ygrebnov/metrics are:
//
//	type Counter interface {
//	    Add(n int64)
//	}
//
//	type UpDownCounter interface {
//	    Add(n int64)
//	}
//
//	type Histogram interface {
//	    Record(v float64)
//	}
//
// These are minimal abstractions over Prometheus primitives. `Counter.Add`
// ignores negative values (since Prometheus counters are monotonic), and
// `UpDownCounter.Add` is implemented using a Gauge that supports positive and
// negative increments.
//
// # Configuration Options
//
// The following options configure the provider’s behavior:
//
//   - WithRegisterer(r, g): use a custom Prometheus Registerer and Gatherer.
//   - WithNamespace(ns): prefix metrics with a namespace.
//   - WithSubsystem(ss): add a subsystem component to metric names.
//   - WithConstLabels(labels): attach constant labels to all instruments.
//   - WithBuckets(buckets): override default histogram buckets.
//
// # Design Notes
//
//   - Instruments are lazily created and cached in sync.Maps.
//   - AlreadyRegistered collectors are reused to avoid registration panics.
//   - Histograms deep-copy their bucket slice to avoid accidental sharing.
//   - A simple help string is generated from description and unit metadata.
//   - The provider is zero-cost when idle—no background goroutines or samples.
//
// # Example Output
//
// When you expose `/metrics`, Prometheus will scrape data like:
//
//	# HELP workers_controller_tasks_enqueued_total Total enqueued tasks [unit=tasks]
//	# TYPE workers_controller_tasks_enqueued_total counter
//	workers_controller_tasks_enqueued_total{env="prod"} 42
//
// # Custom Implementations
//
// Other backends (e.g., ClickHouse, OTEL, custom dashboards) can implement
// the same metrics.Provider interface. This Prometheus implementation serves
// as a reference for concurrency safety, lazy initialization, and naming.
//
// See also:
//   - github.com/ygrebnov/metrics
//   - github.com/prometheus/client_golang
package metricsprometheus
