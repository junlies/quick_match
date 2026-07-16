package settle

import (
	"errors"
	"fmt"
	"math/big"
	"strconv"

	"github.com/summer/quick_match/internal/messaging"
	symbolrules "github.com/summer/quick_match/internal/symbol"
)

var (
	ErrInvalidSettlement = errors.New("invalid settlement")
	ErrSymbolMismatch    = errors.New("symbol mismatch")
)

type MutationType string

const (
	MutationReleaseFrozen   MutationType = "RELEASE_FROZEN"
	MutationDebitAvailable  MutationType = "DEBIT_AVAILABLE"
	MutationCreditAvailable MutationType = "CREDIT_AVAILABLE"
)

type LiquidityRole string

const (
	LiquidityRoleTaker LiquidityRole = "TAKER"
	LiquidityRoleMaker LiquidityRole = "MAKER"
)

type FeeAssetMode string

const (
	FeeAssetQuote    FeeAssetMode = "QUOTE"
	FeeAssetBase     FeeAssetMode = "BASE"
	FeeAssetPlatform FeeAssetMode = "PLATFORM"
)

type BalanceMutation struct {
	OrderID int64
	Asset   string
	Type    MutationType
	Amount  string
}

type FeeSchedule struct {
	Symbol         string
	UserTier       string
	Role           LiquidityRole
	FeeAssetMode   FeeAssetMode
	FeeAsset       string
	RateBps        int64
	MinFee         string
	FeePrecision   string
	RebateBps      int64
	StartsAtMillis int64
	EndsAtMillis   int64
}

type FeeSchedules struct {
	Taker FeeSchedule
	Maker FeeSchedule
}

type FeeLine struct {
	DealID       int64
	OrderID      int64
	Symbol       string
	Role         LiquidityRole
	UserTier     string
	Asset        string
	Amount       string
	RebateAmount string
}

type Plan struct {
	DealID      int64
	Symbol      string
	QuoteAmount string
	Mutations   []BalanceMutation
	Fees        []FeeLine
}

func PlanSettlement(result messaging.MatchResult, rule symbolrules.Symbol) (Plan, error) {
	return PlanSettlementWithFees(result, rule, FeeSchedules{})
}

func PlanSettlementWithFees(result messaging.MatchResult, rule symbolrules.Symbol, schedules FeeSchedules) (Plan, error) {
	if result.Symbol != rule.Code {
		return Plan{}, fmt.Errorf("%w: result symbol %q, rule symbol %q", ErrSymbolMismatch, result.Symbol, rule.Code)
	}
	if err := rule.Validate(); err != nil {
		return Plan{}, fmt.Errorf("%w: %v", ErrInvalidSettlement, err)
	}
	if result.DealID <= 0 {
		return Plan{}, fmt.Errorf("%w: deal id must be positive", ErrInvalidSettlement)
	}
	if result.TakerOrderID <= 0 {
		return Plan{}, fmt.Errorf("%w: taker order id must be positive", ErrInvalidSettlement)
	}
	if result.MakerOrderID <= 0 {
		return Plan{}, fmt.Errorf("%w: maker order id must be positive", ErrInvalidSettlement)
	}
	if result.Price <= 0 {
		return Plan{}, fmt.Errorf("%w: price must be positive", ErrInvalidSettlement)
	}
	if result.Quantity <= 0 {
		return Plan{}, fmt.Errorf("%w: quantity must be positive", ErrInvalidSettlement)
	}

	quoteAmount, err := rule.Notional(result.Price, result.Quantity)
	if err != nil {
		return Plan{}, fmt.Errorf("%w: %v", ErrInvalidSettlement, err)
	}
	quoteAmountText := quoteAmount.String()
	quantityText := strconv.FormatInt(result.Quantity, 10)

	plan := Plan{
		DealID:      result.DealID,
		Symbol:      result.Symbol,
		QuoteAmount: quoteAmountText,
		Mutations: []BalanceMutation{
			{
				OrderID: result.TakerOrderID,
				Asset:   rule.QuoteAsset,
				Type:    MutationReleaseFrozen,
				Amount:  quoteAmountText,
			},
			{
				OrderID: result.TakerOrderID,
				Asset:   rule.QuoteAsset,
				Type:    MutationDebitAvailable,
				Amount:  quoteAmountText,
			},
			{
				OrderID: result.TakerOrderID,
				Asset:   rule.BaseAsset,
				Type:    MutationCreditAvailable,
				Amount:  quantityText,
			},
			{
				OrderID: result.MakerOrderID,
				Asset:   rule.QuoteAsset,
				Type:    MutationCreditAvailable,
				Amount:  quoteAmountText,
			},
		},
	}
	fees, err := feeLines(result, rule, quoteAmount, schedules)
	if err != nil {
		return Plan{}, err
	}
	plan.Fees = fees
	return plan, nil
}

func feeLines(result messaging.MatchResult, rule symbolrules.Symbol, quoteAmount *big.Int, schedules FeeSchedules) ([]FeeLine, error) {
	lines := make([]FeeLine, 0, 2)
	taker, ok, err := feeLine(result, rule, quoteAmount, result.TakerOrderID, LiquidityRoleTaker, schedules.Taker)
	if err != nil {
		return nil, err
	}
	if ok {
		lines = append(lines, taker)
	}
	maker, ok, err := feeLine(result, rule, quoteAmount, result.MakerOrderID, LiquidityRoleMaker, schedules.Maker)
	if err != nil {
		return nil, err
	}
	if ok {
		lines = append(lines, maker)
	}
	return lines, nil
}

