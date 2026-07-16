package order

import (
	"context"
	"errors"
	"fmt"
	"math/big"
)

var (
	ErrRiskRejected    = errors.New("risk rejected")
	ErrRiskUnavailable = errors.New("risk unavailable")
)

type AccountStatus string

const (
	AccountStatusNormal     AccountStatus = "NORMAL"
	AccountStatusFrozen     AccountStatus = "FROZEN"
	AccountStatusCancelOnly AccountStatus = "CANCEL_ONLY"
	AccountStatusDisabled   AccountStatus = "DISABLED"
)

const (
	RiskReasonAccountFrozen       = "ACCOUNT_FROZEN"
	RiskReasonAccountCancelOnly   = "ACCOUNT_CANCEL_ONLY"
	RiskReasonAccountDisabled     = "ACCOUNT_DISABLED"
	RiskReasonSymbolNotAllowed    = "SYMBOL_NOT_ALLOWED"
	RiskReasonUserRateLimit       = "USER_RATE_LIMIT"
	RiskReasonOrderNotionalLimit  = "ORDER_NOTIONAL_LIMIT"
	RiskReasonDailyNotionalLimit  = "DAILY_NOTIONAL_LIMIT"
	RiskReasonExcessiveCancels    = "EXCESSIVE_CANCELS"
	RiskReasonExcessiveAmends     = "EXCESSIVE_AMENDS"
	RiskReasonPriceDeviationLimit = "PRICE_DEVIATION_LIMIT"
)

type RiskDecision struct {
	Allow  bool
	Reason string
}

type RiskRequest struct {
	Order NormalizedOrder
}

type RiskProfile struct {
	AccountStatus       AccountStatus
	SymbolAllowed       bool
	OrdersInWindow      int64
	MaxOrdersInWindow   int64
	MaxOrderNotional    string
	DailyNotional       string
	MaxDailyNotional    string
	CancelsInWindow     int64
	MaxCancelsInWindow  int64
	AmendsInWindow      int64
	MaxAmendsInWindow   int64
	ReferencePrice      int64
	MaxPriceDeviationBP int64
}

type RiskProvider interface {
	RiskProfile(context.Context, RiskRequest) (RiskProfile, error)
}

type RiskChecker interface {
	CheckOrder(context.Context, NormalizedOrder) (RiskDecision, error)
}

type RiskAuditEvent struct {
	OrderID         int64
	UserID          int64
	AccountGroupID  int64
	Symbol          string
	Reason          string
	CreatedAtMillis int64
}

type RiskAuditor interface {
	RecordRiskDecision(context.Context, RiskAuditEvent) error
}

type RiskRejectedError struct {
	Reason string
}

func (e RiskRejectedError) Error() string {
	if e.Reason == "" {
		return ErrRiskRejected.Error()
	}
	return fmt.Sprintf("%s: %s", ErrRiskRejected, e.Reason)
}

func (e RiskRejectedError) Unwrap() error {
	return ErrRiskRejected
}

type ProviderRiskChecker struct {
	provider RiskProvider
}

func NewProviderRiskChecker(provider RiskProvider) *ProviderRiskChecker {
	return &ProviderRiskChecker{provider: provider}
}

func (c *ProviderRiskChecker) CheckOrder(ctx context.Context, normalized NormalizedOrder) (RiskDecision, error) {
	if c.provider == nil {
		return RiskDecision{}, fmt.Errorf("%w: provider is nil", ErrRiskUnavailable)
	}
	profile, err := c.provider.RiskProfile(ctx, RiskRequest{Order: normalized})
	if err != nil {
		return RiskDecision{}, fmt.Errorf("%w: %w", ErrRiskUnavailable, err)
	}

	switch profile.AccountStatus {
	case "", AccountStatusNormal:
	case AccountStatusFrozen:
		return reject(RiskReasonAccountFrozen), nil
	case AccountStatusCancelOnly:
		return reject(RiskReasonAccountCancelOnly), nil
	case AccountStatusDisabled:
		return reject(RiskReasonAccountDisabled), nil
	default:
		return RiskDecision{}, fmt.Errorf("%w: unsupported account status %q", ErrRiskUnavailable, profile.AccountStatus)
	}
	if !profile.SymbolAllowed {
		return reject(RiskReasonSymbolNotAllowed), nil
	}
	if profile.MaxOrdersInWindow > 0 && profile.OrdersInWindow >= profile.MaxOrdersInWindow {
		return reject(RiskReasonUserRateLimit), nil
	}
	notional, err := parseOptionalPositiveInt(normalized.NotionalAmount)
	if err != nil {
		return RiskDecision{}, err
	}
	if exceedsConfiguredLimit(notional, profile.MaxOrderNotional) {
		return reject(RiskReasonOrderNotionalLimit), nil
	}
	if profile.MaxDailyNotional != "" {
		daily, err := parseOptionalNonNegativeInt(profile.DailyNotional)
		if err != nil {
			return RiskDecision{}, err
		}
		total := new(big.Int).Add(daily, notional)
		if exceedsConfiguredLimit(total, profile.MaxDailyNotional) {
			return reject(RiskReasonDailyNotionalLimit), nil
		}
	}
	if profile.MaxCancelsInWindow > 0 && profile.CancelsInWindow >= profile.MaxCancelsInWindow {
		return reject(RiskReasonExcessiveCancels), nil
	}
	if profile.MaxAmendsInWindow > 0 && profile.AmendsInWindow >= profile.MaxAmendsInWindow {
		return reject(RiskReasonExcessiveAmends), nil
	}
	if exceedsPriceDeviation(normalized.Price, profile.ReferencePrice, profile.MaxPriceDeviationBP) {
		return reject(RiskReasonPriceDeviationLimit), nil
	}

	return RiskDecision{Allow: true}, nil
}

func reject(reason string) RiskDecision {
	return RiskDecision{Allow: false, Reason: reason}
}

func parseOptionalPositiveInt(value string) (*big.Int, error) {
	amount, err := parseOptionalNonNegativeInt(value)
	if err != nil {
		return nil, err
	}
	if amount.Sign() <= 0 {
		return nil, fmt.Errorf("%w: notional must be positive", ErrRiskUnavailable)
	}
	return amount, nil
}

func parseOptionalNonNegativeInt(value string) (*big.Int, error) {
	if value == "" {
		return big.NewInt(0), nil
	}
	amount, ok := new(big.Int).SetString(value, 10)
	if !ok || amount.Sign() < 0 {
		return nil, fmt.Errorf("%w: invalid risk amount %q", ErrRiskUnavailable, value)
	}
	return amount, nil
}

func exceedsConfiguredLimit(value *big.Int, limit string) bool {
	if limit == "" {
		return false
	}
	parsed, ok := new(big.Int).SetString(limit, 10)
	if !ok || parsed.Sign() <= 0 {
		return false
	}
	return value.Cmp(parsed) > 0
}

func exceedsPriceDeviation(price int64, reference int64, maxDeviationBP int64) bool {
	if price <= 0 || reference <= 0 || maxDeviationBP <= 0 {
		return false
	}
	diff := new(big.Int).Sub(big.NewInt(price), big.NewInt(reference))
	if diff.Sign() < 0 {
		diff.Neg(diff)
	}
	diff.Mul(diff, big.NewInt(10000))
	limit := new(big.Int).Mul(big.NewInt(reference), big.NewInt(maxDeviationBP))
	return diff.Cmp(limit) > 0
}
