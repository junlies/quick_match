package order

import (
	"context"
	"errors"
	"fmt"

	symbolrules "github.com/summer/quick_match/internal/symbol"
)

var (
	ErrInvalidOrder      = errors.New("invalid order")
	ErrSymbolUnavailable = errors.New("symbol unavailable")
	ErrSymbolProvider    = errors.New("symbol provider error")
	ErrIDGenerator       = errors.New("id generator error")
)

type Side string

const (
	SideBuy  Side = "BUY"
	SideSell Side = "SELL"
)

type TimeInForce string

const (
	TimeInForceGTC TimeInForce = "GTC"
	TimeInForceIOC TimeInForce = "IOC"
	TimeInForceFOK TimeInForce = "FOK"
	TimeInForceGTD TimeInForce = "GTD"
)

type SelfTradePrevention string

const (
	SelfTradePreventionCancelTaker SelfTradePrevention = "CANCEL_TAKER"
	SelfTradePreventionCancelMaker SelfTradePrevention = "CANCEL_MAKER"
	SelfTradePreventionCancelBoth  SelfTradePrevention = "CANCEL_BOTH"
)

type SubmitRequest struct {
	UserID              int64
	AccountGroupID      int64
	ClientRequestID     string
	OrderID             int64
	Symbol              string
	Side                Side
	TimeInForce         TimeInForce
	PostOnly            bool
	SelfTradePrevention SelfTradePrevention
	Price               string
	Quantity            string
	ExpiresAtMillis     int64
}

type NormalizedOrder struct {
	ID                  int64
	UserID              int64
	AccountGroupID      int64
	ClientRequestID     string
	Symbol              string
	BaseAsset           string
	QuoteAsset          string
	Side                Side
	TimeInForce         TimeInForce
	PostOnly            bool
	SelfTradePrevention SelfTradePrevention
	Price               int64
	Quantity            int64
	FreezeAsset         string
	FreezeAmount        string
	NotionalAmount      string
	RemainingQty        int64
	ExpiresAtMillis     int64
}

type CancelRequest struct {
	UserID          int64
	AccountGroupID  int64
	ClientRequestID string
	OrderID         int64
	Symbol          string
}

type NormalizedCancel struct {
	UserID          int64
	AccountGroupID  int64
	ClientRequestID string
	OrderID         int64
	Symbol          string
}

type AmendRequest struct {
	UserID          int64
	AccountGroupID  int64
	ClientRequestID string
	OrderID         int64
	Symbol          string
	Price           string
	Quantity        string
}

type NormalizedAmend struct {
	UserID          int64
	AccountGroupID  int64
	ClientRequestID string
	OrderID         int64
	Symbol          string
	Price           int64
	Quantity        int64
}

type SymbolProvider interface {
	GetSymbol(ctx context.Context, code string) (symbolrules.Symbol, error)
}

type IDGenerator interface {
	NextID() (int64, error)
}

type ValidatorOption func(*Validator)

type Validator struct {
	provider    SymbolProvider
	idGenerator IDGenerator
}

func NewValidator(provider SymbolProvider, opts ...ValidatorOption) *Validator {
	validator := &Validator{provider: provider}
	for _, opt := range opts {
		opt(validator)
	}
	return validator
}

func WithIDGenerator(generator IDGenerator) ValidatorOption {
	return func(validator *Validator) {
		validator.idGenerator = generator
	}
}

