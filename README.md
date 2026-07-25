# ML Model Serving Platform

Высокопроизводительная платформа для деплоя и инференса ML-моделей, построенная на Go, gRPC и Kubernetes.

## Архитектура

```
┌─────────────┐     ┌──────────────┐     ┌─────────────┐
│   Clients   │────▶│  gRPC API    │────▶│   Models    │
│  (mobile,   │     │  (Go + gRPC) │     │  (ONNX,     │
│   web)      │     │              │     │   TF)       │
└─────────────┘     └──────┬───────┘     └─────────────┘
                           │
                    ┌──────┴───────┐
                    │              │
               ┌────▼────┐   ┌────▼────┐
               │  Redis  │   │PostgreSQL│
               │  Cache  │   │  State   │
               └─────────┘   └─────────┘
```

## Технологии

| Компонент | Технология |
|-----------|-----------|
| Backend | Go 1.22, gRPC |
| Cache | Redis 7 |
| Database | PostgreSQL 15 |
| Orchestration | Kubernetes (GKE) |
| Infrastructure | Terraform |
| CI/CD | GitHub Actions |
| Monitoring | Prometheus + Grafana |
| Container | Docker (multi-stage) |

## Структура проекта

```
├── cmd/server/          # Точка входа
├── internal/
│   ├── api/             # gRPC хэндлеры
│   ├── cache/           # Redis кэш
│   ├── config/          # Конфигурация
│   ├── metrics/         # Prometheus метрики
│   └── model/           # Загрузчик моделей
├── proto/               # Protobuf схемы
├── deploy/
│   ├── k8s/             # Kubernetes манифесты
│   └── terraform/       # Инфраструктура GCP
├── .github/workflows/   # CI/CD
└── docs/                # Документация
```

## Возможности

- **Синхронный и асинхронный инференс** — gRPC API с поддержкой обоих режимов
- **Hot-reload моделей** — обновление без даунтайма
- **Кэширование** — Redis для результатов инференса
- **Auto-scaling** — HPA на CPU/Memory + GPU node pool
- **Мониторинг** — Prometheus метрики + structured logging
- **Canary deployments** — поэтапный rollout новых версий
- **Rate limiting** — защита от перегрузки

## Быстрый старт

```bash
# Локально
docker-compose up -d

# Тест gRPC запроса
grpcurl -plaintext localhost:9090 mlplatform.v1.ModelService/HealthCheck
```

## Деплой на GKE

```bash
cd deploy/terraform
terraform init
terraform apply -var="project_id=YOUR_PROJECT_ID"

# Публикация образа
gcloud builds submit --tag gcr.io/YOUR_PROJECT/ml-model-server:latest

# Деплой
kubectl apply -f deploy/k8s/
```

## Метрики

Доступны на `:9091/metrics`:

| Метрика | Описание |
|---------|----------|
| `ml_platform_predict_requests_total` | Общее количество запросов |
| `ml_platform_predict_duration_seconds` | Время инференса |
| `ml_platform_predict_latency_ms` | Задержка (мс) |
| `ml_platform_active_models` | Загруженные модели |
| `ml_platform_cache_hits_total` | Попадания в кэш |
| `ml_platform_queue_depth` | Глубина очереди |

## License

MIT
