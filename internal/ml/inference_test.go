package ml

import (
	"context"
	"testing"
	"time"
)

func TestNewInferenceEngine(t *testing.T) {
	engine, err := NewInferenceEngine(InferenceConfig{
		TFAddr:       "localhost:8500",
		BatchSize:    16,
		BatchTimeout: 5 * time.Millisecond,
		MaxConcurrent: 10,
	})
	if err != nil {
		t.Fatalf("NewInferenceEngine: %v", err)
	}
	defer engine.Close()

	if engine.batchSize != 16 {
		t.Errorf("batchSize = %d, want 16", engine.batchSize)
	}
	if engine.maxConcurrent != 10 {
		t.Errorf("maxConcurrent = %d, want 10", engine.maxConcurrent)
	}
}

func TestInferenceEngineDefaults(t *testing.T) {
	engine, err := NewInferenceEngine(InferenceConfig{
		TFAddr: "localhost:8500",
	})
	if err != nil {
		t.Fatalf("NewInferenceEngine: %v", err)
	}
	defer engine.Close()

	if engine.batchSize != 32 {
		t.Errorf("default batchSize = %d, want 32", engine.batchSize)
	}
	if engine.batchTimeout != 10*time.Millisecond {
		t.Errorf("default batchTimeout = %v, want 10ms", engine.batchTimeout)
	}
	if engine.maxConcurrent != 100 {
		t.Errorf("default maxConcurrent = %d, want 100", engine.maxConcurrent)
	}
}

func TestInferenceEnginePredictSync(t *testing.T) {
	engine, err := NewInferenceEngine(InferenceConfig{
		TFAddr: "localhost:8500",
	})
	if err != nil {
		t.Fatalf("NewInferenceEngine: %v", err)
	}
	defer engine.Close()

	ctx := context.Background()
	req := &TFModelRequest{
		ModelName: "test_model",
		Inputs: map[string][]float32{
			"input": {1.0, 2.0, 3.0},
		},
	}

	// Connection to non-existent server will fail
	_, err = engine.PredictSync(ctx, req)
	if err == nil {
		t.Log("PredictSync: got response (unexpected with no server)")
	} else {
		t.Logf("PredictSync: expected error: %v", err)
	}
}

func TestInferenceEnginePredictAsync(t *testing.T) {
	engine, err := NewInferenceEngine(InferenceConfig{
		TFAddr:       "localhost:8500",
		BatchSize:    4,
		BatchTimeout: 50 * time.Millisecond,
	})
	if err != nil {
		t.Fatalf("NewInferenceEngine: %v", err)
	}
	defer engine.Close()

	ctx := context.Background()
	req := &TFModelRequest{
		ModelName: "test_model",
		Inputs: map[string][]float32{
			"input": {1.0, 2.0},
		},
	}

	resultCh, err := engine.PredictAsync(ctx, req)
	if err != nil {
		t.Fatalf("PredictAsync: %v", err)
	}

	select {
	case result := <-resultCh:
		if result.err != nil {
			t.Logf("PredictAsync result: error (expected): %v", result.err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("PredictAsync timed out")
	}
}

func TestInferenceEngineQueueDepth(t *testing.T) {
	engine, err := NewInferenceEngine(InferenceConfig{
		TFAddr:       "localhost:8500",
		BatchSize:    4,
		BatchTimeout: 100 * time.Millisecond,
	})
	if err != nil {
		t.Fatalf("NewInferenceEngine: %v", err)
	}
	defer engine.Close()

	depth := engine.QueueDepth()
	if depth != 0 {
		t.Errorf("initial QueueDepth = %d, want 0", depth)
	}
}

func TestInferenceEngineClose(t *testing.T) {
	engine, err := NewInferenceEngine(InferenceConfig{
		TFAddr: "localhost:8500",
	})
	if err != nil {
		t.Fatalf("NewInferenceEngine: %v", err)
	}

	if err := engine.Close(); err != nil {
		t.Errorf("Close: %v", err)
	}

	// Double close should be safe
	if err := engine.Close(); err != nil {
		t.Errorf("Double close: %v", err)
	}

	// Operations after close should fail
	ctx := context.Background()
	req := &TFModelRequest{
		ModelName: "test",
		Inputs:    map[string][]float32{"x": {1}},
	}
	_, err = engine.PredictSync(ctx, req)
	if err == nil {
		t.Error("expected error after close")
	}
}

func TestGenerateTaskID(t *testing.T) {
	id1 := GenerateTaskID()
	id2 := GenerateTaskID()

	if id1 == id2 {
		t.Error("GenerateTaskID should produce unique IDs")
	}
	if len(id1) != 32 {
		t.Errorf("task ID length = %d, want 32", len(id1))
	}
}

func TestInferenceEngineBatchSizeOne(t *testing.T) {
	engine, err := NewInferenceEngine(InferenceConfig{
		TFAddr:       "localhost:8500",
		BatchSize:    1,
		BatchTimeout: 10 * time.Millisecond,
	})
	if err != nil {
		t.Fatalf("NewInferenceEngine: %v", err)
	}
	defer engine.Close()

	ctx := context.Background()
	req := &TFModelRequest{
		ModelName: "test",
		Inputs:    map[string][]float32{"x": {1}},
	}

	_, err = engine.PredictSync(ctx, req)
	// Will fail with connection error but tests the code path
	if err == nil {
		t.Log("unexpected success")
	}
}
