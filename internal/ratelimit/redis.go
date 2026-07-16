package ratelimit

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"
)

var ErrInvalidLimiterConfig = errors.New("invalid limiter config")

type RedisFixedWindowConfig struct {
	Key    string
	Limit  int64
	Window time.Duration
}

type RedisFixedWindowLimiter struct {
	client redis.Cmdable
	config RedisFixedWindowConfig
}

func NewRedisFixedWindowLimiter(client redis.Cmdable, config RedisFixedWindowConfig) (*RedisFixedWindowLimiter, error) {
	if client == nil {
		return nil, fmt.Errorf("%w: redis client is nil", ErrInvalidLimiterConfig)
	}
	if config.Key == "" {
		return nil, fmt.Errorf("%w: key is required", ErrInvalidLimiterConfig)
	}
	if config.Limit <= 0 {
		return nil, fmt.Errorf("%w: limit must be positive", ErrInvalidLimiterConfig)
	}
	if config.Window <= 0 {
		return nil, fmt.Errorf("%w: window must be positive", ErrInvalidLimiterConfig)
	}

	return &RedisFixedWindowLimiter{client: client, config: config}, nil
}

func (l *RedisFixedWindowLimiter) Allow() bool {
	ctx := context.Background()
	count, err := l.client.Incr(ctx, l.config.Key).Result()
	if err != nil {
		return false
	}
	if count == 1 {
		if err := l.client.Expire(ctx, l.config.Key, l.config.Window).Err(); err != nil {
			return false
		}
	}

	return count <= l.config.Limit
}
