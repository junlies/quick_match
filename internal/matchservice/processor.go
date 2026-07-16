package matchservice

import (
	"context"
	"errors"
	"fmt"
	"math/big"
	"sync"

	"github.com/summer/quick_match/internal/matchcore"
	"github.com/summer/quick_match/internal/messaging"
)

var (
	ErrInvalidProcessor = errors.New("invalid match processor")
	ErrSymbolMismatch   = errors.New("symbol mismatch")
	ErrInvalidOrder     = errors.New("invalid order event")
	ErrDealIDGenerator  = errors.New("deal id generator error")
)

type DealIDGenerator interface {
	NextID() (int64, error)
}

type Processor struct {
	symbol            string
	engine            *matchcore.Engine
	dealIDGenerator   DealIDGenerator
	processedCommands map[string]ProcessOutput
	mu                sync.Mutex
}

type ProcessOutput struct {
	Sequence     int64
	OrderID      int64
	Status       string
	RemainingQty int64
	Results      []messaging.MatchResult
	STPResults   []matchcore.SelfTradePreventionResult
	OrderEvents  []messaging.OrderStateEvent
}

func NewProcessor(symbol string, engine *matchcore.Engine, dealIDGenerator DealIDGenerator) (*Processor, error) {
	if symbol == "" {
		return nil, fmt.Errorf("%w: symbol is required", ErrInvalidProcessor)
	}
	if engine == nil {
		return nil, fmt.Errorf("%w: engine is nil", ErrInvalidProcessor)
	}
	if dealIDGenerator == nil {
		return nil, fmt.Errorf("%w: deal id generator is nil", ErrInvalidProcessor)
	}

	return &Processor{
		symbol:            symbol,
		engine:            engine,
		dealIDGenerator:   dealIDGenerator,
		processedCommands: make(map[string]ProcessOutput),
	}, nil
}

func (p *Processor) ProcessOrder(_ context.Context, event messaging.OrderSubmitted) (ProcessOutput, error) {
	if event.Symbol != p.symbol {
		return ProcessOutput{}, fmt.Errorf("%w: got %q want %q", ErrSymbolMismatch, event.Symbol, p.symbol)
	}
	if event.EventType != messaging.EventOrderSubmitted {
		return ProcessOutput{}, fmt.Errorf("%w: event type must be %s", ErrInvalidOrder, messaging.EventOrderSubmitted)
	}

	side, err := toMatchSide(event.Side)
	if err != nil {
		return ProcessOutput{}, err
	}

	p.mu.Lock()
	defer p.mu.Unlock()

	result, err := p.engine.Process(matchcore.Order{
		ID:                  event.OrderID,
		UserID:              event.UserID,
		AccountGroupID:      event.AccountGroupID,
		Symbol:              event.Symbol,
		Side:                side,
		TimeInForce:         matchcore.TimeInForce(event.TimeInForce),
		PostOnly:            event.PostOnly,
		SelfTradePrevention: matchcore.SelfTradePrevention(event.SelfTradePrevention),
		Price:               event.Price,
		Quantity:            event.Quantity,
		ExpiresAtMillis:     event.ExpiresAtMillis,
	})
	if err != nil {
		return ProcessOutput{}, err
	}

	matchResults := make([]messaging.MatchResult, 0, len(result.Deals))
	for _, deal := range result.Deals {
		dealID, err := p.dealIDGenerator.NextID()
		if err != nil {
			return ProcessOutput{}, fmt.Errorf("%w: %w", ErrDealIDGenerator, err)
		}
		if dealID <= 0 {
			return ProcessOutput{}, fmt.Errorf("%w: generated deal id must be positive", ErrDealIDGenerator)
		}

		matchResults = append(matchResults, messaging.MatchResult{
			SchemaVersion:      messaging.CurrentSchemaVersion,
			EventID:            fmt.Sprintf("deal:%d", dealID),
			EventType:          messaging.EventMatchResult,
			Sequence:           deal.Sequence,
			DealID:             dealID,
			Symbol:             deal.Symbol,
			TakerOrderID:       deal.TakerOrderID,
			MakerOrderID:       deal.MakerOrderID,
			TakerLiquidityRole: "TAKER",
			MakerLiquidityRole: "MAKER",
			Price:              deal.Price,
			Quantity:           deal.Quantity,
			QuoteAmount:        quoteAmount(deal.Price, deal.Quantity),
		})
	}
	orderEvents := orderStateEventsFromSTP(event.Symbol, result.STPResults)

	return ProcessOutput{
		Sequence:     result.Sequence,
		OrderID:      result.OrderID,
		Status:       string(result.Status),
		RemainingQty: result.RemainingQty,
		Results:      matchResults,
		STPResults:   result.STPResults,
		OrderEvents:  orderEvents,
	}, nil
}

