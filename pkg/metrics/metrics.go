package metrics

import (
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
)

// Metrics는 애플리케이션의 모든 Prometheus 메트릭을 보유합니다.
type Metrics struct {
	// 작업 처리 메트릭
	JobProcessedTotal *prometheus.CounterVec
	JobFailedTotal    *prometheus.CounterVec
	JobDuration       *prometheus.HistogramVec
	JobRetryTotal     prometheus.Counter
	JobDeadTotal      prometheus.Counter

	// 큐 메트릭
	QueueDepth *prometheus.GaugeVec

	// HTTP 메트릭
	HTTPRequestsTotal   *prometheus.CounterVec
	HTTPRequestDuration *prometheus.HistogramVec

	// 워커 메트릭
	WorkerActiveCount prometheus.Gauge
}

// New는 모든 Prometheus 메트릭을 생성하고 등록합니다.
func New() *Metrics {
	return &Metrics{
		JobProcessedTotal: promauto.NewCounterVec(
			prometheus.CounterOpts{
				Namespace: "gosync",
				Name:      "job_processed_total",
				Help:      "Total number of jobs processed",
			},
			[]string{"status"},
		),
		JobFailedTotal: promauto.NewCounterVec(
			prometheus.CounterOpts{
				Namespace: "gosync",
				Name:      "job_failed_total",
				Help:      "Total number of jobs that failed",
			},
			[]string{"reason"},
		),
		JobDuration: promauto.NewHistogramVec(
			prometheus.HistogramOpts{
				Namespace: "gosync",
				Name:      "job_duration_seconds",
				Help:      "Duration of job processing in seconds",
				Buckets:   prometheus.DefBuckets,
			},
			[]string{"status"},
		),
		JobRetryTotal: promauto.NewCounter(
			prometheus.CounterOpts{
				Namespace: "gosync",
				Name:      "job_retry_total",
				Help:      "Total number of job retries",
			},
		),
		JobDeadTotal: promauto.NewCounter(
			prometheus.CounterOpts{
				Namespace: "gosync",
				Name:      "job_dead_total",
				Help:      "Total number of jobs moved to dead letter queue",
			},
		),
		QueueDepth: promauto.NewGaugeVec(
			prometheus.GaugeOpts{
				Namespace: "gosync",
				Name:      "queue_depth",
				Help:      "Current number of jobs in the queue",
			},
			[]string{"queue"},
		),
		HTTPRequestsTotal: promauto.NewCounterVec(
			prometheus.CounterOpts{
				Namespace: "gosync",
				Name:      "http_requests_total",
				Help:      "Total number of HTTP requests",
			},
			[]string{"method", "path", "status_code"},
		),
		HTTPRequestDuration: promauto.NewHistogramVec(
			prometheus.HistogramOpts{
				Namespace: "gosync",
				Name:      "http_request_duration_seconds",
				Help:      "Duration of HTTP requests in seconds",
				Buckets:   prometheus.DefBuckets,
			},
			[]string{"method", "path"},
		),
		WorkerActiveCount: promauto.NewGauge(
			prometheus.GaugeOpts{
				Namespace: "gosync",
				Name:      "worker_active_count",
				Help:      "Number of currently active workers processing jobs",
			},
		),
	}
}
