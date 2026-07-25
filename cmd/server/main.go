package main

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/prometheus/client_golang/prometheus/promhttp"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"golang.org/x/sync/errgroup"

	"github.com/DarkTheme404/ml-model-serving-platform/internal/cache"
	"github.com/DarkTheme404/ml-model-serving-platform/internal/config"
	"github.com/DarkTheme404/ml-model-serving-platform/internal/model"
)

func main() {
	// Инициализация логгера.
	logger := initLogger()
	defer logger.Sync()

	// Загрузка конфигурации.
	cfg, err := config.Load()
	if err != nil {
		logger.Fatal("failed to load config", zap.Error(err))
	}

	// Инициализация загрузчика моделей.
	loader := model.NewLoader(cfg.Model.ModelsDir, logger)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	logger.Info("loading models...")
	if err := loader.LoadAll(ctx); err != nil {
		logger.Warn("some models failed to load", zap.Error(err))
	}

	// Подключение к Redis.
	redisCache, err := cache.NewPredictorCache(
		cfg.Redis.Addr,
		cfg.Redis.Password,
		cfg.Redis.DB,
		10*time.Minute,
	)
	if err != nil {
		logger.Fatal("failed to connect to redis", zap.Error(err))
	}
	defer redisCache.Close()

	// Запуск HTTP-сервера для метрик и health check.
	mux := http.NewServeMux()
	mux.Handle(cfg.Metrics.Path, promhttp.Handler())
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		fmt.Fprint(w, `{"status":"ok"}`)
	})
	mux.HandleFunc("/readyz", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		fmt.Fprint(w, `{"status":"ready"}`)
	})

	httpServer := &http.Server{
		Addr:         fmt.Sprintf(":%d", cfg.Metrics.Port),
		Handler:      mux,
		ReadTimeout:  5 * time.Second,
		WriteTimeout: 10 * time.Second,
	}

	// Graceful shutdown через errgroup.
	g, ctx := errgroup.WithContext(ctx)

	// HTTP-сервер (метрики + health).
	g.Go(func() error {
		logger.Info("metrics server starting", zap.Int("port", cfg.Metrics.Port))
		if err := httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			return fmt.Errorf("metrics server: %w", err)
		}
		return nil
	})

	// gRPC-сервер (основной API).
	g.Go(func() error {
		return runGRPCServer(cfg, loader, redisCache, logger)
	})

	// Обработка сигналов ОС.
	g.Go(func() error {
		sigCh := make(chan os.Signal, 1)
		signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
		sig := <-sigCh
		logger.Info("received signal, shutting down", zap.String("signal", sig.String()))
		cancel()

		shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer shutdownCancel()
		_ = httpServer.Shutdown(shutdownCtx)
		return nil
	})

	// Обновление моделей каждые 5 минут.
	g.Go(func() error {
		ticker := time.NewTicker(5 * time.Minute)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return nil
			case <-ticker.C:
				logger.Info("refreshing models...")
				if err := loader.LoadAll(ctx); err != nil {
					logger.Warn("model refresh failed", zap.Error(err))
				}
			}
		}
	})

	if err := g.Wait(); err != nil {
		logger.Info("server stopped", zap.Error(err))
	} else {
		logger.Info("server stopped gracefully")
	}
}

// initLogger создаёт структурированный JSON-логгер.
func initLogger() *zap.Logger {
	cfg := zap.Config{
		Level:       zap.NewAtomicLevelAt(zapcore.InfoLevel),
		Development: false,
		Encoding:    "json",
		EncoderConfig: zapcore.EncoderConfig{
			TimeKey:        "ts",
			LevelKey:       "level",
			NameKey:        "logger",
			CallerKey:      "caller",
			MessageKey:     "msg",
			StacktraceKey:  "stacktrace",
			LineEnding:     zapcore.DefaultLineEnding,
			EncodeLevel:    zapcore.LowercaseLevelEncoder,
			EncodeTime:     zapcore.ISO8601TimeEncoder,
			EncodeDuration: zapcore.SecondsDurationEncoder,
			EncodeCaller:   zapcore.ShortCallerEncoder,
		},
		OutputPaths:      []string{"stdout"},
		ErrorOutputPaths: []string{"stderr"},
	}

	logger, err := cfg.Build()
	if err != nil {
		panic(fmt.Sprintf("init logger: %v", err))
	}
	return logger
}

// runGRPCServer запускает gRPC-сервер.
func runGRPCServer(cfg *config.Config, loader *model.Loader, redisCache *cache.PredictorCache, logger *zap.Logger) error {
	addr := fmt.Sprintf(":%d", cfg.Server.GRPCPort)
	lis, err := net.Listen("tcp", addr)
	if err != nil {
		return fmt.Errorf("listen %s: %w", addr, err)
	}

	logger.Info("gRPC server starting", zap.String("addr", addr))

	// В реальном проекте здесь регистрация gRPC-сервисов.
	// grpcServer := grpc.NewServer(...)
	// proto.RegisterModelServiceServer(grpcServer, api.NewServer(loader, redisCache, logger))

	// Заглушка для демонстрации структуры.
	if err := lis.Close(); err != nil {
		return err
	}

	return nil
}
