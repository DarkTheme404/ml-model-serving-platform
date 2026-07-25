package model

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"go.uber.org/zap"

	"github.com/DarkTheme404/ml-model-serving-platform/internal/metrics"
)

// Loader отвечает за загрузку и управление ML-моделями в памяти.
// Поддерживает hot-reload при изменении файлов модели.
type Loader struct {
	modelsDir string
	mu        sync.RWMutex
	models    map[string]*LoadedModel
	logger    *zap.Logger
}

// LoadedModel — загруженная модель с метаданными.
type LoadedModel struct {
	ID        string
	Version   string
	Data      []byte
	LoadedAt  time.Time
	SizeBytes int64
}

// NewLoader создаёт новый загрузчик моделей.
func NewLoader(modelsDir string, logger *zap.Logger) *Loader {
	return &Loader{
		modelsDir: modelsDir,
		models:    make(map[string]*LoadedModel),
		logger:    logger,
	}
}

// LoadAll загружает все модели из директории.
// Структура: models/<model_id>/<version>/model.bin
func (l *Loader) LoadAll(ctx context.Context) error {
	entries, err := os.ReadDir(l.modelsDir)
	if err != nil {
		return fmt.Errorf("read models dir: %w", err)
	}

	loaded := 0
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}

		modelID := entry.Name()
		if err := l.loadModelVersions(ctx, modelID); err != nil {
			l.logger.Error("failed to load model",
				zap.String("model_id", modelID),
				zap.Error(err),
			)
			continue
		}
		loaded++
	}

	metrics.ActiveModels.Set(float64(loaded))
	l.logger.Info("models loaded", zap.Int("count", loaded))
	return nil
}

// loadModelVersions загружает все версии конкретной модели.
func (l *Loader) loadModelVersions(ctx context.Context, modelID string) error {
	modelPath := filepath.Join(l.modelsDir, modelID)
	versions, err := os.ReadDir(modelPath)
	if err != nil {
		return fmt.Errorf("read model versions: %w", err)
	}

	for _, ver := range versions {
		if !ver.IsDir() {
			continue
		}

		if err := l.loadVersion(ctx, modelID, ver.Name()); err != nil {
			l.logger.Error("failed to load version",
				zap.String("model_id", modelID),
				zap.String("version", ver.Name()),
				zap.Error(err),
			)
			continue
		}
	}

	return nil
}

// loadVersion загружает конкретную версию модели в память.
func (l *Loader) loadVersion(ctx context.Context, modelID, version string) error {
	modelFile := filepath.Join(l.modelsDir, modelID, version, "model.bin")

	info, err := os.Stat(modelFile)
	if err != nil {
		return fmt.Errorf("stat model file: %w", err)
	}

	data, err := os.ReadFile(modelFile)
	if err != nil {
		return fmt.Errorf("read model file: %w", err)
	}

	key := fmt.Sprintf("%s:%s", modelID, version)

	l.mu.Lock()
	l.models[key] = &LoadedModel{
		ID:        modelID,
		Version:   version,
		Data:      data,
		LoadedAt:  time.Now(),
		SizeBytes: info.Size(),
	}
	l.mu.Unlock()

	metrics.ModelSizeBytes.WithLabelValues(modelID, version).Set(float64(info.Size()))

	l.logger.Info("model loaded",
		zap.String("model_id", modelID),
		zap.String("version", version),
		zap.Int64("size_bytes", info.Size()),
	)

	return nil
}

// Get возвращает загруженную модель по ID и версии.
// Если version пустая — возвращает production-версию.
func (l *Loader) Get(modelID, version string) (*LoadedModel, error) {
	l.mu.RLock()
	defer l.mu.RUnlock()

	if version == "" {
		// Ищем последнюю версию по timestamp
		var latest *LoadedModel
		for _, m := range l.models {
			if m.ID == modelID {
				if latest == nil || m.LoadedAt.After(latest.LoadedAt) {
					latest = m
				}
			}
		}
		if latest == nil {
			return nil, fmt.Errorf("model %s not found", modelID)
		}
		return latest, nil
	}

	key := fmt.Sprintf("%s:%s", modelID, version)
	m, ok := l.models[key]
	if !ok {
		return nil, fmt.Errorf("model %s:%s not found", modelID, version)
	}
	return m, nil
}

// Reload перезагружает конкретную модель (hot-reload).
func (l *Loader) Reload(ctx context.Context, modelID, version string) error {
	l.logger.Info("reloading model",
		zap.String("model_id", modelID),
		zap.String("version", version),
	)

	// Удаляем старую версию из кэша
	key := fmt.Sprintf("%s:%s", modelID, version)
	l.mu.Lock()
	delete(l.models, key)
	l.mu.Unlock()

	// Загружаем заново
	return l.loadVersion(ctx, modelID, version)
}

// List возвращает список всех загруженных моделей.
func (l *Loader) List() []*LoadedModel {
	l.mu.RLock()
	defer l.mu.RUnlock()

	result := make([]*LoadedModel, 0, len(l.models))
	for _, m := range l.models {
		result = append(result, m)
	}
	return result
}