func (p *Processor) ProcessCancel(_ context.Context, event messaging.OrderCancelRequested) (ProcessOutput, error) {
	if event.Symbol != p.symbol {
		return ProcessOutput{}, fmt.Errorf("%w: got %q want %q", ErrSymbolMismatch, event.Symbol, p.symbol)
	}
	if event.EventType != messaging.EventOrderCancelRequested {
		return ProcessOutput{}, fmt.Errorf("%w: event type must be %s", ErrInvalidOrder, messaging.EventOrderCancelRequested)
	}

	p.mu.Lock()
	defer p.mu.Unlock()
	if output, ok := p.processedCommands[event.EventID]; ok {
		return output, nil
	}

	result, err := p.engine.Cancel(event.Symbol, event.OrderID)
	if err != nil {
		if errors.Is(err, matchcore.ErrOrderNotFound) {
			output := rejectedOrderCommandOutput(event.Symbol, event.OrderID, event.UserID, event.AccountGroupID, "order_not_found")
			p.processedCommands[event.EventID] = output
			return output, nil
		}
		return ProcessOutput{}, err
	}

	orderEvent := orderStateEvent(
		fmt.Sprintf("order_state:cancel:%d", event.OrderID),
		result.Sequence,
		event.Symbol,
		result.OrderID,
		event.UserID,
		event.AccountGroupID,
		0,
		string(result.Status),
		"cancel_requested",
		"",
	)
	output := ProcessOutput{
		Sequence:     result.Sequence,
		OrderID:      result.OrderID,
		Status:       string(result.Status),
		RemainingQty: result.RemainingQty,
		OrderEvents:  []messaging.OrderStateEvent{orderEvent},
	}
	p.processedCommands[event.EventID] = output
	return output, nil
}

func (p *Processor) ProcessAmend(_ context.Context, event messaging.OrderAmendRequested) (ProcessOutput, error) {
	if event.Symbol != p.symbol {
		return ProcessOutput{}, fmt.Errorf("%w: got %q want %q", ErrSymbolMismatch, event.Symbol, p.symbol)
	}
	if event.EventType != messaging.EventOrderAmendRequested {
		return ProcessOutput{}, fmt.Errorf("%w: event type must be %s", ErrInvalidOrder, messaging.EventOrderAmendRequested)
	}

	p.mu.Lock()
	defer p.mu.Unlock()
	if output, ok := p.processedCommands[event.EventID]; ok {
		return output, nil
	}

	result, err := p.engine.Amend(event.Symbol, event.OrderID, event.Price, event.Quantity)
	if err != nil {
		if errors.Is(err, matchcore.ErrOrderNotFound) {
			output := rejectedOrderCommandOutput(event.Symbol, event.OrderID, event.UserID, event.AccountGroupID, "order_not_found")
			p.processedCommands[event.EventID] = output
			return output, nil
		}
		return ProcessOutput{}, err
	}

	orderEvent := orderStateEvent(
		fmt.Sprintf("order_state:amend:%d", event.OrderID),
		result.Sequence,
		event.Symbol,
		result.OrderID,
		event.UserID,
		event.AccountGroupID,
		0,
		string(result.Status),
		"amend_requested",
		"",
	)
	output := ProcessOutput{
		Sequence:     result.Sequence,
		OrderID:      result.OrderID,
		Status:       string(result.Status),
		RemainingQty: result.RemainingQty,
		OrderEvents:  []messaging.OrderStateEvent{orderEvent},
	}
	p.processedCommands[event.EventID] = output
	return output, nil
}

