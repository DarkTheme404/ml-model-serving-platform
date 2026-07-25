# ML Model Serving Platform

Production-ready ML model serving platform built with Go, gRPC, TensorFlow Serving, and Kubernetes.

## Architecture

```
┌──────────────────────────────────────────────────────────────────────────────────────────────┐
│                              ML MODEL SERVING PLATFORM                                        │
├──────────────────────────────────────────────────────────────────────────────────────────────┤
│                                                                                              │
│   CLIENT LAYER                    API & INFERENCE LAYER                STORAGE LAYER         │
│                                                                                              │
│   ┌──────────────┐               ┌────────────────────────┐          ┌──────────────────┐    │
│   │   Mobile     │──┐            │                        │          │                  │    │
│   │   Apps       │  │            │     API Gateway        │          │   Redis Cache    │    │
│   └──────────────┘  │            │  ┌──────────────────┐ │          │   :6379          │    │
│                     │            │  │  HTTP REST API   │ │          │                  │    │
│   ┌──────────────┐  │   :8080    │  │  /api/v1/predict │ │          │  ┌────────────┐  │    │
│   │   Web Apps   │──┼───────────▶│  │  /api/v1/health  │ │──────────┼─▶│ SHA-256    │  │    │
│   └──────────────┘  │            │  │  /api/v1/models  │ │          │  │ Key Cache  │  │    │
│                     │            │  └──────────────────┘ │          │  │ TTL: 10m   │  │    │
│   ┌──────────────┐  │            │  ┌──────────────────┐ │          │  └────────────┘  │    │
│   │   CLI Tools  │──┤   :9090    │  │  gRPC API        │ │          └──────────────────┘    │
│   └──────────────┘  │            │  │  ModelService    │ │                                   │
│                     │            │  │  - Predict       │ │          ┌──────────────────┐    │
│   ┌──────────────┐  │            │  │  - PredictAsync  │ │          │                  │    │
│   │   Batch      │──┘            │  │  - GetResult     │ │          │   PostgreSQL     │    │
│   │   Jobs       │               │  │  - GetModelInfo  │ │          │   (Cloud SQL)    │    │
│   └──────────────┘               │  │  - HealthCheck   │ │          │                  │    │
│                                  │  └──────────────────┘ │          │  - model metadata│    │
│                                  └─────────────┬──────────┘          │  - audit logs    │    │
│                                                │                     │  - task history  │    │
│                                                │                     └──────────────────┘    │
│                                  ┌─────────────▼──────────┐                                  │
│                                  │    INFERENCE ENGINE    │                                  │
│                                  │  ┌──────────────────┐ │          ┌──────────────────┐    │
│                                  │  │  Sync Predict()  │ │          │                  │    │
│                                  │  │  Async Predict() │ │          │   Prometheus     │    │
│                                  │  │  Auto-Batching   │ │          │   :9091/metrics  │    │
│                                  │  └────────┬─────────┘ │          │                  │    │
│                                  │           │           │          │  - predict_total  │    │
│                                  │  ┌────────▼─────────┐ │          │  - latency_ms     │    │
│                                  │  │  Semaphore       │ │          │  - cache_hits     │    │
│                                  │  │  Concurrency: N  │ │          │  - queue_depth    │    │
│                                  │  └──────────────────┘ │          │                  │    │
│                                  └─────────────┬──────────┘          └──────────────────┘    │
│                                                │                                             │
│                                  ┌─────────────▼──────────┐                                  │
│                                  │   TF Serving (Sidecar) │                                  │
│                                  │  ┌──────────────────┐ │                                  │
│                                  │  │  gRPC :8500      │ │          ┌──────────────────┐    │
│                                  │  │  REST :8501      │ │          │                  │    │
│                                  │  │  Batching: ON    │─┼─────────▶│   GCS Bucket     │    │
│                                  │  └──────────────────┘ │          │   /models/       │    │
│                                  └────────────────────────┘          │   SavedModel     │    │
│                                                                     │                  │    │
│                                                                     └──────────────────┘    │
│                                                                                              │
│   ┌─────────────────────────────────────────────────────────────────────────────────────────┐ │
│   │                              DATA FLOW                                                  │ │
│   │                                                                                         │ │
│   │   Client ──▶ HTTP/gRPC ──▶ API ──▶ Redis Cache ──▶ [HIT] ──▶ Response                  │ │
│   │      │                      │         │                                                │ │
│   │      │                      │         └── [MISS] ──▶ Inference Engine ──▶ TF Serving   │ │
│   │      │                      │                                      │                   │ │
│   │      │                      │                                      ▼                   │ │
│   │      │                      │                                 GCS Model Store           │ │
│   │      │                      │                                                                              │ │
│   │      └── Async Request ─────┴──▶ Queue ──▶ Batch Worker ──▶ Result Store ──▶ Poll      │ │
│   └─────────────────────────────────────────────────────────────────────────────────────────┘ │
│                                                                                              │
└──────────────────────────────────────────────────────────────────────────────────────────────┘
```

## Tech Stack

| Component | Technology |
|-----------|-----------|
| Backend | Go 1.22, gRPC |
| ML Inference | TensorFlow Serving |
| Cache | Redis 7 (Memorystore) |
| Database | PostgreSQL 15 (Cloud SQL) |
| Orchestration | Kubernetes (GKE) |
| Infrastructure | Terraform |
| CI/CD | GitHub Actions |
| Monitoring | Prometheus + Grafana |
| Container | Docker (multi-stage) |

## Project Structure

