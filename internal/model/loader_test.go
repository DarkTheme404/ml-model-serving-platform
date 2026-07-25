package model

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"go.uber.org/zap"
)

func setupTestLoader(t *testing.T) (*Loader, string) {
	t.Helper()
	tmpDir := t.TempDir()
	logger, _ := zap.NewDevelopment()
	loader := NewLoader(tmpDir, logger)
	return loader, tmpDir
}

func createModelDir(t *testing.T, baseDir, modelID, version string) {
	t.Helper()
	dir := filepath.Join(baseDir, modelID, version)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", dir, err)
	}
	if err := os.WriteFile(filepath.Join(dir, "model.bin"), []byte("model-data-"+version), 0o644); err != nil {
		t.Fatalf("write model.bin: %v", err)
	}
}

func TestNewLoader(t *testing.T) {
	logger, _ := zap.NewDevelopment()
	loader := NewLoader("/tmp/models", logger)
	if loader == nil {
		t.Fatal("expected non-nil loader")
	}
	if loader.modelsDir != "/tmp/models" {
		t.Errorf("modelsDir = %q, want %q", loader.modelsDir, "/tmp/models")
	}
	if loader.models == nil {
		t.Error("models map not initialized")
	}
}

func TestLoadAllEmptyDir(t *testing.T) {
	loader, _ := setupTestLoader(t)
	ctx := context.Background()

	err := loader.LoadAll(ctx)
	if err != nil {
		t.Fatalf("LoadAll on empty dir: %v", err)
	}
	if len(loader.List()) != 0 {
		t.Errorf("expected 0 models, got %d", len(loader.List()))
	}
}

func TestLoadAllWithModels(t *testing.T) {
	loader, tmpDir := setupTestLoader(t)
	ctx := context.Background()

	createModelDir(t, tmpDir, "model-a", "v1")
	createModelDir(t, tmpDir, "model-b", "v1")

	err := loader.LoadAll(ctx)
	if err != nil {
		t.Fatalf("LoadAll: %v", err)
	}

	models := loader.List()
	if len(models) != 2 {
		t.Errorf("expected 2 models, got %d", len(models))
	}
}

func TestLoadAllWithMultipleVersions(t *testing.T) {
	loader, tmpDir := setupTestLoader(t)
	ctx := context.Background()

	createModelDir(t, tmpDir, "model-a", "v1")
	createModelDir(t, tmpDir, "model-a", "v2")

	err := loader.LoadAll(ctx)
	if err != nil {
		t.Fatalf("LoadAll: %v", err)
	}

	models := loader.List()
	if len(models) != 2 {
		t.Errorf("expected 2 model versions, got %d", len(models))
	}
}

func TestGetModelNotFound(t *testing.T) {
	loader, _ := setupTestLoader(t)

	_, err := loader.Get("nonexistent", "")
	if err == nil {
		t.Fatal("expected error for nonexistent model")
	}
}

func TestGetModelWithVersion(t *testing.T) {
	loader, tmpDir := setupTestLoader(t)
	ctx := context.Background()

	createModelDir(t, tmpDir, "my-model", "v1")
	createModelDir(t, tmpDir, "my-model", "v2")
	_ = loader.LoadAll(ctx)

	m, err := loader.Get("my-model", "v1")
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if m.ID != "my-model" {
		t.Errorf("ID = %q, want %q", m.ID, "my-model")
	}
	if m.Version != "v1" {
		t.Errorf("Version = %q, want %q", m.Version, "v1")
	}
	if string(m.Data) != "model-data-v1" {
		t.Errorf("Data = %q, want %q", string(m.Data), "model-data-v1")
	}
}

func TestGetModelLatestVersion(t *testing.T) {
	loader, tmpDir := setupTestLoader(t)
	ctx := context.Background()

	createModelDir(t, tmpDir, "latest-model", "v1")
	_ = loader.LoadAll(ctx)

	m, err := loader.Get("latest-model", "")
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if m.Version != "v1" {
		t.Errorf("Version = %q, want %q", m.Version, "v1")
	}
}

func TestGetModelWrongVersion(t *testing.T) {
	loader, tmpDir := setupTestLoader(t)
	ctx := context.Background()

	createModelDir(t, tmpDir, "model", "v1")
	_ = loader.LoadAll(ctx)

	_, err := loader.Get("model", "v999")
	if err == nil {
		t.Fatal("expected error for wrong version")
	}
}

