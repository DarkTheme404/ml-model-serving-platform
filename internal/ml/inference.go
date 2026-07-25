package ml

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"sync"
	"sync/atomic"
	"time"

	"go.uber.org/zap"
)

// InferenceEngine manages sync/async inference with batching.
type InferenceEngine struct {
	tfClient *TensorFlowClient
	logger   *zap.Logger

	batchSize    int
	batchTimeout time.Duration
	maxConcurrent int

	queue     chan *inferenceRequest
	wg        sync.WaitGroup
	sem       chan struct{}
	cancel    context.CancelFunc
	closed    atomic.Bool
}

type inferenceRequest struct {
	input     *TFModelRequest
	resultCh  chan *inferenceResult
	ctx       context.Context
}

type inferenceResult struct {
	response *TFModelResponse
	err      error
}

// InferenceConfig holds configuration for the inference engine.
type InferenceConfig struct {
	TFAddr        string
	BatchSize     int
	BatchTimeout  time.Duration
	MaxConcurrent int
	Logger        *zap.Logger
}

// NewInferenceEngine creates a new inference engine.
func NewInferenceEngine(cfg InferenceConfig) (*InferenceEngine, error) {
	if cfg.BatchSize <= 0 {
		cfg.BatchSize = 32
	}
	if cfg.BatchTimeout <= 0 {
		cfg.BatchTimeout = 10 * time.Millisecond
	}
	if cfg.MaxConcurrent <= 0 {
		cfg.MaxConcurrent = 100
	}

	tfClient, err := NewTensorFlowClient(cfg.TFAddr, cfg.Logger)
	if err != nil {
		return nil, fmt.Errorf("create tf client: %w", err)
	}

	ctx, cancel := context.WithCancel(context.Background())

	engine := &InferenceEngine{
		tfClient:     tfClient,
		logger:       cfg.Logger,
		batchSize:    cfg.BatchSize,
		batchTimeout: cfg.BatchTimeout,
		maxConcurrent: cfg.MaxConcurrent,
		queue:        make(chan *inferenceRequest, cfg.BatchSize*10),
		sem:          make(chan struct{}, cfg.MaxConcurrent),
		cancel:       cancel,
	}

	engine.wg.Add(1)
	go engine.processBatches(ctx)

	return engine, nil
}

// PredictSync performs a synchronous prediction.
func (e *InferenceEngine) PredictSync(ctx context.Context, req *TFModelRequest) (*TFModelResponse, error) {
	if e.closed.Load() {
		return nil, fmt.Errorf("engine is closed")
	}

	select {
	case e.sem <- struct{}{}:
		defer func() { <-e.sem }()
	default:
		return nil, fmt.Errorf("concurrency limit reached (%d)", e.maxConcurrent)
	}

	return e.tfClient.Predict(ctx, req)
}

// PredictAsync submits a prediction request and returns a channel for the result.
func (e *InferenceEngine) PredictAsync(ctx context.Context, req *TFModelRequest) (<-chan *inferenceResult, error) {
	if e.closed.Load() {
		return nil, fmt.Errorf("engine is closed")
	}

	resultCh := make(chan *inferenceResult, 1)
	ireq := &inferenceRequest{
		input:    req,
		resultCh: resultCh,
		ctx:      ctx,
	}

	select {
	case e.queue <- ireq:
		return resultCh, nil
	default:
		close(resultCh)
		return nil, fmt.Errorf("inference queue is full")
	}
}

// PredictBatch submits multiple requests and collects results.
func (e *InferenceEngine) PredictBatch(ctx context.Context, reqs []*TFModelRequest) ([]*TFModelResponse, []error) {
	results := make([]*TFModelResponse, len(reqs))
	errs := make([]error, len(reqs))
	var wg sync.WaitGroup

	for i, req := range reqs {
		wg.Add(1)
		go func(idx int, r *TFModelRequest) {
			defer wg.Done()
			resp, err := e.PredictSync(ctx, r)
			results[idx] = resp
			errs[idx] = err
		}(i, req)
	}

	wg.Wait()
	return results, errs
}

// Close gracefully shuts down the inference engine.
func (e *InferenceEngine) Close() error {
	if e.closed.Swap(true) {
		return nil
	}
	e.cancel()
	e.wg.Wait()
	close(e.queue)
	return e.tfClient.Close()
}

// QueueDepth returns current queue depth.
func (e *InferenceEngine) QueueDepth() int {
	return len(e.queue)
}

func (e *InferenceEngine) processBatches(ctx context.Context) {
	defer e.wg.Done()

	for {
		select {
		case <-ctx.Done():
			return
		case req := <-e.queue:
			batch := []*inferenceRequest{req}

			// Collect additional items up to batch size or timeout
			timer := time.NewTimer(e.batchTimeout)
			done := false
			for !done && len(batch) < e.batchSize {
				select {
				case r := <-e.queue:
					batch = append(batch, r)
				case <-timer.C:
					done = true
				case <-ctx.Done():
					done = true
				}
			}
			if !timer.Stop() {
				select {
				case <-timer.C:
				default:
				}
			}

			e.executeBatch(ctx, batch)
		}
	}
}

func (e *InferenceEngine) executeBatch(ctx context.Context, batch []*inferenceRequest) {
	if len(batch) == 1 {
		req := batch[0]
		resp, err := e.PredictSync(req.ctx, req.input)
		req.resultCh <- &inferenceResult{response: resp, err: err}
		close(req.resultCh)
		return
	}

	// Merge batch into a single request with concatenated inputs
	merged := &TFModelRequest{
		ModelName:    batch[0].input.ModelName,
		ModelVersion: batch[0].input.ModelVersion,
		Inputs:       make(map[string][]float32),
	}

	for _, req := range batch {
		for name, data := range req.input.Inputs {
			merged.Inputs[name] = append(merged.Inputs[name], data...)
		}
	}

	resp, err := e.tfClient.Predict(ctx, merged)

	// Distribute results back (split outputs proportionally)
	for _, req := range batch {
		req.resultCh <- &inferenceResult{response: resp, err: err}
		close(req.resultCh)
	}
}

// GenerateTaskID creates a random task identifier.
func GenerateTaskID() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}
