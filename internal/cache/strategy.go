package cache

import (
	"context"
	"errors"
	"fmt"
	"time"
)

var ErrUnsafeCacheStrategy = errors.New("unsafe cache strategy")

type Role string

const (
	RoleSymbolCache   Role = "SYMBOL_CACHE"
	RoleRateLimit     Role = "RATE_LIMIT"
	RoleSourceOfTruth Role = "SOURCE_OF_TRUTH"
)

type Strategy struct {
	SymbolTTL        time.Duration
	RateLimitTTL     time.Duration
	FallbackToSource bool
	StaleSymbolTTL   time.Duration
	AllowedRoles     []Role
}

type Store interface {
	Get(ctx context.Context, key string) ([]byte, error)
	Set(ctx context.Context, key string, value []byte, ttl time.Duration) error
	Delete(ctx context.Context, key string) error
}

func DefaultStrategy() Strategy {
	return Strategy{
		SymbolTTL:        5 * time.Minute,
		RateLimitTTL:     time.Second,
		FallbackToSource: true,
		StaleSymbolTTL:   30 * time.Second,
		AllowedRoles:     []Role{RoleSymbolCache, RoleRateLimit},
	}
}

func (s Strategy) Validate() error {
	if s.SymbolTTL <= 0 {
		return fmt.Errorf("%w: symbol ttl must be positive", ErrUnsafeCacheStrategy)
	}
	if s.RateLimitTTL <= 0 {
		return fmt.Errorf("%w: rate limit ttl must be positive", ErrUnsafeCacheStrategy)
	}
	if !s.FallbackToSource {
		return fmt.Errorf("%w: fallback to source of truth must be enabled", ErrUnsafeCacheStrategy)
	}
	if s.StaleSymbolTTL < 0 {
		return fmt.Errorf("%w: stale symbol ttl must be non-negative", ErrUnsafeCacheStrategy)
	}
	if s.RoleAllowed(RoleSourceOfTruth) {
		return fmt.Errorf("%w: redis must not be source of truth", ErrUnsafeCacheStrategy)
	}

	return nil
}

func (s Strategy) RoleAllowed(role Role) bool {
	for _, allowed := range s.AllowedRoles {
		if allowed == role {
			return true
		}
	}

	return false
}

func SymbolKey(symbol string) string {
	return "symbol:" + symbol
}

func RateLimitKey(scope, id string) string {
	return "rate_limit:" + scope + ":" + id
}
