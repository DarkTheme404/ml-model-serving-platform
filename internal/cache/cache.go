package cache

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"

	"github.com/DarkTheme404/ml-model-serving-platform/internal/metrics"
)

// PredictorCache — кэш результатов инференса на Redis.
// Ключ — SHA-256 хэш от (model_id + version + input_data).
// Значение — сериализованный PredictResponse.
type PredictorCache struct {
	client *redis.Client
	ttl    time.Duration
}

// NewPredictorCache создаёт новый экземпляр кэша.
func NewPredictorCache(addr, password string, db int, ttl time.Duration) (*PredictorCache, error) {
	client := redis.NewClient(&redis.Options{
		Addr:         addr,
		Password:     password,
		DB:           db,
		PoolSize:     10,
		ReadTimeout:  3 * time.Second,
		WriteTimeout: 3 * time.Second,
	})

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if err := client.Ping(ctx).Err(); err != nil {
		return nil, fmt.Errorf("redis ping: %w", err)
	}

	return &PredictorCache{
		client: client,
		ttl:    ttl,
	}, nil
}

// CachedResult обёртка для JSON-сериализации.
type CachedResult struct {
	Predictions []PredictionJSON `json:"predictions"`
	LatencyMs   int64            `json:"latency_ms"`
	ModelVer    string           `json:"model_version"`
}

type PredictionJSON struct {
	Label      string            `json:"label"`
	Confidence float32           `json:"confidence"`
	Metadata   map[string]string `json:"metadata,omitempty"`
}

// Get ищет результат по хэшу входных данных.
// Возвращает nil если не найден.
func (c *PredictorCache) Get(ctx context.Context, modelID string, data []byte) (*CachedResult, error) {
	key := c.buildKey(modelID, data)

	val, err := c.client.Get(ctx, key).Bytes()
	if err == redis.Nil {
		metrics.CacheMisses.WithLabelValues(modelID).Inc()
		return nil, nil
	}
	if err != nil {
		metrics.CacheMisses.WithLabelValues(modelID).Inc()
		return nil, fmt.Errorf("redis get: %w", err)
	}

	metrics.CacheHits.WithLabelValues(modelID).Inc()

	var result CachedResult
	if err := json.Unmarshal(val, &result); err != nil {
		return nil, fmt.Errorf("unmarshal cached result: %w", err)
	}

	return &result, nil
}

// Set сохраняет результат в кэш с TTL.
func (c *PredictorCache) Set(ctx context.Context, modelID string, data []byte, result *CachedResult) error {
	key := c.buildKey(modelID, data)

	raw, err := json.Marshal(result)
	if err != nil {
		return fmt.Errorf("marshal result: %w", err)
	}

	return c.client.Set(ctx, key, raw, c.ttl).Err()
}

// Delete удаляет кэш для конкретной модели (при обновлении модели).
func (c *PredictorCache) Delete(ctx context.Context, modelID string) error {
	pattern := fmt.Sprintf("ml:%s:*", modelID)
	iter := c.client.Scan(ctx, 0, pattern, 100).Iterator()
	for iter.Next(ctx) {
		if err := c.client.Del(ctx, iter.Val()).Err(); err != nil {
			return err
		}
	}
	return iter.Err()
}

// Close закрывает соединение с Redis.
func (c *PredictorCache) Close() error {
	return c.client.Close()
}

// buildKey формирует ключ кэша: ml:<model_id>:<sha256(data)>.
func (c *PredictorCache) buildKey(modelID string, data []byte) string {
	h := sha256.Sum256(data)
	return fmt.Sprintf("ml:%s:%s", modelID, hex.EncodeToString(h[:]))
}
