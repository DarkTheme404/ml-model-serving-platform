package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"go.uber.org/zap"

	"github.com/DarkTheme404/ml-model-serving-platform/internal/model"
)

func setupTestHandler(t *testing.T) (*Handler, *http.ServeMux) {
	t.Helper()

	tmpDir := t.TempDir()
	logger, _ := zap.NewDevelopment()

	loader := model.NewLoader(tmpDir, logger)
	_ = loader.LoadAll(t.Context())

	srv := NewServer(loader, nil, logger)
	handler := &Handler{
		logger: logger,
		loader: loader,
		server: srv,
	}

	mux := http.NewServeMux()
	handler.RegisterRoutes(mux)

	return handler, mux
}

func setupTestHandlerNoLoader(t *testing.T) (*Handler, *http.ServeMux) {
	t.Helper()

	tmpDir := t.TempDir()
	logger, _ := zap.NewDevelopment()

	loader := model.NewLoader(tmpDir, logger)

	srv := NewServer(loader, nil, logger)
	handler := &Handler{
		logger: logger,
		loader: loader,
		server: srv,
	}

	mux := http.NewServeMux()
	handler.RegisterRoutes(mux)

	return handler, mux
}

func TestRegisterRoutes(t *testing.T) {
	handler, mux := setupTestHandler(t)
	defer handler.logger.Sync()

	routes := []struct {
		method string
		path   string
	}{
		{"POST", "/api/v1/predict"},
		{"POST", "/api/v1/predict/async"},
		{"GET", "/api/v1/tasks/test-id"},
		{"GET", "/api/v1/models"},
		{"GET", "/api/v1/models/test-model"},
		{"GET", "/api/v1/health"},
	}

	for _, rt := range routes {
		req := httptest.NewRequest(rt.method, rt.path, nil)
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, req)

		if w.Code == http.StatusMethodNotAllowed {
			t.Errorf("route %s %s returned 405 Method Not Allowed", rt.method, rt.path)
		}
	}
}

func TestWriteJSON(t *testing.T) {
	w := httptest.NewRecorder()
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})

	if w.Code != http.StatusOK {
		t.Errorf("status = %d, want %d", w.Code, http.StatusOK)
	}

	if ct := w.Header().Get("Content-Type"); ct != "application/json" {
		t.Errorf("Content-Type = %q, want application/json", ct)
	}

	var result map[string]string
	if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if result["status"] != "ok" {
		t.Errorf("status = %q, want %q", result["status"], "ok")
	}
}

func TestWriteError(t *testing.T) {
	w := httptest.NewRecorder()
	writeError(w, http.StatusBadRequest, "invalid input")

	if w.Code != http.StatusBadRequest {
		t.Errorf("status = %d, want %d", w.Code, http.StatusBadRequest)
	}

	var result errorResponse
	if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if result.Error != "invalid input" {
		t.Errorf("error = %q, want %q", result.Error, "invalid input")
	}
}

func TestHandlePredictMissingModelId(t *testing.T) {
	handler, mux := setupTestHandler(t)
	defer handler.logger.Sync()

	body := predictHTTPBody{
		Data: []float32{1.0, 2.0, 3.0},
	}
	bodyBytes, _ := json.Marshal(body)

	req := httptest.NewRequest("POST", "/api/v1/predict", bytes.NewReader(bodyBytes))
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("status = %d, want %d", w.Code, http.StatusBadRequest)
	}
}

func TestHandlePredictInvalidJSON(t *testing.T) {
	handler, mux := setupTestHandler(t)
	defer handler.logger.Sync()

	req := httptest.NewRequest("POST", "/api/v1/predict", bytes.NewReader([]byte("not json")))
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("status = %d, want %d", w.Code, http.StatusBadRequest)
	}
}

func TestHandleListModels(t *testing.T) {
	handler, mux := setupTestHandlerNoLoader(t)
	defer handler.logger.Sync()

	req := httptest.NewRequest("GET", "/api/v1/models", nil)
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("status = %d, want %d", w.Code, http.StatusOK)
	}

	var result []modelInfoHTTP
	if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	// Empty model dir => empty list
	if len(result) != 0 {
		t.Errorf("expected empty model list, got %d", len(result))
	}
}

func TestHandleHealthCheck(t *testing.T) {
	handler, mux := setupTestHandler(t)
	defer handler.logger.Sync()

	req := httptest.NewRequest("GET", "/api/v1/health", nil)
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("status = %d, want %d", w.Code, http.StatusOK)
	}

	var result healthHTTP
	if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if !result.Ready {
		t.Error("expected ready=true")
	}
	if !result.Live {
		t.Error("expected live=true")
	}
}

func TestHandlePredictAsyncMissingModelId(t *testing.T) {
	handler, mux := setupTestHandler(t)
	defer handler.logger.Sync()

	body := predictHTTPBody{
		Data: []float32{1.0, 2.0},
	}
	bodyBytes, _ := json.Marshal(body)

	req := httptest.NewRequest("POST", "/api/v1/predict/async", bytes.NewReader(bodyBytes))
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("status = %d, want %d", w.Code, http.StatusBadRequest)
	}
}

