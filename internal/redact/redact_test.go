package redact

import (
	"errors"
	"testing"
)

func TestFieldsRedactsSensitiveKeys(t *testing.T) {
	got := Fields(map[string]string{"authorization": "Bearer token", "symbol": "BTC-USDT", "api_key": "secret"})
	if got["authorization"] != Mask || got["api_key"] != Mask || got["symbol"] != "BTC-USDT" {
		t.Fatalf("redacted = %+v", got)
	}
}

func TestPublicErrorHidesInternalDetails(t *testing.T) {
	if PublicError(errors.New("postgres password leaked")) != "internal error" {
		t.Fatal("PublicError() should hide internal details")
	}
}
