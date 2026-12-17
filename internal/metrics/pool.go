package metrics

import (
	"time"

	"github.com/prometheus/client_golang/prometheus"
)

// PoolStats is a snapshot of database connection pool statistics. The
// composition root fills it from pgxpool.Pool.Stat(), so neither this
// package nor internal/postgres depends on the other.
type PoolStats struct {
	AcquiredConns int32
	IdleConns     int32
	TotalConns    int32
	MaxConns      int32
	// Cumulative since the pool was created.
	AcquireCount         int64
	AcquireDuration      time.Duration
	EmptyAcquireCount    int64
	CanceledAcquireCount int64
}

type poolCollector struct {
	stats func() PoolStats

	acquired, idle, total, max                *prometheus.Desc
	acquires, acquireSeconds, empty, canceled *prometheus.Desc
}

// NewPoolCollector returns a collector that reads stats at scrape time.
func NewPoolCollector(stats func() PoolStats) prometheus.Collector {
	desc := func(name, help string) *prometheus.Desc {
		return prometheus.NewDesc(prometheus.BuildFQName(namespace, "db_pool", name), help, nil, nil)
	}
	return &poolCollector{
		stats:          stats,
		acquired:       desc("acquired_connections", "Connections currently acquired by the application."),
		idle:           desc("idle_connections", "Idle connections in the pool."),
		total:          desc("total_connections", "Connections in the pool (acquired, idle and being established)."),
		max:            desc("max_connections", "Maximum pool size."),
		acquires:       desc("acquires_total", "Successful connection acquires."),
		acquireSeconds: desc("acquire_duration_seconds_total", "Total time spent waiting for successful acquires."),
		empty:          desc("empty_acquires_total", "Successful acquires that had to wait because the pool was empty (saturation signal)."),
		canceled:       desc("canceled_acquires_total", "Acquires canceled by their context, e.g. a query timeout while waiting for a connection."),
	}
}

func (c *poolCollector) Describe(ch chan<- *prometheus.Desc) {
	for _, d := range []*prometheus.Desc{c.acquired, c.idle, c.total, c.max, c.acquires, c.acquireSeconds, c.empty, c.canceled} {
		ch <- d
	}
}

func (c *poolCollector) Collect(ch chan<- prometheus.Metric) {
	s := c.stats()
	gauge := func(d *prometheus.Desc, v float64) { ch <- prometheus.MustNewConstMetric(d, prometheus.GaugeValue, v) }
	counter := func(d *prometheus.Desc, v float64) {
		ch <- prometheus.MustNewConstMetric(d, prometheus.CounterValue, v)
	}
	gauge(c.acquired, float64(s.AcquiredConns))
	gauge(c.idle, float64(s.IdleConns))
	gauge(c.total, float64(s.TotalConns))
	gauge(c.max, float64(s.MaxConns))
	counter(c.acquires, float64(s.AcquireCount))
	counter(c.acquireSeconds, s.AcquireDuration.Seconds())
	counter(c.empty, float64(s.EmptyAcquireCount))
	counter(c.canceled, float64(s.CanceledAcquireCount))
}
