package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	HTTP     HTTPConfig
	MinIO    MinIOConfig
	Database DatabaseConfig
	Worker   WorkerConfig
}

type HTTPConfig struct {
	Addr string
}

type MinIOConfig struct {
	Endpoint        string
	AccessKey       string
	SecretKey       string
	Bucket          string
	UseSSL          bool
	SignedURLExpiry time.Duration
}

type DatabaseConfig struct {
	URL   string
	Token string
}

type WorkerConfig struct {
	Concurrency int
	PollDelay   time.Duration
	LockTTL     time.Duration
}

func Load() (Config, error) {
	signedURLExpiry, err := time.ParseDuration(envOrDefault("MINIO_SIGNED_URL_EXPIRY", "1h"))
	if err != nil {
		return Config{}, fmt.Errorf("invalid MINIO_SIGNED_URL_EXPIRY: %w", err)
	}

	useSSL, err := strconv.ParseBool(envOrDefault("MINIO_USE_SSL", "false"))
	if err != nil {
		return Config{}, fmt.Errorf("invalid MINIO_USE_SSL: %w", err)
	}

	concurrency, err := strconv.Atoi(envOrDefault("WORKER_CONCURRENCY", "2"))
	if err != nil || concurrency < 1 {
		return Config{}, fmt.Errorf("WORKER_CONCURRENCY must be a positive integer")
	}

	pollDelay, err := time.ParseDuration(envOrDefault("WORKER_POLL_DELAY", "1s"))
	if err != nil {
		return Config{}, fmt.Errorf("invalid WORKER_POLL_DELAY: %w", err)
	}

	lockTTL, err := time.ParseDuration(envOrDefault("WORKER_LOCK_TTL", "5m"))
	if err != nil {
		return Config{}, fmt.Errorf("invalid WORKER_LOCK_TTL: %w", err)
	}

	cfg := Config{
		HTTP: HTTPConfig{Addr: envOrDefault("APP_ADDR", ":7878")},
		MinIO: MinIOConfig{
			Endpoint:        os.Getenv("MINIO_ENDPOINT"),
			AccessKey:       os.Getenv("MINIO_ACCESS_KEY"),
			SecretKey:       os.Getenv("MINIO_SECRET_KEY"),
			Bucket:          envOrDefault("MINIO_BUCKET", "generated-pdfs"),
			UseSSL:          useSSL,
			SignedURLExpiry: signedURLExpiry,
		},
		Database: DatabaseConfig{
			URL:   os.Getenv("DB_URL"),
			Token: os.Getenv("DB_TOKEN"),
		},
		Worker: WorkerConfig{
			Concurrency: concurrency,
			PollDelay:   pollDelay,
			LockTTL:     lockTTL,
		},
	}

	var missing []string
	if cfg.MinIO.Endpoint == "" {
		missing = append(missing, "MINIO_ENDPOINT")
	}
	if cfg.MinIO.AccessKey == "" {
		missing = append(missing, "MINIO_ACCESS_KEY")
	}
	if cfg.MinIO.SecretKey == "" {
		missing = append(missing, "MINIO_SECRET_KEY")
	}
	if cfg.Database.URL == "" {
		missing = append(missing, "DB_URL")
	}
	if cfg.Database.Token == "" && strings.HasPrefix(cfg.Database.URL, "libsql://") {
		missing = append(missing, "DB_TOKEN")
	}
	if len(missing) > 0 {
		return Config{}, fmt.Errorf("missing required environment variables: %s", strings.Join(missing, ", "))
	}

	return cfg, nil
}

func envOrDefault(key, fallback string) string {
	value := os.Getenv(key)
	if value == "" {
		return fallback
	}
	return value
}
