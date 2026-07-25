package metrics

import (
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
)

// Предустановленные метрики для Prometheus.
// Все метрики следуют naming convention: ml_platform_<subsystem>_<name>.
var (
	// PredictRequestsTotal — общее количество запросов на инференс.
	PredictRequestsTotal = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Name: "ml_platform_predict_requests_total",
			Help: "Total number of predict requests",
		},
		[]string{"model_id", "status", "input_type"},
	)

	// PredictDurationSeconds — время выполнения инференса.
	PredictDurationSeconds = promauto.NewHistogramVec(
		prometheus.HistogramOpts{
			Name:    "ml_platform_predict_duration_seconds",
			Help:    "Duration of predict requests in seconds",
			Buckets: []float64{0.001, 0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1, 2.5, 5, 10},
		},
		[]string{"model_id", "status"},
	)

	// PredictLatencyHistogram — гистограмма задержки (мс).
	PredictLatencyHistogram = promauto.NewHistogramVec(
		prometheus.HistogramOpts{
			Name:    "ml_platform_predict_latency_ms",
			Help:    "Predict latency in milliseconds",
			Buckets: []float64{1, 5, 10, 25, 50, 100, 250, 500, 1000, 2500, 5000},
		},
		[]string{"model_id"},
	)

	// ActiveModels — количество загруженных моделей.
	ActiveModels = promauto.NewGauge(
		prometheus.GaugeOpts{
			Name: "ml_platform_active_models",
			Help: "Number of currently loaded models",
		},
	)

	// ModelSizeBytes — размер загруженных моделей.
	ModelSizeBytes = promauto.NewGaugeVec(
		prometheus.GaugeOpts{
			Name: "ml_platform_model_size_bytes",
			Help: "Size of loaded models in bytes",
		},
		[]string{"model_id", "version"},
	)

	// CacheHits — количество попаданий в кэш.
	CacheHits = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Name: "ml_platform_cache_hits_total",
			Help: "Total cache hits",
		},
		[]string{"model_id"},
	)

	// CacheMisses — количество промахов кэша.
	CacheMisses = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Name: "ml_platform_cache_misses_total",
			Help: "Total cache misses",
		},
		[]string{"model_id"},
	)

	// QueueDepth — глубина очереди асинхронных задач.
	QueueDepth = promauto.NewGauge(
		prometheus.GaugeOpts{
			Name: "ml_platform_queue_depth",
			Help: "Current depth of async prediction queue",
		},
	)

	// RateLimitRejected — отброшенные запросы по rate limiter.
	RateLimitRejected = promauto.NewCounter(
		prometheus.CounterOpts{
			Name: "ml_platform_rate_limit_rejected_total",
			Help: "Total requests rejected by rate limiter",
		},
	)

	// ErrorRate — текущий уровень ошибок (5xx).
	ErrorRate = promauto.NewGaugeVec(
		prometheus.GaugeOpts{
			Name: "ml_platform_error_rate",
			Help: "Current error rate (ratio of 5xx responses)",
		},
		[]string{"model_id"},
	)
)
