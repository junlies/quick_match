package settleservice

import (
	"context"
	"errors"
	"fmt"

	"github.com/summer/quick_match/internal/messaging"
	"github.com/summer/quick_match/internal/settle"
	symbolrules "github.com/summer/quick_match/internal/symbol"
)

var (
	ErrInvalidProcessor = errors.New("invalid settle processor")
	ErrSymbolMismatch   = errors.New("symbol mismatch")
)

type Processor struct {
	symbol      string
	rule        symbolrules.Symbol
	feeProvider FeeScheduleProvider
}

type SymbolProvider interface {
	GetSymbol(context.Context, string) (symbolrules.Symbol, error)
}

type FeeScheduleRequest struct {
	Symbol          string
	OrderID         int64
	Role            settle.LiquidityRole
	CreatedAtMillis int64
}

type FeeScheduleProvider interface {
	FeeSchedule(context.Context, FeeScheduleRequest) (settle.FeeSchedule, error)
}

type ProcessorOption func(*Processor)

func WithFeeScheduleProvider(provider FeeScheduleProvider) ProcessorOption {
	return func(processor *Processor) {
		processor.feeProvider = provider
	}
}

func NewProcessorFromProvider(ctx context.Context, symbol string, provider SymbolProvider) (*Processor, error) {
	if provider == nil {
		return nil, fmt.Errorf("%w: symbol provider is nil", ErrInvalidProcessor)
	}

	rule, err := provider.GetSymbol(ctx, symbol)
	if err != nil {
		return nil, err
	}

	return NewProcessor(symbol, rule)
}

func NewProcessor(symbol string, rule symbolrules.Symbol, opts ...ProcessorOption) (*Processor, error) {
	if symbol == "" {
		return nil, fmt.Errorf("%w: symbol is required", ErrInvalidProcessor)
	}
	if symbol != rule.Code {
		return nil, fmt.Errorf("%w: processor symbol %q, rule symbol %q", ErrSymbolMismatch, symbol, rule.Code)
	}
	if err := rule.Validate(); err != nil {
		return nil, err
	}

	processor := &Processor{symbol: symbol, rule: rule}
	for _, opt := range opts {
		opt(processor)
	}
	return processor, nil
}

func (p *Processor) ProcessMatchResult(ctx context.Context, result messaging.MatchResult) (settle.Plan, error) {
	if result.Symbol != p.symbol {
		return settle.Plan{}, fmt.Errorf("%w: got %q want %q", ErrSymbolMismatch, result.Symbol, p.symbol)
	}

	if p.feeProvider == nil {
		return settle.PlanSettlement(result, p.rule)
	}
	taker, err := p.feeProvider.FeeSchedule(ctx, FeeScheduleRequest{
		Symbol:          result.Symbol,
		OrderID:         result.TakerOrderID,
		Role:            settle.LiquidityRoleTaker,
		CreatedAtMillis: result.CreatedAtMillis,
	})
	if err != nil {
		return settle.Plan{}, err
	}
	maker, err := p.feeProvider.FeeSchedule(ctx, FeeScheduleRequest{
		Symbol:          result.Symbol,
		OrderID:         result.MakerOrderID,
		Role:            settle.LiquidityRoleMaker,
		CreatedAtMillis: result.CreatedAtMillis,
	})
	if err != nil {
		return settle.Plan{}, err
	}
	return settle.PlanSettlementWithFees(result, p.rule, settle.FeeSchedules{Taker: taker, Maker: maker})
}