func (v *Validator) NormalizeLimitOrder(ctx context.Context, req SubmitRequest) (NormalizedOrder, error) {
	orderID, err := v.resolveOrderID(req.OrderID)
	if err != nil {
		return NormalizedOrder{}, err
	}
	if err := validateRequest(req); err != nil {
		return NormalizedOrder{}, err
	}
	rule, err := v.loadTradingSymbol(ctx, req.Symbol)
	if err != nil {
		return NormalizedOrder{}, err
	}

	price, err := rule.ParsePrice(req.Price)
	if err != nil {
		return NormalizedOrder{}, err
	}
	if err := rule.ValidatePriceTick(price); err != nil {
		return NormalizedOrder{}, err
	}
	if err := rule.ValidatePriceBand(price); err != nil {
		return NormalizedOrder{}, err
	}

	quantity, err := rule.ParseQty(req.Quantity)
	if err != nil {
		return NormalizedOrder{}, err
	}
	if err := rule.ValidateQtyLot(quantity); err != nil {
		return NormalizedOrder{}, err
	}
	if err := rule.ValidateQtyBounds(quantity); err != nil {
		return NormalizedOrder{}, err
	}

	notional, err := rule.Notional(price, quantity)
	if err != nil {
		return NormalizedOrder{}, err
	}
	if err := rule.ValidateNotionalBounds(notional); err != nil {
		return NormalizedOrder{}, err
	}

	return NormalizedOrder{
		ID:                  orderID,
		UserID:              req.UserID,
		AccountGroupID:      req.AccountGroupID,
		ClientRequestID:     req.ClientRequestID,
		Symbol:              req.Symbol,
		BaseAsset:           rule.BaseAsset,
		QuoteAsset:          rule.QuoteAsset,
		Side:                req.Side,
		TimeInForce:         normalizedTimeInForce(req.TimeInForce),
		PostOnly:            req.PostOnly,
		SelfTradePrevention: normalizedSelfTradePrevention(req.SelfTradePrevention),
		Price:               price,
		Quantity:            quantity,
		FreezeAsset:         freezeAsset(req.Side, rule),
		FreezeAmount:        freezeAmount(req.Side, quantity, notional),
		NotionalAmount:      notional.String(),
		RemainingQty:        quantity,
		ExpiresAtMillis:     req.ExpiresAtMillis,
	}, nil
}

func freezeAsset(side Side, rule symbolrules.Symbol) string {
	if side == SideBuy {
		return rule.QuoteAsset
	}
	return rule.BaseAsset
}

func freezeAmount(side Side, quantity int64, notional fmt.Stringer) string {
	if side == SideBuy {
		return notional.String()
	}
	return fmt.Sprintf("%d", quantity)
}

func (v *Validator) NormalizeCancel(ctx context.Context, req CancelRequest) (NormalizedCancel, error) {
	if err := validateOrderCommand(req.UserID, req.AccountGroupID, req.OrderID, req.Symbol); err != nil {
		return NormalizedCancel{}, err
	}
	if _, err := v.loadTradingSymbol(ctx, req.Symbol); err != nil {
		return NormalizedCancel{}, err
	}

	return NormalizedCancel{
		UserID:          req.UserID,
		AccountGroupID:  req.AccountGroupID,
		ClientRequestID: req.ClientRequestID,
		OrderID:         req.OrderID,
		Symbol:          req.Symbol,
	}, nil
}

func (v *Validator) NormalizeAmend(ctx context.Context, req AmendRequest) (NormalizedAmend, error) {
	if err := validateOrderCommand(req.UserID, req.AccountGroupID, req.OrderID, req.Symbol); err != nil {
		return NormalizedAmend{}, err
	}
	if req.Price == "" {
		return NormalizedAmend{}, fmt.Errorf("%w: price is required", ErrInvalidOrder)
	}
	if req.Quantity == "" {
		return NormalizedAmend{}, fmt.Errorf("%w: quantity is required", ErrInvalidOrder)
	}

	rule, err := v.loadTradingSymbol(ctx, req.Symbol)
	if err != nil {
		return NormalizedAmend{}, err
	}
	price, err := rule.ParsePrice(req.Price)
	if err != nil {
		return NormalizedAmend{}, err
	}
	if err := rule.ValidatePriceTick(price); err != nil {
		return NormalizedAmend{}, err
	}
	if err := rule.ValidatePriceBand(price); err != nil {
		return NormalizedAmend{}, err
	}
	quantity, err := rule.ParseQty(req.Quantity)
	if err != nil {
		return NormalizedAmend{}, err
	}
	if err := rule.ValidateQtyLot(quantity); err != nil {
		return NormalizedAmend{}, err
	}
	if err := rule.ValidateQtyBounds(quantity); err != nil {
		return NormalizedAmend{}, err
	}
	notional, err := rule.Notional(price, quantity)
	if err != nil {
		return NormalizedAmend{}, err
	}
	if err := rule.ValidateNotionalBounds(notional); err != nil {
		return NormalizedAmend{}, err
	}

	return NormalizedAmend{
		UserID:          req.UserID,
		AccountGroupID:  req.AccountGroupID,
		ClientRequestID: req.ClientRequestID,
		OrderID:         req.OrderID,
		Symbol:          req.Symbol,
		Price:           price,
		Quantity:        quantity,
	}, nil
}

