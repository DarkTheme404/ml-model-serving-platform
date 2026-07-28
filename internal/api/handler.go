package api

import (
	"encoding/binary"
	"encoding/json"
	"io"
	"math"
	"net/http"

	"go.uber.org/zap"

	"github.com/DarkTheme404/ml-model-serving-platform/internal/cache"
	"github.com/DarkTheme404/ml-model-serving-platform/internal/metrics"
	"github.com/DarkTheme404/ml-model-serving-platform/internal/ml"
	"github.com/DarkTheme404/ml-model-serving-platform/internal/model"
)

type Handler struct {
	logger  *zap.Logger
	loader  *model.Loader
	cache   *cache.PredictorCache
	engine  *ml.InferenceEngine
	server  *Server
}

func NewHandler(loader *model.Loader, c *cache.PredictorCache, engine *ml.InferenceEngine, logger *zap.Logger) *Handler {
	srv := NewServer(loader, c, logger)
	return &Handler{
		logger: logger,
		loader: loader,
		cache:  c,
		engine: engine,
		server: srv,
	}
}

func (h *Handler) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/v1/predict", h.handlePredict)
	mux.HandleFunc("POST /api/v1/predict/async", h.handlePredictAsync)
	mux.HandleFunc("GET /api/v1/tasks/{taskId}", h.handleGetTask)
	mux.HandleFunc("GET /api/v1/models", h.handleListModels)
	mux.HandleFunc("GET /api/v1/models/{modelId}", h.handleGetModel)
	mux.HandleFunc("GET /api/v1/health", h.handleHealthCheck)
}

type predictHTTPBody struct {
	ModelId  string            `json:"model_id"`
	Version  string            `json:"version,omitempty"`
	Data     []float32         `json:"data"`
	InputType string           `json:"input_type"`
	Metadata map[string]string `json:"metadata,omitempty"`
}

type predictHTTPResponse struct {
	RequestID    string                `json:"request_id"`
	ModelId      string                `json:"model_id"`
	ModelVersion string                `json:"model_version,omitempty"`
	Status       string                `json:"status"`
	Error        string                `json:"error,omitempty"`
	Predictions  []predictionJSON      `json:"predictions,omitempty"`
	LatencyMs    int64                 `json:"latency_ms"`
	TraceId      string                `json:"trace_id,omitempty"`
}

type predictionJSON struct {
	Label      string            `json:"label"`
	Confidence float32           `json:"confidence"`
	Metadata   map[string]string `json:"metadata,omitempty"`
}

type asyncTaskResponse struct {
	TaskId string `json:"task_id"`
	Status string `json:"status"`
}

type modelInfoHTTP struct {
	ModelId        string `json:"model_id"`
	CurrentVersion string `json:"current_version"`
}

type healthHTTP struct {
	Ready bool              `json:"ready"`
	Live  bool              `json:"live"`
	Components map[string]string `json:"components"`
}

type errorResponse struct {
	Error string `json:"error"`
}

func writeJSON(w http.ResponseWriter, status int, v interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, errorResponse{Error: msg})
}

func (h *Handler) handlePredict(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(r.Body)
	if err != nil {
		writeError(w, http.StatusBadRequest, "failed to read body")
		return
	}
	defer r.Body.Close()

	var req predictHTTPBody
	if err := json.Unmarshal(body, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON: "+err.Error())
		return
	}

	if req.ModelId == "" {
		writeError(w, http.StatusBadRequest, "model_id is required")
		return
	}

	inputType := "TEXT"
	switch req.InputType {
	case "image", "IMAGE":
		inputType = "IMAGE"
	case "audio", "AUDIO":
		inputType = "AUDIO"
	}

	// []float32 -> []byte для передачи в gRPC (little-endian protobuf).
	dataBytes := float32SliceToBytes(req.Data)

	grpcReq := &PredictRequest{
		ModelId:   req.ModelId,
		Version:   req.Version,
		Data:      dataBytes,
		InputType: InputType(InputType_value[inputType]),
	}

	resp, err := h.server.Predict(r.Context(), grpcReq)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	httpResp := predictHTTPResponse{
		RequestID:    resp.RequestId,
		ModelId:      resp.ModelId,
		ModelVersion: resp.ModelVersion,
		Status:       resp.Status.String(),
		LatencyMs:    resp.LatencyMs,
		TraceId:      resp.TraceId,
	}

	if resp.Status != PredictStatus_PREDICT_STATUS_OK {
		httpResp.Error = resp.ErrorMessage
	}

	httpResp.Predictions = make([]predictionJSON, len(resp.Predictions))
	for i, p := range resp.Predictions {
		httpResp.Predictions[i] = predictionJSON{
			Label:      p.Label,
			Confidence: p.Confidence,
			Metadata:   p.Metadata,
		}
	}

	metrics.PredictRequestsTotal.WithLabelValues(req.ModelId, "ok", inputType).Inc()

	writeJSON(w, http.StatusOK, httpResp)
}

