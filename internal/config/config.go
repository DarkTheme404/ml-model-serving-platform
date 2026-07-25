package config

import (
	"fmt"
	"os"
	"strconv"
	"time"
)

// Config хранит конфигурацию сервиса.
// Загружается из переменных окружения с дефолтными значениями.
type Config struct {
	Server    ServerConfig
	Redis     RedisConfig
	Postgres  PostgresConfig
	Model     ModelConfig
	Metrics   MetricsConfig
	RateLimit RateLimitConfig
	TFServing TFServingConfig
}

type TFServingConfig struct {
	Addr        string
	ModelName   string
	ModelVersion int64
}

type ServerConfig struct {
	Port            int
	GRPCPort        int
	ReadTimeout     time.Duration
	WriteTimeout    time.Duration
	MaxRecvMsgSize  int
	MaxSendMsgSize  int
}

type RedisConfig struct {
	Addr         string
	Password     string
	DB           int
	PoolSize     int
	ReadTimeout  time.Duration
	WriteTimeout time.Duration
}

type PostgresConfig struct {
	DSN             string
	MaxOpenConns    int
	MaxIdleConns    int
	ConnMaxLifetime time.Duration
}

type ModelConfig struct {
	ModelsDir       string
	MaxModelSizeMB  int64
	LoadTimeout     time.Duration
	PredictTimeout  time.Duration
	MaxConcurrent   int
}

type MetricsConfig struct {
	Enabled bool
	Port    int
	Path    string
}

type RateLimitConfig struct {
	RequestsPerSecond float64
	BurstSize         int
}

// Load загружает конфигурацию из переменных окружения.
func Load() (*Config, error) {
	cfg := &Config{
		Server: ServerConfig{
			Port:           getEnvInt("PORT", 8080),
			GRPCPort:       getEnvInt("GRPC_PORT", 9090),
			ReadTimeout:    getEnvDuration("READ_TIMEOUT", 30*time.Second),
			WriteTimeout:   getEnvDuration("WRITE_TIMEOUT", 30*time.Second),
			MaxRecvMsgSize: getEnvInt("MAX_RECV_MSG_SIZE", 100*1024*1024),
			MaxSendMsgSize: getEnvInt("MAX_SEND_MSG_SIZE", 100*1024*1024),
		},
		Redis: RedisConfig{
			Addr:         getEnv("REDIS_ADDR", "localhost:6379"),
			Password:     getEnv("REDIS_PASSWORD", ""),
			DB:           getEnvInt("REDIS_DB", 0),
			PoolSize:     getEnvInt("REDIS_POOL_SIZE", 10),
			ReadTimeout:  getEnvDuration("REDIS_READ_TIMEOUT", 3*time.Second),
			WriteTimeout: getEnvDuration("REDIS_WRITE_TIMEOUT", 3*time.Second),
		},
		Postgres: PostgresConfig{
			DSN:             getEnv("DATABASE_URL", "postgres://localhost:5432/mlplatform?sslmode=disable"),
			MaxOpenConns:    getEnvInt("PG_MAX_OPEN_CONNS", 25),
			MaxIdleConns:    getEnvInt("PG_MAX_IDLE_CONNS", 5),
			ConnMaxLifetime: getEnvDuration("PG_CONN_MAX_LIFETIME", 5*time.Minute),
		},
		Model: ModelConfig{
			ModelsDir:      getEnv("MODELS_DIR", "/models"),
			MaxModelSizeMB: getEnvInt64("MAX_MODEL_SIZE_MB", 500),
			LoadTimeout:    getEnvDuration("MODEL_LOAD_TIMEOUT", 60*time.Second),
			PredictTimeout: getEnvDuration("PREDICT_TIMEOUT", 5*time.Second),
			MaxConcurrent:  getEnvInt("MAX_CONCURRENT_PREDICTS", 100),
		},
		Metrics: MetricsConfig{
			Enabled: getEnv("METRICS_ENABLED", "true") == "true",
			Port:    getEnvInt("METRICS_PORT", 9091),
			Path:    getEnv("METRICS_PATH", "/metrics"),
		},
		RateLimit: RateLimitConfig{
			RequestsPerSecond: getEnvFloat("RATE_LIMIT_RPS", 100),
			BurstSize:         getEnvInt("RATE_LIMIT_BURST", 200),
		},
		TFServing: TFServingConfig{
			Addr:         getEnv("TF_SERVING_ADDR", "localhost:8500"),
			ModelName:    getEnv("TF_SERVING_MODEL", "default"),
			ModelVersion: getEnvInt64("TF_SERVING_VERSION", 1),
		},
	}

	if err := cfg.validate(); err != nil {
		return nil, fmt.Errorf("config validation: %w", err)
	}

	return cfg, nil
}

func (c *Config) validate() error {
	if c.Server.Port <= 0 || c.Server.Port > 65535 {
		return fmt.Errorf("invalid server port: %d", c.Server.Port)
	}
	if c.Server.GRPCPort <= 0 || c.Server.GRPCPort > 65535 {
		return fmt.Errorf("invalid grpc port: %d", c.Server.GRPCPort)
	}
	if c.Redis.Addr == "" {
		return fmt.Errorf("redis address is required")
	}
	if c.Postgres.DSN == "" {
		return fmt.Errorf("postgres DSN is required")
	}
	return nil
}

func getEnv(key, defaultVal string) string {
	if val := os.Getenv(key); val != "" {
		return val
	}
	return defaultVal
}

func getEnvInt(key string, defaultVal int) int {
	if val := os.Getenv(key); val != "" {
		if n, err := strconv.Atoi(val); err == nil {
			return n
		}
	}
	return defaultVal
}

func getEnvInt64(key string, defaultVal int64) int64 {
	if val := os.Getenv(key); val != "" {
		if n, err := strconv.ParseInt(val, 10, 64); err == nil {
			return n
		}
	}
	return defaultVal
}

func getEnvFloat(key string, defaultVal float64) float64 {
	if val := os.Getenv(key); val != "" {
		if n, err := strconv.ParseFloat(val, 64); err == nil {
			return n
		}
	}
	return defaultVal
}

func getEnvDuration(key string, defaultVal time.Duration) time.Duration {
	if val := os.Getenv(key); val != "" {
		if d, err := time.ParseDuration(val); err == nil {
			return d
		}
	}
	return defaultVal
}