func validateRequest(req SubmitRequest) error {
	if req.UserID <= 0 {
		return fmt.Errorf("%w: user id must be positive", ErrInvalidOrder)
	}
	if req.AccountGroupID < 0 {
		return fmt.Errorf("%w: account group id must not be negative", ErrInvalidOrder)
	}
	if req.Symbol == "" {
		return fmt.Errorf("%w: symbol is required", ErrInvalidOrder)
	}
	if req.Side != SideBuy && req.Side != SideSell {
		return fmt.Errorf("%w: side must be BUY or SELL", ErrInvalidOrder)
	}
	timeInForce := normalizedTimeInForce(req.TimeInForce)
	if timeInForce != TimeInForceGTC &&
		timeInForce != TimeInForceIOC &&
		timeInForce != TimeInForceFOK &&
		timeInForce != TimeInForceGTD {
		return fmt.Errorf("%w: time in force must be GTC, IOC, FOK, or GTD", ErrInvalidOrder)
	}
	if timeInForce == TimeInForceGTD && req.ExpiresAtMillis <= 0 {
		return fmt.Errorf("%w: GTD expiration is required", ErrInvalidOrder)
	}
	stp := normalizedSelfTradePrevention(req.SelfTradePrevention)
	if stp != SelfTradePreventionCancelTaker &&
		stp != SelfTradePreventionCancelMaker &&
		stp != SelfTradePreventionCancelBoth {
		return fmt.Errorf("%w: self trade prevention must be CANCEL_TAKER, CANCEL_MAKER, or CANCEL_BOTH", ErrInvalidOrder)
	}
	if req.Price == "" {
		return fmt.Errorf("%w: price is required", ErrInvalidOrder)
	}
	if req.Quantity == "" {
		return fmt.Errorf("%w: quantity is required", ErrInvalidOrder)
	}

	return nil
}

func validateOrderCommand(userID int64, accountGroupID int64, orderID int64, symbol string) error {
	if userID <= 0 {
		return fmt.Errorf("%w: user id must be positive", ErrInvalidOrder)
	}
	if accountGroupID < 0 {
		return fmt.Errorf("%w: account group id must not be negative", ErrInvalidOrder)
	}
	if orderID <= 0 {
		return fmt.Errorf("%w: order id must be positive", ErrInvalidOrder)
	}
	if symbol == "" {
		return fmt.Errorf("%w: symbol is required", ErrInvalidOrder)
	}

	return nil
}

func (v *Validator) loadTradingSymbol(ctx context.Context, code string) (symbolrules.Symbol, error) {
	if v.provider == nil {
		return symbolrules.Symbol{}, fmt.Errorf("%w: provider is nil", ErrSymbolProvider)
	}

	rule, err := v.provider.GetSymbol(ctx, code)
	if err != nil {
		if errors.Is(err, ErrSymbolUnavailable) {
			return symbolrules.Symbol{}, err
		}
		return symbolrules.Symbol{}, fmt.Errorf("%w: %w", ErrSymbolProvider, err)
	}
	if err := rule.Validate(); err != nil {
		return symbolrules.Symbol{}, err
	}
	if rule.Status != symbolrules.StatusTrading {
		return symbolrules.Symbol{}, fmt.Errorf("%w: status %s", ErrSymbolUnavailable, rule.Status)
	}

	return rule, nil
}

func normalizedTimeInForce(timeInForce TimeInForce) TimeInForce {
	if timeInForce == "" {
		return TimeInForceGTC
	}

	return timeInForce
}

func normalizedSelfTradePrevention(stp SelfTradePrevention) SelfTradePrevention {
	if stp == "" {
		return SelfTradePreventionCancelTaker
	}

	return stp
}

func (v *Validator) resolveOrderID(orderID int64) (int64, error) {
	if orderID > 0 {
		return orderID, nil
	}
	if orderID < 0 {
		return 0, fmt.Errorf("%w: order id must be positive", ErrInvalidOrder)
	}
	if v.idGenerator == nil {
		return 0, fmt.Errorf("%w: order id is required when id generator is nil", ErrInvalidOrder)
	}

	generated, err := v.idGenerator.NextID()
	if err != nil {
		return 0, fmt.Errorf("%w: %w", ErrIDGenerator, err)
	}
	if generated <= 0 {
		return 0, fmt.Errorf("%w: generated order id must be positive", ErrIDGenerator)
	}

	return generated, nil
}
