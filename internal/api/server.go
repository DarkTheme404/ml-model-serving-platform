package api

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"sync"
	"time"

	"go.uber.org/zap"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/DarkTheme404/ml-model-serving-platform/internal/cache"
	"github.com/DarkTheme404/ml-model-serving-platform/internal/metrics"
	"github.com/DarkTheme404/ml-model-serving-platform/internal/model"
)

// Server реализует gRPC API для инференса ML-моделей.
type Server struct {
	logger *zap.Logger
	loader *model.Loader
	cache  *cache.PredictorCache

	// asyncTasks хранит результаты асинхронных задач.
	mu         sync.RWMutex
	asyncTasks map[string]*asyncTask
}

type asyncTask struct {
	ID        string
	Status    string
	Result    *PredictResult
	CreatedAt time.Time
}

type PredictResult struct {
	Predictions []Prediction
	LatencyMs   int64
	ModelVer    string
}

type Prediction struct {
	Label      string
	Confidence float32
	Metadata   map[string]string
}

// NewServer создаёт новый экземпляр API сервера.
func NewServer(loader *model.Loader, c *cache.PredictorCache, logger *zap.Logger) *Server {
	return &Server{
		logger:     logger,
		loader:     loader,
		cache:      c,
		asyncTasks: make(map[string]*asyncTask),
	}
}

// Predict выполняет синхронный инференс модели.
func (s *Server) Predict(ctx context.Context, req *PredictRequest) (*PredictResponse, error) {
	start := time.Now()
	requestID := req.RequestId
	if requestID == "" {
		requestID = generateRequestID()
	}

	// Пытаемся получить из кэша.
	if cached, err := s.cache.Get(ctx, req.ModelId, req.Data); err == nil && cached != nil {
		s.logger.Debug("cache hit",
			zap.String("request_id", requestID),
			zap.String("model_id", req.ModelId),
		)
		return s.buildResponse(requestID, cached), nil
	}

	// Загружаем модель.
	m, err := s.loader.Get(req.ModelId, req.Version)
	if err != nil {
		metrics.PredictRequestsTotal.WithLabelValues(req.ModelId, "model_not_found", req.InputType.String()).Inc()
		return &PredictResponse{
			RequestId:    requestID,
			ModelId:      req.ModelId,
			Status:       PredictStatus_PREDICT_STATUS_MODEL_NOT_FOUND,
			ErrorMessage: err.Error(),
		}, nil
	}

	// Выполняем инференс.
	predictions, err := s.runInference(ctx, m, req)
	if err != nil {
		metrics.PredictRequestsTotal.WithLabelValues(req.ModelId, "error", req.InputType.String()).Inc()
		return &PredictResponse{
			RequestId:    requestID,
			ModelId:      req.ModelId,
			Status:       PredictStatus_PREDICT_STATUS_ERROR,
			ErrorMessage: err.Error(),
		}, nil
	}

	latency := time.Since(start).Milliseconds()
	result := &PredictResult{
		Predictions: predictions,
		LatencyMs:   latency,
		ModelVer:    m.Version,
	}

	// Сохраняем в кэш.
	_ = s.cache.Set(ctx, req.ModelId, req.Data, &cache.CachedResult{
		Predictions: toCachedPredictions(predictions),
		LatencyMs:   latency,
		ModelVer:    m.Version,
	})

	// Обновляем метрики.
	metrics.PredictRequestsTotal.WithLabelValues(req.ModelId, "ok", req.InputType.String()).Inc()
	metrics.PredictDurationSeconds.WithLabelValues(req.ModelId, "ok").Observe(time.Since(start).Seconds())
	metrics.PredictLatencyHistogram.WithLabelValues(req.ModelId).Observe(float64(latency))

	return &PredictResponse{
		RequestId:    requestID,
		ModelId:      req.ModelId,
		ModelVersion: m.Version,
		Status:       PredictStatus_PREDICT_STATUS_OK,
		Predictions:  toProtoPredictions(predictions),
		LatencyMs:   latency,
		TraceId:     requestID,
	}, nil
}

// PredictAsync ставит задачу в очередь и возвращает task_id.
func (s *Server) PredictAsync(ctx context.Context, req *PredictRequest) (*PredictTaskResponse, error) {
	taskID := generateRequestID()

	s.mu.Lock()
	s.asyncTasks[taskID] = &asyncTask{
		ID:        taskID,
		Status:    "pending",
		CreatedAt: time.Now(),
	}
	s.mu.Unlock()

	// Запускаем инференс в фоне.
	go func() {
		resp, err := s.Predict(ctx, req)
		s.mu.Lock()
		defer s.mu.Unlock()

		task := s.asyncTasks[taskID]
		if task == nil {
			return
		}

		if err != nil {
			task.Status = "failed"
			return
		}

		task.Status = "completed"
		task.Result = &PredictResult{
			Predictions: fromProtoPredictions(resp.Predictions),
			LatencyMs:   resp.LatencyMs,
			ModelVer:    resp.ModelVersion,
		}
	}()

	return &PredictTaskResponse{
		TaskId: taskID,
		Status: "pending",
	}, nil
}