func TestHandleGetTaskNotFound(t *testing.T) {
	handler, mux := setupTestHandler(t)
	defer handler.logger.Sync()

	req := httptest.NewRequest("GET", "/api/v1/tasks/nonexistent", nil)
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, req)

	if w.Code != http.StatusNotFound {
		t.Errorf("status = %d, want %d", w.Code, http.StatusNotFound)
	}
}

func TestHandleGetModelNotFound(t *testing.T) {
	handler, mux := setupTestHandlerNoLoader(t)
	defer handler.logger.Sync()

	req := httptest.NewRequest("GET", "/api/v1/models/nonexistent", nil)
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, req)

	if w.Code != http.StatusNotFound {
		t.Errorf("status = %d, want %d", w.Code, http.StatusNotFound)
	}
}

func TestFloat32SliceToBytes(t *testing.T) {
	data := []float32{1.0, 2.0}
	result := float32SliceToBytes(data)

	if len(result) != 8 {
		t.Fatalf("len = %d, want 8", len(result))
	}

	// 1.0f in IEEE 754 little-endian is 0x0000803F
	if result[0] != 0x00 || result[1] != 0x00 || result[2] != 0x80 || result[3] != 0x3F {
		t.Errorf("float32 1.0 encoding: %v", result[:4])
	}
}

func TestInputTypeValue(t *testing.T) {
	if InputType_value["IMAGE"] != 0 {
		t.Errorf("IMAGE = %d, want 0", InputType_value["IMAGE"])
	}
	if InputType_value["TEXT"] != 2 {
		t.Errorf("TEXT = %d, want 2", InputType_value["TEXT"])
	}
}

func TestPredictStatusString(t *testing.T) {
	tests := []struct {
		status PredictStatus
		want   string
	}{
		{PredictStatus_PREDICT_STATUS_OK, "PREDICT_STATUS_OK"},
		{PredictStatus_PREDICT_STATUS_ERROR, "PREDICT_STATUS_ERROR"},
		{PredictStatus_PREDICT_STATUS_MODEL_NOT_FOUND, "PREDICT_STATUS_MODEL_NOT_FOUND"},
		{PredictStatus(99), "UNKNOWN"},
	}

	for _, tt := range tests {
		got := tt.status.String()
		if got != tt.want {
			t.Errorf("PredictStatus(%d).String() = %q, want %q", tt.status, got, tt.want)
		}
	}
}

func TestInputTypeString(t *testing.T) {
	tests := []struct {
		input InputType
		want  string
	}{
		{InputType_IMAGE, "IMAGE"},
		{InputType_AUDIO, "AUDIO"},
		{InputType_TEXT, "TEXT"},
		{InputType(99), "UNKNOWN"},
	}

	for _, tt := range tests {
		got := tt.input.String()
		if got != tt.want {
			t.Errorf("InputType(%d).String() = %q, want %q", tt.input, got, tt.want)
		}
	}
}

func TestPredictHTTPBodyMarshal(t *testing.T) {
	body := predictHTTPBody{
		ModelId: "resnet",
		Data:    []float32{0.5, 0.3},
	}

	data, err := json.Marshal(body)
	if err != nil {
		t.Fatalf("Marshal: %v", err)
	}

	var decoded predictHTTPBody
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatalf("Unmarshal: %v", err)
	}

	if decoded.ModelId != "resnet" {
		t.Errorf("ModelId = %q, want %q", decoded.ModelId, "resnet")
	}
}

func TestHandlePredictModelNotFound(t *testing.T) {
	handler, mux := setupTestHandlerNoLoader(t)
	defer handler.logger.Sync()

	body := predictHTTPBody{
		ModelId: "nonexistent-model",
		Data:    []float32{1.0, 2.0, 3.0},
	}
	bodyBytes, _ := json.Marshal(body)

	req := httptest.NewRequest("POST", "/api/v1/predict", bytes.NewReader(bodyBytes))
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("status = %d, want %d", w.Code, http.StatusOK)
	}

	var result predictHTTPResponse
	if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if result.Status != "PREDICT_STATUS_MODEL_NOT_FOUND" {
		t.Errorf("status = %q, want PREDICT_STATUS_MODEL_NOT_FOUND", result.Status)
	}
}

func TestNewHandler(t *testing.T) {
	logger, _ := zap.NewDevelopment()
	handler := NewHandler(nil, nil, nil, logger)
	if handler == nil {
		t.Fatal("expected non-nil handler")
	}
	if handler.logger != logger {
		t.Error("logger not set correctly")
	}
}

func TestHealthHTTPJSON(t *testing.T) {
	h := healthHTTP{
		Ready: true,
		Live:  false,
		Components: map[string]string{
			"models": "3 loaded",
		},
	}

	data, err := json.Marshal(h)
	if err != nil {
		t.Fatalf("Marshal: %v", err)
	}

	var decoded healthHTTP
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatalf("Unmarshal: %v", err)
	}

	if !decoded.Ready {
		t.Error("expected Ready=true")
	}
	if decoded.Live {
		t.Error("expected Live=false")
	}
	if decoded.Components["models"] != "3 loaded" {
		t.Errorf("components[models] = %q", decoded.Components["models"])
	}
}
