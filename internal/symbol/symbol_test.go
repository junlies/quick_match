package symbol

import (
	"errors"
	"math"
	"math/big"
	"testing"
)

func testSymbol() Symbol {
	return Symbol{
		Code:       "BTC-USDT",
		BaseAsset:  "BTC",
		QuoteAsset: "USDT",
		PriceScale: 2,
		QtyScale:   8,
		TickSize:   5,
		LotSize:    10,
		Status:     StatusTrading,
	}
}

func TestValidateAcceptsValidSymbol(t *testing.T) {
	if err := testSymbol().Validate(); err != nil {
		t.Fatalf("Validate() error = %v", err)
	}
}

func TestValidateRejectsInvalidSymbolConfig(t *testing.T) {
	tests := []struct {
		name   string
		mutate func(Symbol) Symbol
	}{
		{name: "empty code", mutate: func(s Symbol) Symbol { s.Code = ""; return s }},
		{name: "empty base asset", mutate: func(s Symbol) Symbol { s.BaseAsset = ""; return s }},
		{name: "empty quote asset", mutate: func(s Symbol) Symbol { s.QuoteAsset = ""; return s }},
		{name: "negative price scale", mutate: func(s Symbol) Symbol { s.PriceScale = -1; return s }},
		{name: "negative qty scale", mutate: func(s Symbol) Symbol { s.QtyScale = -1; return s }},
		{name: "zero tick size", mutate: func(s Symbol) Symbol { s.TickSize = 0; return s }},
		{name: "zero lot size", mutate: func(s Symbol) Symbol { s.LotSize = 0; return s }},
		{name: "negative price limit low", mutate: func(s Symbol) Symbol { s.PriceLimitLow = -1; return s }},
		{name: "price limit high below low", mutate: func(s Symbol) Symbol { s.PriceLimitLow = 100; s.PriceLimitHigh = 99; return s }},
		{name: "negative min notional", mutate: func(s Symbol) Symbol { s.MinNotional = -1; return s }},
		{name: "max notional below min notional", mutate: func(s Symbol) Symbol { s.MinNotional = 100; s.MaxNotional = 99; return s }},
		{name: "negative min order qty", mutate: func(s Symbol) Symbol { s.MinOrderQty = -1; return s }},
		{name: "max order qty below min order qty", mutate: func(s Symbol) Symbol { s.MinOrderQty = 100; s.MaxOrderQty = 99; return s }},
		{name: "invalid status", mutate: func(s Symbol) Symbol { s.Status = "UNKNOWN"; return s }},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.mutate(testSymbol()).Validate()
			if !errors.Is(err, ErrInvalidSymbol) {
				t.Fatalf("Validate() error = %v, want ErrInvalidSymbol", err)
			}
		})
	}
}

func TestValidateAcceptsExpandedStatuses(t *testing.T) {
	for _, status := range []Status{StatusTrading, StatusHalted, StatusAuctionOpen, StatusAuctionClose, StatusClosed, StatusDelisted} {
		rule := testSymbol()
		rule.Status = status
		if err := rule.Validate(); err != nil {
			t.Fatalf("Validate() status %s error = %v", status, err)
		}
	}
}

func TestParsePriceAndQty(t *testing.T) {
	s := testSymbol()

	price, err := s.ParsePrice("63123.45")
	if err != nil {
		t.Fatalf("ParsePrice() error = %v", err)
	}
	if price != 6312345 {
		t.Fatalf("price = %d, want 6312345", price)
	}

	qty, err := s.ParseQty("0.00123456")
	if err != nil {
		t.Fatalf("ParseQty() error = %v", err)
	}
	if qty != 123456 {
		t.Fatalf("qty = %d, want 123456", qty)
	}

	paddedPrice, err := s.ParsePrice("10.5")
	if err != nil {
		t.Fatalf("ParsePrice() error = %v", err)
	}
	if paddedPrice != 1050 {
		t.Fatalf("padded price = %d, want 1050", paddedPrice)
	}
}

func TestParseDecimalRejectsInvalidInput(t *testing.T) {
	s := testSymbol()
	tests := []string{
		"",
		" 1.23",
		"1.23 ",
		"-1.23",
		"+1.23",
		"1.234",
		"1.",
		".1",
		"1..2",
		"1e2",
		"abc",
	}

	for _, input := range tests {
		t.Run(input, func(t *testing.T) {
			_, err := s.ParsePrice(input)
			if !errors.Is(err, ErrInvalidDecimal) {
				t.Fatalf("ParsePrice(%q) error = %v, want ErrInvalidDecimal", input, err)
			}
		})
	}
}

func TestParseDecimalRejectsInt64Overflow(t *testing.T) {
	s := testSymbol()

	_, err := s.ParsePrice("92233720368547758.08")
	if !errors.Is(err, ErrInvalidDecimal) {
		t.Fatalf("ParsePrice() error = %v, want ErrInvalidDecimal", err)
	}
}

