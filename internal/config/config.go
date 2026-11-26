package config

import (
	"fmt"
	"net/url"
	"os"
	"strconv"
	"time"
)

type Config struct {
	ServiceName string
	ServerPort  string
	GinMode     string
	LogLevel    string

	DatabaseURL      string
	DBPoolMaxSize    int32
	DBPoolMinIdle    int32
	DBAcquireTimeout time.Duration

	ShutdownTimeout time.Duration
}

func Load() (*Config, error) {
	cfg := &Config{
		ServiceName:      "gin-backend",
		ServerPort:       getEnv("SERVER_PORT", "8080"),
		GinMode:          getEnv("GIN_MODE", "release"),
		LogLevel:         getEnv("LOG_LEVEL", "INFO"),
		DBAcquireTimeout: 5 * time.Second,
		ShutdownTimeout:  20 * time.Second,
	}
	var err error
	if cfg.DBPoolMaxSize, err = getInt32("DB_POOL_MAX_SIZE", 20); err != nil {
		return nil, err
	}
	if cfg.DBPoolMinIdle, err = getInt32("DB_POOL_MIN_IDLE", 5); err != nil {
		return nil, err
	}
	cfg.DatabaseURL = getEnv("DATABASE_URL", (&url.URL{
		Scheme: "postgres",
		User:   url.UserPassword(getEnv("DB_USER", "postgres"), getEnv("DB_PASSWORD", "postgres")),
		Host:   getEnv("DB_HOST", "localhost") + ":" + getEnv("DB_PORT", "5432"),
		Path:   "/" + getEnv("DB_NAME", "postgres-db"),
	}).String())
	return cfg, nil
}

func getEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func getInt32(key string, fallback int32) (int32, error) {
	v := os.Getenv(key)
	if v == "" {
		return fallback, nil
	}
	n, err := strconv.ParseInt(v, 10, 32)
	if err != nil {
		return 0, fmt.Errorf("%s: %w", key, err)
	}
	return int32(n), nil
}