// GetResult возвращает результат асинхронной задачи.
func (s *Server) GetResult(ctx context.Context, req *GetResultRequest) (*PredictResponse, error) {
	s.mu.RLock()
	task, ok := s.asyncTasks[req.TaskId]
	s.mu.RUnlock()

	if !ok {
		return nil, status.Errorf(codes.NotFound, "task %s not found", req.TaskId)
	}

	switch task.Status {
	case "pending":
		return &PredictResponse{
			RequestId: task.ID,
			Status:    PredictStatus_PREDICT_STATUS_OK,
			ErrorMessage: "task is still processing",
		}, nil
	case "failed":
		return &PredictResponse{
			RequestId: task.ID,
			Status:    PredictStatus_PREDICT_STATUS_ERROR,
			ErrorMessage: "task failed",
		}, nil
	case "completed":
		return &PredictResponse{
			RequestId:    task.ID,
			Status:       PredictStatus_PREDICT_STATUS_OK,
			Predictions:  toProtoPredictions(task.Result.Predictions),
			LatencyMs:   task.Result.LatencyMs,
			ModelVersion: task.Result.ModelVer,
		}, nil
	default:
		return nil, status.Errorf(codes.Internal, "unknown task status: %s", task.Status)
	}
}

// GetModelInfo возвращает информацию о модели.
func (s *Server) GetModelInfo(ctx context.Context, req *GetModelInfoRequest) (*ModelInfoResponse, error) {
	m, err := s.loader.Get(req.ModelId, "")
	if err != nil {
		return nil, status.Errorf(codes.NotFound, "model %s not found", req.ModelId)
	}

	return &ModelInfoResponse{
		ModelId:      m.ID,
		CurrentVersion: m.Version,
	}, nil
}

// HealthCheck проверяет здоровье сервиса.
func (s *Server) HealthCheck(ctx context.Context, req *HealthCheckRequest) (*HealthCheckResponse, error) {
	components := map[string]string{
		"model_loader": "ok",
		"cache":        "ok",
	}

	return &HealthCheckResponse{
		Ready:      true,
		Live:       true,
		Components: components,
	}, nil
}

// runInference — заглушка для реального инференса ML-модели.
// В продакшене здесь будет вызов ONNX Runtime / TensorFlow Serving.
func (s *Server) runInference(ctx context.Context, m *model.LoadedModel, req *PredictRequest) ([]Prediction, error) {
	// Симуляция задержки инференса (5-50ms).
	time.Sleep(time.Duration(5+time.Now().UnixNano()%45) * time.Millisecond)

	// Демо-результаты. В реальном проекте — вызов ML-модели.
	predictions := []Prediction{
		{Label: "high_quality", Confidence: 0.92, Metadata: map[string]string{"model": m.ID}},
		{Label: "face_detected", Confidence: 0.87},
		{Label: "blurry", Confidence: 0.03},
	}

	return predictions, nil
}

func (s *Server) buildResponse(requestID string, cached *cache.CachedResult) *PredictResponse {
	predictions := make([]*Prediction, len(cached.Predictions))
	for i, p := range cached.Predictions {
		predictions[i] = &Prediction{
			Label:      p.Label,
			Confidence: p.Confidence,
			Metadata:   p.Metadata,
		}
	}
	return &PredictResponse{
		RequestId:    requestID,
		Status:       PredictStatus_PREDICT_STATUS_OK,
		Predictions:  predictions,
		LatencyMs:   cached.LatencyMs,
		ModelVersion: cached.ModelVer,
	}
}

func generateRequestID() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func toProtoPredictions(preds []Prediction) []*Prediction {
	result := make([]*Prediction, len(preds))
	for i, p := range preds {
		result[i] = &Prediction{
			Label:      p.Label,
			Confidence: p.Confidence,
			Metadata:   p.Metadata,
		}
	}
	return result
}

func fromProtoPredictions(preds []*Prediction) []Prediction {
	result := make([]Prediction, len(preds))
	for i, p := range preds {
		result[i] = Prediction{
			Label:      p.Label,
			Confidence: p.Confidence,
			Metadata:   p.Metadata,
		}
	}
	return result
}

func toCachedPredictions(preds []Prediction) []cache.PredictionJSON {
	result := make([]cache.PredictionJSON, len(preds))
	for i, p := range preds {
		result[i] = cache.PredictionJSON{
			Label:      p.Label,
			Confidence: p.Confidence,
			Metadata:   p.Metadata,
		}
	}
	return result
}
