package symbol

import (
	"errors"
	"fmt"
	"math"
	"math/big"
	"strconv"
	"strings"
)

var (
	ErrInvalidSymbol  = errors.New("invalid symbol")
	ErrInvalidDecimal = errors.New("invalid decimal")
	ErrPrecision      = errors.New("precision violation")
)

type Status string

const (
	StatusTrading      Status = "TRADING"
	StatusPaused       Status = "PAUSED"
	StatusHalted       Status = "HALTED"
	StatusAuctionOpen  Status = "AUCTION_OPEN"
	StatusAuctionClose Status = "AUCTION_CLOSE"
	StatusClosed       Status = "CLOSED"
	StatusDelisted     Status = "DELISTED"
)

type Symbol struct {
	Code           string
	BaseAsset      string
	QuoteAsset     string
	PriceScale     int32
	QtyScale       int32
	TickSize       int64
	LotSize        int64
	PriceLimitLow  int64
	PriceLimitHigh int64
	MinNotional    int64
	MaxNotional    int64
	MinOrderQty    int64
	MaxOrderQty    int64
	Status         Status
}

func (s Symbol) Validate() error {
	if s.Code == "" {
		return fmt.Errorf("%w: code is required", ErrInvalidSymbol)
	}
	if s.BaseAsset == "" {
		return fmt.Errorf("%w: base asset is required", ErrInvalidSymbol)
	}
	if s.QuoteAsset == "" {
		return fmt.Errorf("%w: quote asset is required", ErrInvalidSymbol)
	}
	if s.PriceScale < 0 {
		return fmt.Errorf("%w: price scale must be non-negative", ErrInvalidSymbol)
	}
	if s.QtyScale < 0 {
		return fmt.Errorf("%w: qty scale must be non-negative", ErrInvalidSymbol)
	}
	if s.TickSize <= 0 {
		return fmt.Errorf("%w: tick size must be positive", ErrInvalidSymbol)
	}
	if s.LotSize <= 0 {
		return fmt.Errorf("%w: lot size must be positive", ErrInvalidSymbol)
	}
	if s.PriceLimitLow < 0 {
		return fmt.Errorf("%w: price limit low must be non-negative", ErrInvalidSymbol)
	}
	if s.PriceLimitHigh < 0 {
		return fmt.Errorf("%w: price limit high must be non-negative", ErrInvalidSymbol)
	}
	if s.PriceLimitLow > 0 && s.PriceLimitHigh > 0 && s.PriceLimitHigh < s.PriceLimitLow {
		return fmt.Errorf("%w: price limit high must be greater than or equal to price limit low", ErrInvalidSymbol)
	}
	if s.MinNotional < 0 {
		return fmt.Errorf("%w: min notional must be non-negative", ErrInvalidSymbol)
	}
	if s.MaxNotional < 0 {
		return fmt.Errorf("%w: max notional must be non-negative", ErrInvalidSymbol)
	}
	if s.MinNotional > 0 && s.MaxNotional > 0 && s.MaxNotional < s.MinNotional {
		return fmt.Errorf("%w: max notional must be greater than or equal to min notional", ErrInvalidSymbol)
	}
	if s.MinOrderQty < 0 {
		return fmt.Errorf("%w: min order quantity must be non-negative", ErrInvalidSymbol)
	}
	if s.MaxOrderQty < 0 {
		return fmt.Errorf("%w: max order quantity must be non-negative", ErrInvalidSymbol)
	}
	if s.MinOrderQty > 0 && s.MaxOrderQty > 0 && s.MaxOrderQty < s.MinOrderQty {
		return fmt.Errorf("%w: max order quantity must be greater than or equal to min order quantity", ErrInvalidSymbol)
	}
	if !s.Status.valid() {
		return fmt.Errorf("%w: unsupported status %q", ErrInvalidSymbol, s.Status)
	}

	return nil
}

func (s Symbol) ParsePrice(value string) (int64, error) {
	return parseDecimal(value, s.PriceScale)
}

func (s Symbol) ParseQty(value string) (int64, error) {
	return parseDecimal(value, s.QtyScale)
}

func (s Symbol) FormatPrice(value int64) (string, error) {
	return formatDecimal(value, s.PriceScale)
}

func (s Symbol) FormatQty(value int64) (string, error) {
	return formatDecimal(value, s.QtyScale)
}

func (s Symbol) ValidatePriceTick(value int64) error {
	return validateStep(value, s.TickSize, "price")
}

func (s Symbol) ValidatePriceBand(value int64) error {
	if value < 0 {
		return fmt.Errorf("%w: price must be non-negative", ErrPrecision)
	}
	if s.PriceLimitLow > 0 && value < s.PriceLimitLow {
		return fmt.Errorf("%w: price below limit low", ErrPrecision)
	}
	if s.PriceLimitHigh > 0 && value > s.PriceLimitHigh {
		return fmt.Errorf("%w: price above limit high", ErrPrecision)
	}

	return nil
}

func (s Symbol) ValidateQtyLot(value int64) error {
	return validateStep(value, s.LotSize, "quantity")
}