```
├── cmd/server/              # Application entrypoint
│   └── main.go              # HTTP + gRPC server bootstrap
├── internal/
│   ├── api/                 # gRPC + HTTP REST handlers
│   │   ├── server.go        # gRPC service implementation
│   │   ├── grpc_service.go  # gRPC service registration
│   │   ├── handler.go       # HTTP REST API handlers
│   │   └── proto.go         # Proto types (generated in prod)
│   ├── cache/               # Redis prediction cache
│   │   ├── cache.go         # SHA-256 keyed cache
│   │   └── cache_test.go    # Cache tests
│   ├── config/              # Env-based configuration
│   │   └── config.go        # Load() from env vars
│   ├── metrics/             # Prometheus metrics
│   │   └── metrics.go       # Pre-defined counters/histograms
│   ├── ml/                  # ML inference layer
│   │   ├── tensorflow.go    # TF Serving gRPC client
│   │   ├── tensorflow_test.go
│   │   ├── inference.go     # Inference engine (sync/async/batch)
│   │   └── inference_test.go
│   └── model/               # Model loader (hot-reload)
│       ├── loader.go        # Load/version/reload models
│       └── loader_test.go   # Loader tests
├── deploy/
│   ├── k8s/
│   │   ├── deployment.yaml  # App + TF Serving sidecar
│   │   └── serving.yaml     # Standalone TF Serving deployment
│   └── terraform/           # GCP infrastructure (GKE, Redis, SQL)
│       └── main.tf          # GKE cluster, node pools, Cloud SQL
├── proto/                   # Protobuf definitions
│   └── ml_platform.proto    # ModelService proto
├── .github/workflows/       # CI/CD pipelines
├── Dockerfile               # Multi-stage Docker build
├── Makefile                 # Build, test, deploy targets
└── .golangci.yml            # Linter configuration
```

## Features

- **Dual API** — gRPC (high-performance) + REST (integrations)
- **Inference Engine** — Sync/async modes with automatic batching and concurrency control
- **TF Serving Integration** — Production-grade ML model serving via gRPC
- **Hot-reload** — Models updated without downtime
- **Redis Caching** — SHA-256 keyed inference result cache with TTL
- **Auto-scaling** — HPA on CPU/Memory, GPU node pools
- **Monitoring** — Prometheus metrics + structured logging
- **Canary Deployments** — Gradual rollout of new model versions
- **Health Checks** — Kubernetes liveness/readiness/startup probes

## Quick Start

### Local Development

```bash
# Start Redis
docker run -d -p 6379:6379 redis:7

# Start TF Serving (optional)
docker run -d -p 8500:8500 -p 8501:8501 \
  -v /path/to/model:/models/default \
  tensorflow/serving --model_name=default --model_base_path=/models/default

# Run the server
make run-local
```

### Build

```bash
make build          # Build binary
make test           # Run tests
make lint           # Run linter
make docker         # Build Docker image
```

### Deploy to GKE

```bash
# Infrastructure
make tf-init
make tf-apply GCP_PROJECT_ID=your-project

# Application
make docker-push
make deploy
```

## API

### REST Endpoints

| Method | Endpoint | Description |
|--------|----------|-------------|
| `POST` | `/api/v1/predict` | Synchronous prediction |
| `POST` | `/api/v1/predict/async` | Asynchronous prediction |
| `GET` | `/api/v1/tasks/{taskId}` | Get async task result |
| `GET` | `/api/v1/models` | List loaded models |
| `GET` | `/api/v1/models/{modelId}` | Get model info |
| `GET` | `/api/v1/health` | Health check |

### gRPC Services

| Service | Method | Description |
|---------|--------|-------------|
| `ModelService` | `Predict` | Synchronous prediction |
| `ModelService` | `PredictAsync` | Asynchronous prediction |
| `ModelService` | `GetResult` | Get async result |
| `ModelService` | `GetModelInfo` | Model metadata |
| `ModelService` | `HealthCheck` | Health check |

### Example Request

```bash
# REST
curl -X POST http://localhost:8080/api/v1/predict \
  -H "Content-Type: application/json" \
  -d '{"model_id": "resnet50", "data": [0.1, 0.2, 0.3], "input_type": "IMAGE"}'

# gRPC
grpcurl -plaintext -d '{"model_id":"resnet50","data":"AQID"}' \
  localhost:9090 mlplatform.v1.ModelService/Predict
```

## Metrics

Available at `:9091/metrics`:

| Metric | Description |
|--------|-------------|
| `ml_platform_predict_requests_total` | Total predict requests |
| `ml_platform_predict_duration_seconds` | Inference duration |
| `ml_platform_predict_latency_ms` | Latency histogram |
| `ml_platform_active_models` | Loaded model count |
| `ml_platform_cache_hits_total` | Cache hits |
| `ml_platform_cache_misses_total` | Cache misses |
| `ml_platform_queue_depth` | Async queue depth |
| `ml_platform_rate_limit_rejected_total` | Rate-limited requests |

## Configuration

All configuration via environment variables:

| Variable | Default | Description |
|----------|---------|-------------|
| `PORT` | `8080` | HTTP port |
| `GRPC_PORT` | `9090` | gRPC port |
| `REDIS_ADDR` | `localhost:6379` | Redis address |
| `DATABASE_URL` | `postgres://...` | PostgreSQL DSN |
| `MODELS_DIR` | `/models` | Model directory |
| `TF_SERVING_ADDR` | `localhost:8500` | TF Serving gRPC |
| `METRICS_PORT` | `9091` | Prometheus port |
| `ENV` | `production` | Environment |
| `LOG_LEVEL` | `info` | Log level |

## License

MIT