func feeLine(result messaging.MatchResult, rule symbolrules.Symbol, quoteAmount *big.Int, orderID int64, role LiquidityRole, schedule FeeSchedule) (FeeLine, bool, error) {
	if schedule == (FeeSchedule{}) {
		return FeeLine{}, false, nil
	}
	if schedule.Symbol != "" && schedule.Symbol != result.Symbol {
		return FeeLine{}, false, fmt.Errorf("%w: fee schedule symbol %q, result symbol %q", ErrInvalidSettlement, schedule.Symbol, result.Symbol)
	}
	if schedule.Role != "" && schedule.Role != role {
		return FeeLine{}, false, fmt.Errorf("%w: fee schedule role %q, result role %q", ErrInvalidSettlement, schedule.Role, role)
	}
	if result.CreatedAtMillis > 0 {
		if schedule.StartsAtMillis > 0 && result.CreatedAtMillis < schedule.StartsAtMillis {
			return FeeLine{}, false, fmt.Errorf("%w: fee schedule is not active", ErrInvalidSettlement)
		}
		if schedule.EndsAtMillis > 0 && result.CreatedAtMillis >= schedule.EndsAtMillis {
			return FeeLine{}, false, fmt.Errorf("%w: fee schedule is expired", ErrInvalidSettlement)
		}
	}
	asset, baseAmount, err := feeAssetAndBaseAmount(rule, quoteAmount, result.Quantity, schedule)
	if err != nil {
		return FeeLine{}, false, err
	}
	feeAmount, err := calculateAmount(baseAmount, schedule.RateBps, schedule.MinFee, schedule.FeePrecision)
	if err != nil {
		return FeeLine{}, false, err
	}
	rebateAmount, err := calculateAmount(baseAmount, schedule.RebateBps, "", schedule.FeePrecision)
	if err != nil {
		return FeeLine{}, false, err
	}
	return FeeLine{
		DealID:       result.DealID,
		OrderID:      orderID,
		Symbol:       result.Symbol,
		Role:         role,
		UserTier:     schedule.UserTier,
		Asset:        asset,
		Amount:       feeAmount.String(),
		RebateAmount: rebateAmount.String(),
	}, true, nil
}

func feeAssetAndBaseAmount(rule symbolrules.Symbol, quoteAmount *big.Int, quantity int64, schedule FeeSchedule) (string, *big.Int, error) {
	switch schedule.FeeAssetMode {
	case "", FeeAssetQuote:
		asset := schedule.FeeAsset
		if asset == "" {
			asset = rule.QuoteAsset
		}
		return asset, new(big.Int).Set(quoteAmount), nil
	case FeeAssetBase:
		asset := schedule.FeeAsset
		if asset == "" {
			asset = rule.BaseAsset
		}
		return asset, big.NewInt(quantity), nil
	case FeeAssetPlatform:
		if schedule.FeeAsset == "" {
			return "", nil, fmt.Errorf("%w: platform fee asset is required", ErrInvalidSettlement)
		}
		return schedule.FeeAsset, new(big.Int).Set(quoteAmount), nil
	default:
		return "", nil, fmt.Errorf("%w: unsupported fee asset mode %s", ErrInvalidSettlement, schedule.FeeAssetMode)
	}
}

func calculateAmount(base *big.Int, rateBps int64, minFee string, precision string) (*big.Int, error) {
	if rateBps < 0 {
		return nil, fmt.Errorf("%w: fee rate must be non-negative", ErrInvalidSettlement)
	}
	amount := big.NewInt(0)
	if rateBps > 0 {
		amount = ceilDiv(new(big.Int).Mul(base, big.NewInt(rateBps)), big.NewInt(10000))
		if minFee != "" {
			min, ok := new(big.Int).SetString(minFee, 10)
			if !ok || min.Sign() < 0 {
				return nil, fmt.Errorf("%w: invalid min fee", ErrInvalidSettlement)
			}
			if amount.Cmp(min) < 0 {
				amount = min
			}
		}
	}
	if precision != "" {
		step, ok := new(big.Int).SetString(precision, 10)
		if !ok || step.Sign() <= 0 {
			return nil, fmt.Errorf("%w: invalid fee precision", ErrInvalidSettlement)
		}
		amount = roundUpToStep(amount, step)
	}
	return amount, nil
}

func ceilDiv(value *big.Int, divisor *big.Int) *big.Int {
	quotient, remainder := new(big.Int).QuoRem(value, divisor, new(big.Int))
	if remainder.Sign() > 0 {
		quotient.Add(quotient, big.NewInt(1))
	}
	return quotient
}

func roundUpToStep(value *big.Int, step *big.Int) *big.Int {
	if value.Sign() == 0 {
		return value
	}
	quotient, remainder := new(big.Int).QuoRem(value, step, new(big.Int))
	if remainder.Sign() > 0 {
		quotient.Add(quotient, big.NewInt(1))
	}
	return quotient.Mul(quotient, step)
}