func TestFormatPriceAndQty(t *testing.T) {
	s := testSymbol()

	price, err := s.FormatPrice(6312345)
	if err != nil {
		t.Fatalf("FormatPrice() error = %v", err)
	}
	if price != "63123.45" {
		t.Fatalf("price = %q, want 63123.45", price)
	}

	qty, err := s.FormatQty(123456)
	if err != nil {
		t.Fatalf("FormatQty() error = %v", err)
	}
	if qty != "0.00123456" {
		t.Fatalf("qty = %q, want 0.00123456", qty)
	}
}

func TestFormatRejectsNegativeValues(t *testing.T) {
	_, err := testSymbol().FormatPrice(-1)
	if !errors.Is(err, ErrInvalidDecimal) {
		t.Fatalf("FormatPrice() error = %v, want ErrInvalidDecimal", err)
	}
}

func TestValidatePriceTickAndQtyLot(t *testing.T) {
	s := testSymbol()

	if err := s.ValidatePriceTick(1050); err != nil {
		t.Fatalf("ValidatePriceTick() error = %v", err)
	}
	if err := s.ValidateQtyLot(123450); err != nil {
		t.Fatalf("ValidateQtyLot() error = %v", err)
	}

	if err := s.ValidatePriceTick(1051); !errors.Is(err, ErrPrecision) {
		t.Fatalf("ValidatePriceTick() error = %v, want ErrPrecision", err)
	}
	if err := s.ValidateQtyLot(123456); !errors.Is(err, ErrPrecision) {
		t.Fatalf("ValidateQtyLot() error = %v, want ErrPrecision", err)
	}
}

func TestValidatePriceBand(t *testing.T) {
	s := testSymbol()
	s.PriceLimitLow = 1000
	s.PriceLimitHigh = 2000

	if err := s.ValidatePriceBand(1000); err != nil {
		t.Fatalf("ValidatePriceBand() low boundary error = %v", err)
	}
	if err := s.ValidatePriceBand(2000); err != nil {
		t.Fatalf("ValidatePriceBand() high boundary error = %v", err)
	}
	if err := s.ValidatePriceBand(999); !errors.Is(err, ErrPrecision) {
		t.Fatalf("ValidatePriceBand() below low error = %v, want ErrPrecision", err)
	}
	if err := s.ValidatePriceBand(2001); !errors.Is(err, ErrPrecision) {
		t.Fatalf("ValidatePriceBand() above high error = %v, want ErrPrecision", err)
	}
}

func TestNotionalUsesBigInt(t *testing.T) {
	result, err := testSymbol().Notional(math.MaxInt64, math.MaxInt64)
	if err != nil {
		t.Fatalf("Notional() error = %v", err)
	}

	want := new(big.Int).Mul(big.NewInt(math.MaxInt64), big.NewInt(math.MaxInt64))
	if result.Cmp(want) != 0 {
		t.Fatalf("notional = %s, want %s", result.String(), want.String())
	}
}

func TestNotionalRejectsNegativeInputs(t *testing.T) {
	_, err := testSymbol().Notional(-1, 1)
	if !errors.Is(err, ErrInvalidDecimal) {
		t.Fatalf("Notional() error = %v, want ErrInvalidDecimal", err)
	}
}

func TestValidateQtyBounds(t *testing.T) {
	s := testSymbol()
	s.MinOrderQty = 100
	s.MaxOrderQty = 1000

	if err := s.ValidateQtyBounds(100); err != nil {
		t.Fatalf("ValidateQtyBounds() min boundary error = %v", err)
	}
	if err := s.ValidateQtyBounds(1000); err != nil {
		t.Fatalf("ValidateQtyBounds() max boundary error = %v", err)
	}
	if err := s.ValidateQtyBounds(99); !errors.Is(err, ErrPrecision) {
		t.Fatalf("ValidateQtyBounds() below min error = %v, want ErrPrecision", err)
	}
	if err := s.ValidateQtyBounds(1001); !errors.Is(err, ErrPrecision) {
		t.Fatalf("ValidateQtyBounds() above max error = %v, want ErrPrecision", err)
	}
}

func TestValidateNotionalBounds(t *testing.T) {
	s := testSymbol()
	s.MinNotional = 1000
	s.MaxNotional = 10000

	if err := s.ValidateNotionalBounds(big.NewInt(1000)); err != nil {
		t.Fatalf("ValidateNotionalBounds() min boundary error = %v", err)
	}
	if err := s.ValidateNotionalBounds(big.NewInt(10000)); err != nil {
		t.Fatalf("ValidateNotionalBounds() max boundary error = %v", err)
	}
	if err := s.ValidateNotionalBounds(big.NewInt(999)); !errors.Is(err, ErrPrecision) {
		t.Fatalf("ValidateNotionalBounds() below min error = %v, want ErrPrecision", err)
	}
	if err := s.ValidateNotionalBounds(big.NewInt(10001)); !errors.Is(err, ErrPrecision) {
		t.Fatalf("ValidateNotionalBounds() above max error = %v, want ErrPrecision", err)
	}
}