func TestListEmpty(t *testing.T) {
	loader, _ := setupTestLoader(t)
	models := loader.List()
	if len(models) != 0 {
		t.Errorf("expected empty list, got %d", len(models))
	}
}

func TestListWithModels(t *testing.T) {
	loader, tmpDir := setupTestLoader(t)
	ctx := context.Background()

	createModelDir(t, tmpDir, "m1", "v1")
	createModelDir(t, tmpDir, "m2", "v1")
	_ = loader.LoadAll(ctx)

	models := loader.List()
	if len(models) != 2 {
		t.Errorf("expected 2 models, got %d", len(models))
	}
}

func TestReloadModel(t *testing.T) {
	loader, tmpDir := setupTestLoader(t)
	ctx := context.Background()

	createModelDir(t, tmpDir, "reload-model", "v1")
	_ = loader.LoadAll(ctx)

	// Update model data
	dir := filepath.Join(tmpDir, "reload-model", "v1")
	if err := os.WriteFile(filepath.Join(dir, "model.bin"), []byte("updated-data"), 0o644); err != nil {
		t.Fatalf("write updated model: %v", err)
	}

	err := loader.Reload(ctx, "reload-model", "v1")
	if err != nil {
		t.Fatalf("Reload: %v", err)
	}

	m, err := loader.Get("reload-model", "v1")
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if string(m.Data) != "updated-data" {
		t.Errorf("Data = %q, want %q", string(m.Data), "updated-data")
	}
}

func TestLoadAllNonexistentDir(t *testing.T) {
	logger, _ := zap.NewDevelopment()
	loader := NewLoader("/nonexistent/path", logger)
	ctx := context.Background()

	err := loader.LoadAll(ctx)
	if err == nil {
		t.Fatal("expected error for nonexistent directory")
	}
}

func TestLoadAllSkipsFiles(t *testing.T) {
	loader, tmpDir := setupTestLoader(t)
	ctx := context.Background()

	// Create a file (not a directory) in the models dir
	if err := os.WriteFile(filepath.Join(tmpDir, "not-a-dir"), []byte("data"), 0o644); err != nil {
		t.Fatalf("write file: %v", err)
	}

	// Create a model directory
	createModelDir(t, tmpDir, "real-model", "v1")

	err := loader.LoadAll(ctx)
	if err != nil {
		t.Fatalf("LoadAll: %v", err)
	}

	models := loader.List()
	if len(models) != 1 {
		t.Errorf("expected 1 model (skipping files), got %d", len(models))
	}
}

func TestLoadAllSkipsNonVersionDirs(t *testing.T) {
	loader, tmpDir := setupTestLoader(t)
	ctx := context.Background()

	// Create model dir with a non-version entry (file inside)
	modelDir := filepath.Join(tmpDir, "my-model")
	if err := os.MkdirAll(modelDir, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(modelDir, "readme.txt"), []byte("data"), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}

	// Also create a valid version
	createModelDir(t, tmpDir, "my-model", "v1")

	err := loader.LoadAll(ctx)
	if err != nil {
		t.Fatalf("LoadAll: %v", err)
	}

	models := loader.List()
	if len(models) != 1 {
		t.Errorf("expected 1 model, got %d", len(models))
	}
}

func TestModelSizeBytes(t *testing.T) {
	loader, tmpDir := setupTestLoader(t)
	ctx := context.Background()

	createModelDir(t, tmpDir, "sized-model", "v1")
	_ = loader.LoadAll(ctx)

	m, err := loader.Get("sized-model", "v1")
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if m.SizeBytes != int64(len("model-data-v1")) {
		t.Errorf("SizeBytes = %d, want %d", m.SizeBytes, len("model-data-v1"))
	}
}

func TestModelLoadedAt(t *testing.T) {
	loader, tmpDir := setupTestLoader(t)
	ctx := context.Background()

	createModelDir(t, tmpDir, "time-model", "v1")
	_ = loader.LoadAll(ctx)

	m, err := loader.Get("time-model", "v1")
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if m.LoadedAt.IsZero() {
		t.Error("expected non-zero LoadedAt")
	}
}
