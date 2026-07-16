package ratelimit

import (
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
)

func TestRedisFixedWindowLimiter(t *testing.T) {
	server := miniredis.RunT(t)
	client := redis.NewClient(&redis.Options{Addr: server.Addr()})
	defer client.Close()

	limiter, err := NewRedisFixedWindowLimiter(client, RedisFixedWindowConfig{
		Key:    "order:tps",
		Limit:  2,
		Window: time.Second,
	})
	if err != nil {
		t.Fatalf("NewRedisFixedWindowLimiter() error = %v", err)
	}

	if !limiter.Allow() {
		t.Fatal("first Allow() = false, want true")
	}
	if !limiter.Allow() {
		t.Fatal("second Allow() = false, want true")
	}
	if limiter.Allow() {
		t.Fatal("third Allow() = true, want false")
	}

	server.FastForward(time.Second)
	if !limiter.Allow() {
		t.Fatal("Allow() after window = false, want true")
	}
}

func TestRedisFixedWindowLimiterRejectsInvalidConfig(t *testing.T) {
	server := miniredis.RunT(t)
	client := redis.NewClient(&redis.Options{Addr: server.Addr()})
	defer client.Close()

	tests := []RedisFixedWindowConfig{
		{Key: "", Limit: 1, Window: time.Second},
		{Key: "order:tps", Limit: 0, Window: time.Second},
		{Key: "order:tps", Limit: 1, Window: 0},
	}
	for _, tt := range tests {
		if _, err := NewRedisFixedWindowLimiter(client, tt); err == nil {
			t.Fatalf("NewRedisFixedWindowLimiter(%+v) succeeded, want error", tt)
		}
	}
}

func TestRedisFixedWindowLimiterFailsClosedOnRedisError(t *testing.T) {
	server := miniredis.RunT(t)
	client := redis.NewClient(&redis.Options{Addr: server.Addr()})
	limiter, err := NewRedisFixedWindowLimiter(client, RedisFixedWindowConfig{
		Key:    "order:tps",
		Limit:  1,
		Window: time.Second,
	})
	if err != nil {
		t.Fatalf("NewRedisFixedWindowLimiter() error = %v", err)
	}
	server.Close()
	defer client.Close()

	if limiter.Allow() {
		t.Fatal("Allow() = true after Redis close, want fail closed")
	}
}