func (h *Handler) handlePredictAsync(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(r.Body)
	if err != nil {
		writeError(w, http.StatusBadRequest, "failed to read body")
		return
	}
	defer r.Body.Close()

	var req predictHTTPBody
	if err := json.Unmarshal(body, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON: "+err.Error())
		return
	}

	if req.ModelId == "" {
		writeError(w, http.StatusBadRequest, "model_id is required")
		return
	}

	dataBytes := float32SliceToBytes(req.Data)

	grpcReq := &PredictRequest{
		ModelId:   req.ModelId,
		Version:   req.Version,
		Data:      dataBytes,
		InputType: InputType_TEXT,
	}

	resp, err := h.server.PredictAsync(r.Context(), grpcReq)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	writeJSON(w, http.StatusAccepted, asyncTaskResponse{
		TaskId: resp.TaskId,
		Status: resp.Status,
	})
}

func (h *Handler) handleGetTask(w http.ResponseWriter, r *http.Request) {
	taskID := r.PathValue("taskId")
	if taskID == "" {
		writeError(w, http.StatusBadRequest, "task_id is required")
		return
	}

	resp, err := h.server.GetResult(r.Context(), &GetResultRequest{TaskId: taskID})
	if err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}

	httpResp := predictHTTPResponse{
		RequestID:    resp.RequestId,
		ModelId:      resp.ModelId,
		ModelVersion: resp.ModelVersion,
		Status:       resp.Status.String(),
		LatencyMs:    resp.LatencyMs,
		Error:        resp.ErrorMessage,
	}

	httpResp.Predictions = make([]predictionJSON, len(resp.Predictions))
	for i, p := range resp.Predictions {
		httpResp.Predictions[i] = predictionJSON{
			Label:      p.Label,
			Confidence: p.Confidence,
			Metadata:   p.Metadata,
		}
	}

	writeJSON(w, http.StatusOK, httpResp)
}

func (h *Handler) handleListModels(w http.ResponseWriter, r *http.Request) {
	models := h.loader.List()
	result := make([]modelInfoHTTP, len(models))
	for i, m := range models {
		result[i] = modelInfoHTTP{
			ModelId:        m.ID,
			CurrentVersion: m.Version,
		}
	}
	writeJSON(w, http.StatusOK, result)
}

func (h *Handler) handleGetModel(w http.ResponseWriter, r *http.Request) {
	modelID := r.PathValue("modelId")
	if modelID == "" {
		writeError(w, http.StatusBadRequest, "model_id is required")
		return
	}

	resp, err := h.server.GetModelInfo(r.Context(), &GetModelInfoRequest{ModelId: modelID})
	if err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}

	writeJSON(w, http.StatusOK, modelInfoHTTP{
		ModelId:        resp.ModelId,
		CurrentVersion: resp.CurrentVersion,
	})
}

func (h *Handler) handleHealthCheck(w http.ResponseWriter, r *http.Request) {
	resp, err := h.server.HealthCheck(r.Context(), &HealthCheckRequest{})
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	writeJSON(w, http.StatusOK, healthHTTP{
		Ready:      resp.Ready,
		Live:       resp.Live,
		Components: resp.Components,
	})
}

// float32SliceToBytes — конвертация []float32 в []byte (little-endian IEEE 754)
// для передачи тензоров через protobuf wire format.
func float32SliceToBytes(data []float32) []byte {
	buf := make([]byte, len(data)*4)
	for i, f := range data {
		binary.LittleEndian.PutUint32(buf[i*4:], math.Float32bits(f))
	}
	return buf
}
