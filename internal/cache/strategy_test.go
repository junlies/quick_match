package cache

import (
	"context"
	"errors"
	"testing"
	"time"
)

type fakeStore struct{}

func (fakeStore) Get(context.Context, string) ([]byte, error) {
	return nil, nil
}

func (fakeStore) Set(context.Context, string, []byte, time.Duration) error {
	return nil
}

func (fakeStore) Delete(context.Context, string) error {
	return nil
}

func TestKeyBuilders(t *testing.T) {
	if key := SymbolKey("BTC-USDT"); key != "symbol:BTC-USDT" {
		t.Fatalf("SymbolKey() = %q", key)
	}
	if key := RateLimitKey("user", "42"); key != "rate_limit:user:42" {
		t.Fatalf("RateLimitKey() = %q", key)
	}
}

func TestDefaultStrategy(t *testing.T) {
	strategy := DefaultStrategy()

	if strategy.SymbolTTL != 5*time.Minute {
		t.Fatalf("SymbolTTL = %s, want 5m", strategy.SymbolTTL)
	}
	if strategy.RateLimitTTL != time.Second {
		t.Fatalf("RateLimitTTL = %s, want 1s", strategy.RateLimitTTL)
	}
	if !strategy.FallbackToSource {
		t.Fatal("FallbackToSource = false, want true")
	}
	if strategy.StaleSymbolTTL != 30*time.Second {
		t.Fatalf("StaleSymbolTTL = %s, want 30s", strategy.StaleSymbolTTL)
	}
	if !strategy.RoleAllowed(RoleSymbolCache) || !strategy.RoleAllowed(RoleRateLimit) {
		t.Fatalf("default strategy roles = %v, want symbol cache and rate limit", strategy.AllowedRoles)
	}
	if strategy.RoleAllowed(RoleSourceOfTruth) {
		t.Fatalf("default strategy must not allow Redis as source of truth")
	}
	if err := strategy.Validate(); err != nil {
		t.Fatalf("Validate() error = %v", err)
	}
}

func TestStrategyRejectsUnsafeValues(t *testing.T) {
	tests := []struct {
		name   string
		mutate func(Strategy) Strategy
	}{
		{name: "zero symbol ttl", mutate: func(s Strategy) Strategy { s.SymbolTTL = 0; return s }},
		{name: "zero rate limit ttl", mutate: func(s Strategy) Strategy { s.RateLimitTTL = 0; return s }},
		{name: "fallback disabled", mutate: func(s Strategy) Strategy { s.FallbackToSource = false; return s }},
		{name: "source of truth role", mutate: func(s Strategy) Strategy {
			s.AllowedRoles = append(s.AllowedRoles, RoleSourceOfTruth)
			return s
		}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.mutate(DefaultStrategy()).Validate()
			if !errors.Is(err, ErrUnsafeCacheStrategy) {
				t.Fatalf("Validate() error = %v, want ErrUnsafeCacheStrategy", err)
			}
		})
	}
}

func TestStoreInterface(t *testing.T) {
	var _ Store = fakeStore{}
}
