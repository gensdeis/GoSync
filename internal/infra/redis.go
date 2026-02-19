package infra

import (
	"context"
	"fmt"

	"github.com/redis/go-redis/v9"

	"github.com/gosync/internal/config"
)

// NewRedisClient는 새로운 Redis 클라이언트 연결을 생성합니다.
func NewRedisClient(ctx context.Context, cfg config.RedisConfig) (*redis.Client, error) {
	client := redis.NewClient(&redis.Options{
		Addr:     cfg.Addr,
		Password: cfg.Password,
		DB:       cfg.DB,
	})

	if err := client.Ping(ctx).Err(); err != nil {
		return nil, fmt.Errorf("failed to ping redis: %w", err)
	}

	return client, nil
}