func (p *Processor) OrderBookSnapshot(depth int) matchcore.BookSnapshot {
	p.mu.Lock()
	defer p.mu.Unlock()

	return p.engine.Snapshot(depth)
}

func (p *Processor) OrderPosition(orderID int64) (matchcore.OrderPosition, error) {
	p.mu.Lock()
	defer p.mu.Unlock()

	return p.engine.OrderPosition(p.symbol, orderID)
}

func (p *Processor) ExportSnapshot() matchcore.SnapshotState {
	p.mu.Lock()
	defer p.mu.Unlock()

	return p.engine.ExportSnapshot()
}

func orderStateEventsFromSTP(symbol string, stpResults []matchcore.SelfTradePreventionResult) []messaging.OrderStateEvent {
	events := make([]messaging.OrderStateEvent, 0, len(stpResults)*2)
	for _, stp := range stpResults {
		if stp.CanceledTaker {
			events = append(events, messaging.OrderStateEvent{
				EventID:             fmt.Sprintf("order_state:stp:%d:%d:taker", stp.TakerOrderID, stp.MakerOrderID),
				EventType:           messaging.EventOrderStateChanged,
				Sequence:            stp.Sequence,
				Symbol:              symbol,
				OrderID:             stp.TakerOrderID,
				UserID:              stp.TakerUserID,
				AccountGroupID:      stp.TakerAccountGroupID,
				CounterOrderID:      stp.MakerOrderID,
				Status:              string(matchcore.OrderStatusCanceled),
				Reason:              matchcore.RejectReasonSelfTradePrevention,
				SelfTradePrevention: string(stp.Strategy),
			})
		}
		if stp.CanceledMaker {
			events = append(events, messaging.OrderStateEvent{
				EventID:             fmt.Sprintf("order_state:stp:%d:%d:maker", stp.TakerOrderID, stp.MakerOrderID),
				EventType:           messaging.EventOrderStateChanged,
				Sequence:            stp.Sequence,
				Symbol:              symbol,
				OrderID:             stp.MakerOrderID,
				UserID:              stp.MakerUserID,
				AccountGroupID:      stp.MakerAccountGroupID,
				CounterOrderID:      stp.TakerOrderID,
				Status:              string(matchcore.OrderStatusCanceled),
				Reason:              matchcore.RejectReasonSelfTradePrevention,
				SelfTradePrevention: string(stp.Strategy),
			})
		}
	}

	return events
}

func rejectedOrderCommandOutput(symbol string, orderID int64, userID int64, accountGroupID int64, reason string) ProcessOutput {
	event := orderStateEvent(
		fmt.Sprintf("order_state:reject:%s:%d", reason, orderID),
		0,
		symbol,
		orderID,
		userID,
		accountGroupID,
		0,
		"REJECTED",
		reason,
		"",
	)
	return ProcessOutput{
		Sequence:     0,
		OrderID:      orderID,
		Status:       "REJECTED",
		RemainingQty: 0,
		OrderEvents:  []messaging.OrderStateEvent{event},
	}
}

func orderStateEvent(eventID string, sequence int64, symbol string, orderID int64, userID int64, accountGroupID int64, counterOrderID int64, status string, reason string, stp string) messaging.OrderStateEvent {
	return messaging.OrderStateEvent{
		EventID:             eventID,
		SchemaVersion:       messaging.CurrentSchemaVersion,
		EventType:           messaging.EventOrderStateChanged,
		Sequence:            sequence,
		Symbol:              symbol,
		OrderID:             orderID,
		UserID:              userID,
		AccountGroupID:      accountGroupID,
		CounterOrderID:      counterOrderID,
		Status:              status,
		Reason:              reason,
		SelfTradePrevention: stp,
	}
}

func quoteAmount(price int64, quantity int64) string {
	return new(big.Int).Mul(big.NewInt(price), big.NewInt(quantity)).String()
}

func toMatchSide(side string) (matchcore.Side, error) {
	switch side {
	case string(matchcore.SideBuy):
		return matchcore.SideBuy, nil
	case string(matchcore.SideSell):
		return matchcore.SideSell, nil
	default:
		return "", fmt.Errorf("%w: side must be BUY or SELL", ErrInvalidOrder)
	}
}