func (s Symbol) ValidateQtyBounds(value int64) error {
	if value < 0 {
		return fmt.Errorf("%w: quantity must be non-negative", ErrPrecision)
	}
	if s.MinOrderQty > 0 && value < s.MinOrderQty {
		return fmt.Errorf("%w: quantity below min order quantity", ErrPrecision)
	}
	if s.MaxOrderQty > 0 && value > s.MaxOrderQty {
		return fmt.Errorf("%w: quantity above max order quantity", ErrPrecision)
	}

	return nil
}

func (s Symbol) Notional(priceInt, qtyInt int64) (*big.Int, error) {
	if priceInt < 0 {
		return nil, fmt.Errorf("%w: price must be non-negative", ErrInvalidDecimal)
	}
	if qtyInt < 0 {
		return nil, fmt.Errorf("%w: quantity must be non-negative", ErrInvalidDecimal)
	}

	return new(big.Int).Mul(big.NewInt(priceInt), big.NewInt(qtyInt)), nil
}

func (s Symbol) ValidateNotionalBounds(notional *big.Int) error {
	if notional == nil {
		return fmt.Errorf("%w: notional is required", ErrInvalidDecimal)
	}
	if notional.Sign() < 0 {
		return fmt.Errorf("%w: notional must be non-negative", ErrPrecision)
	}
	if s.MinNotional > 0 && notional.Cmp(big.NewInt(s.MinNotional)) < 0 {
		return fmt.Errorf("%w: notional below min notional", ErrPrecision)
	}
	if s.MaxNotional > 0 && notional.Cmp(big.NewInt(s.MaxNotional)) > 0 {
		return fmt.Errorf("%w: notional above max notional", ErrPrecision)
	}

	return nil
}

func (s Status) valid() bool {
	switch s {
	case StatusTrading, StatusPaused, StatusHalted, StatusAuctionOpen, StatusAuctionClose, StatusClosed, StatusDelisted:
		return true
	default:
		return false
	}
}

func parseDecimal(value string, scale int32) (int64, error) {
	if scale < 0 {
		return 0, fmt.Errorf("%w: scale must be non-negative", ErrInvalidSymbol)
	}
	if value == "" {
		return 0, fmt.Errorf("%w: value is required", ErrInvalidDecimal)
	}
	if strings.TrimSpace(value) != value {
		return 0, fmt.Errorf("%w: whitespace is not allowed", ErrInvalidDecimal)
	}
	if strings.HasPrefix(value, "+") || strings.HasPrefix(value, "-") {
		return 0, fmt.Errorf("%w: sign is not allowed", ErrInvalidDecimal)
	}

	parts := strings.Split(value, ".")
	if len(parts) > 2 {
		return 0, fmt.Errorf("%w: too many decimal points", ErrInvalidDecimal)
	}
	if parts[0] == "" {
		return 0, fmt.Errorf("%w: integer digits are required", ErrInvalidDecimal)
	}
	if !allDigits(parts[0]) {
		return 0, fmt.Errorf("%w: invalid integer digits", ErrInvalidDecimal)
	}

	frac := ""
	if len(parts) == 2 {
		frac = parts[1]
		if frac == "" {
			return 0, fmt.Errorf("%w: fractional digits are required", ErrInvalidDecimal)
		}
		if !allDigits(frac) {
			return 0, fmt.Errorf("%w: invalid fractional digits", ErrInvalidDecimal)
		}
	}

	if len(frac) > int(scale) {
		return 0, fmt.Errorf("%w: fractional precision exceeds scale", ErrInvalidDecimal)
	}

	digits := parts[0] + frac + strings.Repeat("0", int(scale)-len(frac))
	parsed, err := strconv.ParseInt(digits, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("%w: %v", ErrInvalidDecimal, err)
	}

	return parsed, nil
}

func formatDecimal(value int64, scale int32) (string, error) {
	if scale < 0 {
		return "", fmt.Errorf("%w: scale must be non-negative", ErrInvalidSymbol)
	}
	if value < 0 {
		return "", fmt.Errorf("%w: value must be non-negative", ErrInvalidDecimal)
	}
	if scale == 0 {
		return strconv.FormatInt(value, 10), nil
	}
	if scale > 18 {
		return "", fmt.Errorf("%w: scale exceeds int64 formatter limit", ErrInvalidSymbol)
	}

	base := pow10(scale)
	integer := value / base
	fraction := value % base
	return strconv.FormatInt(integer, 10) + "." + leftPadInt64(fraction, int(scale)), nil
}

func validateStep(value, step int64, name string) error {
	if value < 0 {
		return fmt.Errorf("%w: %s must be non-negative", ErrPrecision, name)
	}
	if step <= 0 {
		return fmt.Errorf("%w: %s step must be positive", ErrInvalidSymbol, name)
	}
	if value%step != 0 {
		return fmt.Errorf("%w: %s must be divisible by step", ErrPrecision, name)
	}

	return nil
}

func allDigits(value string) bool {
	for _, r := range value {
		if r < '0' || r > '9' {
			return false
		}
	}

	return true
}

func leftPadInt64(value int64, width int) string {
	text := strconv.FormatInt(value, 10)
	if len(text) >= width {
		return text
	}

	return strings.Repeat("0", width-len(text)) + text
}

func pow10(scale int32) int64 {
	result := int64(1)
	for i := int32(0); i < scale; i++ {
		if result > math.MaxInt64/10 {
			return math.MaxInt64
		}
		result *= 10
	}

	return result
}
