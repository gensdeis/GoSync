package config

import (
	"os"
	"strconv"
	"time"
)

// Config는 환경 변수에서 로드된 모든 애플리케이션 설정을 보유합니다.
type Config struct {
	Server   ServerConfig
	Redis    RedisConfig
	Postgres PostgresConfig
	Worker   WorkerConfig
}

// ServerConfig는 HTTP 서버 설정을 보유합니다.
type ServerConfig struct {
	Port         string
	ReadTimeout  time.Duration
	WriteTimeout time.Duration
}

// RedisConfig는 Redis 연결 설정을 보유합니다.
type RedisConfig struct {
	Addr     string
	Password string
	DB       int
}

// PostgresConfig는 PostgreSQL 연결 설정을 보유합니다.
type PostgresConfig struct {
	DSN             string
	MaxConns        int
	MinConns        int
	MaxConnLifetime time.Duration
}

// WorkerConfig는 워커 풀 설정을 보유합니다.
type WorkerConfig struct {
	Count      int
	JobTimeout time.Duration
	MaxRetry   int
	BaseDelay  time.Duration
	MaxDelay   time.Duration
}

// Load는 합리적인 기본값과 함께 환경 변수에서 구성을 읽어옵니다.
func Load() *Config {

	return &Config{
		Server: ServerConfig{
			Port:         getEnv("SERVER_PORT", "8080"),
			ReadTimeout:  getDurationEnv("SERVER_READ_TIMEOUT", 10*time.Second),
			WriteTimeout: getDurationEnv("SERVER_WRITE_TIMEOUT", 10*time.Second),
		},
		Redis: RedisConfig{
			Addr:     getEnv("REDIS_ADDR", "localhost:6379"),
			Password: getEnv("REDIS_PASSWORD", ""),
			DB:       getIntEnv("REDIS_DB", 0),
		},
		Postgres: PostgresConfig{
			DSN:             getEnv("POSTGRES_DSN", "postgres://gosync:gosync@localhost:5432/gosync?sslmode=disable"),
			MaxConns:        getIntEnv("POSTGRES_MAX_CONNS", 10),
			MinConns:        getIntEnv("POSTGRES_MIN_CONNS", 2),
			MaxConnLifetime: getDurationEnv("POSTGRES_MAX_CONN_LIFETIME", 30*time.Minute),
		},
		Worker: WorkerConfig{
			Count:      getIntEnv("WORKER_COUNT", 5),
			JobTimeout: getDurationEnv("WORKER_JOB_TIMEOUT", 30*time.Second),
			MaxRetry:   getIntEnv("WORKER_MAX_RETRY", 3),
			BaseDelay:  getDurationEnv("WORKER_BASE_DELAY", 1*time.Second),
			MaxDelay:   getDurationEnv("WORKER_MAX_DELAY", 60*time.Second),
		},
	}
}

func getEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func getIntEnv(key string, fallback int) int {
	if v := os.Getenv(key); v != "" {
		if i, err := strconv.Atoi(v); err == nil {
			return i
		}
	}
	return fallback
}

func getDurationEnv(key string, fallback time.Duration) time.Duration {
	if v := os.Getenv(key); v != "" {
		if d, err := time.ParseDuration(v); err == nil {
			return d
		}
	}
	return fallback
}
