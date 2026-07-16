package redact

import (
	"errors"
	"testing"
)

func TestFieldsRedactsSensitiveKeys(t *testing.T) {
	got := Fields(map[string]string{"authorization": "Bearer token", "symbol": "ABC-USD", "api_key": "secret"})
	if got["authorization"] != Mask || got["api_key"] != Mask || got["symbol"] != "ABC-USD" {
		t.Fatalf("redacted = %+v", got)
	}
}

func TestPublicErrorHidesInternalDetails(t *testing.T) {
	if PublicError(errors.New("postgres password leaked")) != "internal error" {
		t.Fatal("PublicError() should hide internal details")
	}
}
