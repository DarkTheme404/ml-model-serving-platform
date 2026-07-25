# Multi-stage build: компиляция → минимальный образ
FROM golang:1.22-alpine AS builder

RUN apk add --no-cache git ca-certificates

WORKDIR /app

# Кэшируем зависимости
COPY go.mod go.sum ./
RUN go mod download

# Собираем бинарник
COPY . .
RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 \
    go build -ldflags="-w -s" -o /ml-server ./cmd/server

# Финальный образ — ~15MB вместо ~800MB
FROM alpine:3.19

RUN apk add --no-cache ca-certificates tzdata

# Непривилегированный пользователь
RUN addgroup -S appgroup && adduser -S appuser -G appgroup

WORKDIR /app

COPY --from=builder /ml-server .
COPY --from=builder /app/deploy/k8s/model-config.yaml ./config/

# Монтируем volume для моделей
VOLUME ["/models"]

EXPOSE 8080 9090

USER appuser

ENTRYPOINT ["./ml-server"]
