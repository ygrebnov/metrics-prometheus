[![GoDoc](https://pkg.go.dev/badge/github.com/ygrebnov/metrics-prometheus)](https://pkg.go.dev/github.com/ygrebnov/metrics-prometheus)
[![Build Status](https://github.com/ygrebnov/metrics-prometheus/actions/workflows/build.yml/badge.svg)](https://github.com/ygrebnov/metrics-prometheus/actions/workflows/build.yml)
[![codecov](https://codecov.io/gh/ygrebnov/metrics-prometheus/graph/badge.svg?token=N4T1HP9WHS)](https://codecov.io/gh/ygrebnov/metrics-prometheus)
[![Go Report Card](https://goreportcard.com/badge/github.com/ygrebnov/metrics-prometheus)](https://goreportcard.com/report/github.com/ygrebnov/metrics-prometheus)

`metrics-prometheus` is a Prometheus backend for [`github.com/ygrebnov/metrics`](https://github.com/ygrebnov/metrics).`metrics-prometheus` provides a production-ready implementation of the `metrics.Provider` interface using the [Prometheus Go client library](https://github.com/prometheus/client_golang).  
It allows applications instrumented with the `metrics` package to export metrics for Prometheus and visualize them in Grafana — with zero-cost overhead when disabled and simple, idiomatic Go integration. Written by [ygrebnov](https://github.com/ygrebnov).

## Features

- **Implements** the `metrics.Provider` interface for Prometheus.
- **Lazy instrument creation** — counters, gauges, and histograms are registered on first use.
- **Thread-safe** — safe for concurrent use across goroutines.
- **Lightweight and dependency-stable** — uses `prometheus/client_golang`.
- **Supports namespaces, subsystems, const labels, and custom buckets.**
- **Zero configuration needed** — uses Prometheus defaults out of the box.
- **Compatible with Grafana dashboards** for instant visualization.

## Installation

```bash
go get github.com/ygrebnov/metrics-prometheus
```
You'll also need the core package:
```bash
go get github.com/ygrebnov/metrics
```

## Quick Start
```go
package main

import (
	"net/http"

	"github.com/ygrebnov/metrics"
	"github.com/ygrebnov/metrics-prometheus"
)

func main() {
	// Create a Prometheus-backed metrics provider
	provider := metricsprometheus.NewProvider(
		metricsprometheus.WithNamespace("app"),
		metricsprometheus.WithSubsystem("worker"),
		metricsprometheus.WithConstLabels(map[string]string{"env": "prod"}),
	)

	// Create and increment a counter
	tasks := provider.Counter("tasks_enqueued_total", metrics.WithDescription("Tasks accepted for processing"))
	tasks.Add(1)

	// Expose /metrics endpoint for Prometheus to scrape
	http.Handle("/metrics", provider.Handler())
	http.ListenAndServe(":8080", nil)
}
```

Then, start your app and visit [http://localhost:8080/metrics](http://localhost:8080/metrics) in your browser.
You'll see output like:
```text
# HELP app_worker_tasks_enqueued_total Tasks accepted for processing [unit=]
# TYPE app_worker_tasks_enqueued_total counter
app_worker_tasks_enqueued_total{env="prod"} 1
```

## How to wire with Grafana

1.Run Prometheus with a config that scrapes your app’s /metrics endpoint (e.g., [http://localhost:8080/metrics](http://localhost:8080/metrics)).

2.Add Grafana → data source: Prometheus → build dashboards using your metric names (e.g., app_worker_tasks_enqueued_total depending on your namespace/subsystem/name).

## How It Works

The Prometheus provider adapts the abstract metrics.Provider interface into Prometheus primitives:

| metrics Interface | Prometheus Instrument |
|-------------------|----------------------|
| Counter           | prometheus.Counter   |
| UpDownCounter     | prometheus.Gauge     |
| Histogram         | prometheus.Histogram |

Each instrument is registered lazily — meaning no metrics are created until actually used.
The provider stores them in internal sync.Maps for safe concurrent access.
It also gracefully handles duplicate registrations via Prometheus’s AlreadyRegisteredError.

## Namespacing and Labels

You can configure:
* **Namespace**: Prefix for metric names (e.g., `workers_`...)
* **Subsystem**: Optional second-level prefix.
* **ConstLabels**: Attached to all metrics.
* **Buckets**: Custom histogram buckets.

```go
metricsprometheus.WithNamespace("workers")
metricsprometheus.WithSubsystem("dispatcher")
metricsprometheus.WithConstLabels(prometheus.Labels{"region": "eu-west"})
metricsprometheus.WithBuckets([]float64{0.01, 0.1, 0.5, 1.0, 5.0})
```

## Examples

### Counter

```go
c := provider.Counter("http_requests_total", metrics.WithDescription("Total HTTP requests"))
c.Add(1)
```

### UpDownCounter (Gauge)

```go
g := provider.UpDownCounter("active_sessions", metrics.WithDescription("Active user sessions"))
g.Add(+1) // increment
g.Add(-1) // decrement
```

### Histogram
```go
h := provider.Histogram("latency_seconds", metrics.WithDescription("Request latency"), metrics.WithUnit("seconds"))
h.Record(0.23)
```

### Custom Registry
```go
reg := prometheus.NewRegistry()
p := metricsprometheus.NewProvider(metricsprometheus.WithRegisterer(reg, reg))
```

## Contributing

Contributions are welcome!  
Please open an [issue](https://github.com/ygrebnov/metrics-prometheus/issues) or submit a [pull request](https://github.com/ygrebnov/metrics-prometheus/pulls).

## Links

- **Repository**: [https://github.com/ygrebnov/metrics-prometheus](https://github.com/ygrebnov/metrics-prometheus)
- **Metrics core package**: [https://github.com/ygrebnov/metrics](https://github.com/ygrebnov/metrics)

## License

Distributed under the BSD-3-Clause License. See the [LICENSE](LICENSE) file for details.
