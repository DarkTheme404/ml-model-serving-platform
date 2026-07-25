package api

import (
	"context"
	"fmt"
	"os"
	"sync"
	"testing"
	"time"

	"go.uber.org/zap"

	"github.com/DarkTheme404/ml-model-serving-platform/internal/model"
)

func setupTestServer(t *testing.T) *Server {
	t.Helper()
	tmpDir := t.TempDir()
	logger, _ := zap.NewDevelopment()
	loader := model.NewLoader(tmpDir, logger)
	_ = loader.LoadAll(context.Background())
	return NewServer(loader, nil, logger)
}

func TestNewServer(t *testing.T) {
	srv := setupTestServer(t)
	if srv == nil {
		t.Fatal("expected non-nil server")
	}
	if srv.loader == nil {
		t.Error("loader not set")
	}
	if srv.asyncTasks == nil {
		t.Error("asyncTasks not initialized")
	}
}

func TestPredictModelNotFound(t *testing.T) {
	srv := setupTestServer(t)
	ctx := context.Background()

	resp, err := srv.Predict(ctx, &PredictRequest{
		ModelId:   "nonexistent",
		Data:      []byte{1, 2, 3},
		InputType: InputType_TEXT,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp.Status != PredictStatus_PREDICT_STATUS_MODEL_NOT_FOUND {
		t.Errorf("status = %v, want MODEL_NOT_FOUND", resp.Status)
	}
	if resp.ErrorMessage == "" {
		t.Error("expected error message")
	}
}

func TestPredictWithModel(t *testing.T) {
	tmpDir := t.TempDir()
	logger, _ := zap.NewDevelopment()
	loader := model.NewLoader(tmpDir, logger)

	// Create model directory and file
	createTestModel(t, tmpDir, "test-model", "v1")
	_ = loader.LoadAll(context.Background())

	srv := NewServer(loader, nil, logger)
	ctx := context.Background()

	resp, err := srv.Predict(ctx, &PredictRequest{
		ModelId:   "test-model",
		Version:   "v1",
		Data:      []byte{1, 2, 3, 4},
		InputType: InputType_IMAGE,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp.Status != PredictStatus_PREDICT_STATUS_OK {
		t.Errorf("status = %v, want OK", resp.Status)
	}
	if resp.ModelId != "test-model" {
		t.Errorf("model_id = %q, want %q", resp.ModelId, "test-model")
	}
	if resp.ModelVersion != "v1" {
		t.Errorf("model_version = %q, want %q", resp.ModelVersion, "v1")
	}
	if len(resp.Predictions) == 0 {
		t.Error("expected predictions")
	}
	if resp.LatencyMs < 0 {
		t.Errorf("latency_ms = %d, want >= 0", resp.LatencyMs)
	}
}

func TestPredictRequestIDGeneration(t *testing.T) {
	tmpDir := t.TempDir()
	logger, _ := zap.NewDevelopment()
	loader := model.NewLoader(tmpDir, logger)
	createTestModel(t, tmpDir, "model-a", "v1")
	_ = loader.LoadAll(context.Background())

	srv := NewServer(loader, nil, logger)
	ctx := context.Background()

	// Request without ID should get auto-generated one
	resp, err := srv.Predict(ctx, &PredictRequest{
		ModelId: "model-a",
		Version: "v1",
		Data:    []byte{0},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp.RequestId == "" {
		t.Error("expected auto-generated request_id")
	}
	if len(resp.RequestId) != 32 {
		t.Errorf("request_id length = %d, want 32", len(resp.RequestId))
	}

	// Request with explicit ID should keep it
	resp2, err := srv.Predict(ctx, &PredictRequest{
		RequestId: "my-custom-id",
		ModelId:   "model-a",
		Version:   "v1",
		Data:      []byte{0},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp2.RequestId != "my-custom-id" {
		t.Errorf("request_id = %q, want %q", resp2.RequestId, "my-custom-id")
	}
}

func TestPredictAsync(t *testing.T) {
	tmpDir := t.TempDir()
	logger, _ := zap.NewDevelopment()
	loader := model.NewLoader(tmpDir, logger)
	createTestModel(t, tmpDir, "async-model", "v1")
	_ = loader.LoadAll(context.Background())

	srv := NewServer(loader, nil, logger)
	ctx := context.Background()

	resp, err := srv.PredictAsync(ctx, &PredictRequest{
		ModelId: "async-model",
		Version: "v1",
		Data:    []byte{1, 2, 3},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp.TaskId == "" {
		t.Error("expected task_id")
	}
	if resp.Status != "pending" {
		t.Errorf("status = %q, want %q", resp.Status, "pending")
	}
}

func TestPredictAsyncGeneratesUniqueTaskIDs(t *testing.T) {
	tmpDir := t.TempDir()
	logger, _ := zap.NewDevelopment()
	loader := model.NewLoader(tmpDir, logger)
	createTestModel(t, tmpDir, "model", "v1")
	_ = loader.LoadAll(context.Background())

	srv := NewServer(loader, nil, logger)
	ctx := context.Background()

	ids := make(map[string]bool)
	for i := 0; i < 100; i++ {
		resp, err := srv.PredictAsync(ctx, &PredictRequest{
			ModelId: "model",
			Version: "v1",
			Data:    []byte{1},
		})
		if err != nil {
			t.Fatalf("iteration %d: %v", i, err)
		}
		if ids[resp.TaskId] {
			t.Errorf("duplicate task_id: %s", resp.TaskId)
		}
		ids[resp.TaskId] = true
	}
}

func TestGetResultNotFound(t *testing.T) {
	srv := setupTestServer(t)
	ctx := context.Background()

	_, err := srv.GetResult(ctx, &GetResultRequest{TaskId: "nonexistent"})
	if err == nil {
		t.Fatal("expected error for nonexistent task")
	}
}

func TestGetResultPending(t *testing.T) {
	srv := setupTestServer(t)
	ctx := context.Background()

	// Manually insert a pending task
	srv.mu.Lock()
	srv.asyncTasks["test-task"] = &asyncTask{
		ID:        "test-task",
		Status:    "pending",
		CreatedAt: time.Now(),
	}
	srv.mu.Unlock()

	resp, err := srv.GetResult(ctx, &GetResultRequest{TaskId: "test-task"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp.ErrorMessage != "task is still processing" {
		t.Errorf("error_message = %q, want %q", resp.ErrorMessage, "task is still processing")
	}
}

func TestGetResultFailed(t *testing.T) {
	srv := setupTestServer(t)
	ctx := context.Background()

	srv.mu.Lock()
	srv.asyncTasks["failed-task"] = &asyncTask{
		ID:        "failed-task",
		Status:    "failed",
		CreatedAt: time.Now(),
	}
	srv.mu.Unlock()

	resp, err := srv.GetResult(ctx, &GetResultRequest{TaskId: "failed-task"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp.Status != PredictStatus_PREDICT_STATUS_ERROR {
		t.Errorf("status = %v, want ERROR", resp.Status)
	}
}

func TestGetResultCompleted(t *testing.T) {
	srv := setupTestServer(t)
	ctx := context.Background()

	srv.mu.Lock()
	srv.asyncTasks["done-task"] = &asyncTask{
		ID:     "done-task",
		Status: "completed",
		Result: &PredictResult{
			Predictions: []*ProtoPrediction{
				{Label: "positive", Confidence: 0.95},
			},
			LatencyMs: 42,
			ModelVer:  "v2",
		},
		CreatedAt: time.Now(),
	}
	srv.mu.Unlock()

	resp, err := srv.GetResult(ctx, &GetResultRequest{TaskId: "done-task"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp.Status != PredictStatus_PREDICT_STATUS_OK {
		t.Errorf("status = %v, want OK", resp.Status)
	}
	if len(resp.Predictions) != 1 {
		t.Fatalf("predictions count = %d, want 1", len(resp.Predictions))
	}
	if resp.Predictions[0].Label != "positive" {
		t.Errorf("label = %q, want %q", resp.Predictions[0].Label, "positive")
	}
	if resp.Predictions[0].Confidence != 0.95 {
		t.Errorf("confidence = %f, want 0.95", resp.Predictions[0].Confidence)
	}
	if resp.LatencyMs != 42 {
		t.Errorf("latency_ms = %d, want 42", resp.LatencyMs)
	}
	if resp.ModelVersion != "v2" {
		t.Errorf("model_version = %q, want %q", resp.ModelVersion, "v2")
	}
}

func TestGetResultUnknownStatus(t *testing.T) {
	srv := setupTestServer(t)
	ctx := context.Background()

	srv.mu.Lock()
	srv.asyncTasks["weird-task"] = &asyncTask{
		ID:     "weird-task",
		Status: "unknown_status",
	}
	srv.mu.Unlock()

	_, err := srv.GetResult(ctx, &GetResultRequest{TaskId: "weird-task"})
	if err == nil {
		t.Fatal("expected error for unknown status")
	}
}

func TestHealthCheck(t *testing.T) {
	srv := setupTestServer(t)
	ctx := context.Background()

	resp, err := srv.HealthCheck(ctx, &HealthCheckRequest{})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !resp.Ready {
		t.Error("expected ready=true")
	}
	if !resp.Live {
		t.Error("expected live=true")
	}
	if resp.Components == nil {
		t.Error("expected components map")
	}
	if resp.Components["model_loader"] != "ok" {
		t.Errorf("model_loader = %q, want %q", resp.Components["model_loader"], "ok")
	}
	if resp.Components["cache"] != "ok" {
		t.Errorf("cache = %q, want %q", resp.Components["cache"], "ok")
	}
}

func TestGetModelInfoNotFound(t *testing.T) {
	srv := setupTestServer(t)
	ctx := context.Background()

	_, err := srv.GetModelInfo(ctx, &GetModelInfoRequest{ModelId: "nonexistent"})
	if err == nil {
		t.Fatal("expected error for nonexistent model")
	}
}

func TestGetModelInfoFound(t *testing.T) {
	tmpDir := t.TempDir()
	logger, _ := zap.NewDevelopment()
	loader := model.NewLoader(tmpDir, logger)
	createTestModel(t, tmpDir, "info-model", "v3")
	_ = loader.LoadAll(context.Background())

	srv := NewServer(loader, nil, logger)
	ctx := context.Background()

	resp, err := srv.GetModelInfo(ctx, &GetModelInfoRequest{ModelId: "info-model"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp.ModelId != "info-model" {
		t.Errorf("model_id = %q, want %q", resp.ModelId, "info-model")
	}
	if resp.CurrentVersion != "v3" {
		t.Errorf("current_version = %q, want %q", resp.CurrentVersion, "v3")
	}
}

func TestGenerateRequestID(t *testing.T) {
	id1 := generateRequestID()
	id2 := generateRequestID()

	if id1 == id2 {
		t.Error("generateRequestID should produce unique IDs")
	}
	if len(id1) != 32 {
		t.Errorf("ID length = %d, want 32", len(id1))
	}
}

func TestToCachedPredictions(t *testing.T) {
	preds := []*ProtoPrediction{
		{Label: "a", Confidence: 0.9, Metadata: map[string]string{"k": "v"}},
		{Label: "b", Confidence: 0.1},
	}

	cached := toCachedPredictions(preds)
	if len(cached) != 2 {
		t.Fatalf("len = %d, want 2", len(cached))
	}
	if cached[0].Label != "a" {
		t.Errorf("label = %q, want %q", cached[0].Label, "a")
	}
	if cached[0].Confidence != 0.9 {
		t.Errorf("confidence = %f, want 0.9", cached[0].Confidence)
	}
	if cached[0].Metadata["k"] != "v" {
		t.Errorf("metadata[k] = %q, want %q", cached[0].Metadata["k"], "v")
	}
}

func TestPredictConcurrent(t *testing.T) {
	tmpDir := t.TempDir()
	logger, _ := zap.NewDevelopment()
	loader := model.NewLoader(tmpDir, logger)
	createTestModel(t, tmpDir, "conc-model", "v1")
	_ = loader.LoadAll(context.Background())

	srv := NewServer(loader, nil, logger)
	ctx := context.Background()

	var wg sync.WaitGroup
	errs := make(chan error, 50)

	for i := 0; i < 50; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			resp, err := srv.Predict(ctx, &PredictRequest{
				ModelId:   "conc-model",
				Version:   "v1",
				Data:      []byte{1, 2, 3},
				InputType: InputType_TEXT,
			})
			if err != nil {
				errs <- err
				return
			}
			if resp.Status != PredictStatus_PREDICT_STATUS_OK {
				errs <- fmt.Errorf("status = %v, want OK", resp.Status)
			}
		}()
	}

	wg.Wait()
	close(errs)

	for err := range errs {
		t.Errorf("concurrent predict error: %v", err)
	}
}

func createTestModel(t *testing.T, dir, modelID, version string) {
	t.Helper()
	modelDir := fmt.Sprintf("%s/%s/%s", dir, modelID, version)
	if err := os.MkdirAll(modelDir, 0o755); err != nil {
		t.Fatalf("create model dir: %v", err)
	}
	if err := os.WriteFile(modelDir+"/model.bin", []byte("test-model-data"), 0o644); err != nil {
		t.Fatalf("create model file: %v", err)
	}
}
