package main

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"github.com/prometheus/client_golang/prometheus/promhttp"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"golang.org/x/sync/errgroup"

	"github.com/DarkTheme404/ml-model-serving-platform/internal/api"
	"github.com/DarkTheme404/ml-model-serving-platform/internal/cache"
	"github.com/DarkTheme404/ml-model-serving-platform/internal/config"
	"github.com/DarkTheme404/ml-model-serving-platform/internal/ml"
	"github.com/DarkTheme404/ml-model-serving-platform/internal/model"
)

func main() {
	logger := initLogger()
	defer logger.Sync()

	cfg, err := config.Load()
	if err != nil {
		logger.Fatal("failed to load config", zap.Error(err))
	}

	loader := model.NewLoader(cfg.Model.ModelsDir, logger)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	logger.Info("loading models...")
	if err := loader.LoadAll(ctx); err != nil {
		logger.Warn("some models failed to load", zap.Error(err))
	}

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

	inferenceEngine, err := ml.NewInferenceEngine(ml.InferenceConfig{
		TFAddr:        cfg.TFServing.Addr,
		BatchSize:     32,
		BatchTimeout:  10 * time.Millisecond,
		MaxConcurrent: cfg.Model.MaxConcurrent,
		Logger:        logger,
	})
	if err != nil {
		logger.Warn("failed to create inference engine, running in local mode", zap.Error(err))
	}
	if inferenceEngine != nil {
		defer inferenceEngine.Close()
	}

	httpHandler := api.NewHandler(loader, redisCache, inferenceEngine, logger)

	mux := http.NewServeMux()
	mux.Handle(cfg.Metrics.Path, promhttp.Handler())
	httpHandler.RegisterRoutes(mux)
	mux.HandleFunc("/healthz", handleHealthz(loader, redisCache))
	mux.HandleFunc("/readyz", handleReadyz(loader, redisCache, inferenceEngine))

	httpServer := &http.Server{
		Addr:         fmt.Sprintf(":%d", cfg.Metrics.Port),
		Handler:      mux,
		ReadTimeout:  15 * time.Second,
		WriteTimeout: 30 * time.Second,
		IdleTimeout:  60 * time.Second,
	}

	g, ctx := errgroup.WithContext(ctx)

	g.Go(func() error {
		logger.Info("http server starting", zap.Int("port", cfg.Metrics.Port))
		if err := httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			return fmt.Errorf("http server: %w", err)
		}
		return nil
	})

	g.Go(func() error {
		return api.RegisterGRPCServer(ctx, cfg, loader, redisCache, logger)
	})

	g.Go(func() error {
		return waitForSignal(ctx, cancel, httpServer, logger)
	})

	g.Go(func() error {
		return refreshModels(ctx, loader, logger)
	})

	if err := g.Wait(); err != nil {
		logger.Info("server stopped", zap.Error(err))
	} else {
		logger.Info("server stopped gracefully")
	}
}

func initLogger() *zap.Logger {
	logLevel := zap.InfoLevel
	if os.Getenv("LOG_LEVEL") == "debug" {
		logLevel = zap.DebugLevel
	}

	cfg := zap.Config{
		Level:       zap.NewAtomicLevelAt(logLevel),
		Development: os.Getenv("ENV") == "development",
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

func handleHealthz(loader *model.Loader, c *cache.PredictorCache) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")

		models := loader.List()
		if len(models) == 0 {
			w.WriteHeader(http.StatusServiceUnavailable)
			fmt.Fprint(w, `{"status":"not ready","reason":"no models loaded"}`)
			return
		}

		w.WriteHeader(http.StatusOK)
		fmt.Fprintf(w, `{"status":"ok","models":%d}`, len(models))
	}
}

func handleReadyz(loader *model.Loader, c *cache.PredictorCache, engine *ml.InferenceEngine) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")

		checks := map[string]string{}
		ready := true

		models := loader.List()
		if len(models) == 0 {
			checks["models"] = "no models loaded"
			ready = false
		} else {
			checks["models"] = fmt.Sprintf("%d loaded", len(models))
		}

		if engine != nil {
			checks["inference"] = "ok"
			checks["queue_depth"] = fmt.Sprintf("%d", engine.QueueDepth())
		} else {
			checks["inference"] = "local mode"
		}

		if !ready {
			w.WriteHeader(http.StatusServiceUnavailable)
		}

		resp := fmt.Sprintf(`{"status":"%s","checks":%s}`, boolToStatus(ready), mustMarshal(checks))
		fmt.Fprint(w, resp)
	}
}

func waitForSignal(ctx context.Context, cancel context.CancelFunc, httpServer *http.Server, logger *zap.Logger) error {
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)

	select {
	case sig := <-sigCh:
		logger.Info("received signal, shutting down", zap.String("signal", sig.String()))
	case <-ctx.Done():
		return nil
	}

	cancel()

	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer shutdownCancel()

	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		if err := httpServer.Shutdown(shutdownCtx); err != nil {
			logger.Error("http server shutdown error", zap.Error(err))
		}
	}()

	wg.Wait()
	return nil
}

func refreshModels(ctx context.Context, loader *model.Loader, logger *zap.Logger) error {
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
}

func boolToStatus(b bool) string {
	if b {
		return "ok"
	}
	return "not ready"
}

func mustMarshal(v interface{}) string {
	return fmt.Sprintf("%v", v)
}
