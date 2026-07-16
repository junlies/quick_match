package matchcore

import (
	"fmt"

	"github.com/emirpasic/gods/trees/redblacktree"
)

func (e *Engine) ExportSnapshot() SnapshotState {
	return SnapshotState{
		Symbol:   e.spec.Symbol,
		Sequence: e.sequence,
		Bids:     exportSnapshotSide(e.bids, false),
		Asks:     exportSnapshotSide(e.asks, true),
	}
}

func NewEngineFromSnapshot(spec SymbolSpec, state SnapshotState, opts ...EngineOption) (*Engine, error) {
	if state.Symbol != "" && state.Symbol != spec.Symbol {
		return nil, fmt.Errorf("%w: snapshot symbol %q, spec symbol %q", ErrSymbolMismatch, state.Symbol, spec.Symbol)
	}
	opts = append(opts, WithInitialSequence(state.Sequence))
	engine, err := NewEngine(spec, opts...)
	if err != nil {
		return nil, err
	}
	for _, level := range state.Bids {
		for _, saved := range level.Orders {
			order := orderFromSnapshot(saved, SideBuy, level.Price, spec.Symbol)
			if err := engine.restoreOrder(order); err != nil {
				return nil, err
			}
		}
	}
	for _, level := range state.Asks {
		for _, saved := range level.Orders {
			order := orderFromSnapshot(saved, SideSell, level.Price, spec.Symbol)
			if err := engine.restoreOrder(order); err != nil {
				return nil, err
			}
		}
	}
	return engine, nil
}

func (e *Engine) restoreOrder(order Order) error {
	if order.RemainingQty <= 0 {
		return fmt.Errorf("%w: snapshot order remaining quantity must be positive", ErrInvalidOrder)
	}
	if _, err := e.validate(order); err != nil {
		return err
	}
	e.insert(&order)
	return nil
}

func exportSnapshotSide(book *redblacktree.Tree, ascending bool) []SnapshotLevel {
	iterator := book.Iterator()
	levels := make([]SnapshotLevel, 0)
	appendLevel := func(level *priceLevel) {
		if level == nil {
			return
		}
		snapshotLevel := SnapshotLevel{Price: level.price, Orders: make([]SnapshotOrder, 0, len(level.orders))}
		for _, order := range level.orders {
			snapshotLevel.Orders = append(snapshotLevel.Orders, snapshotOrder(*order))
		}
		levels = append(levels, snapshotLevel)
	}
	if ascending {
		for iterator.Begin(); iterator.Next(); {
			appendLevel(iterator.Value().(*priceLevel))
		}
		return levels
	}
	for iterator.End(); iterator.Prev(); {
		appendLevel(iterator.Value().(*priceLevel))
	}
	return levels
}

func snapshotOrder(order Order) SnapshotOrder {
	return SnapshotOrder{
		ID:                  order.ID,
		Priority:            order.Priority,
		UserID:              order.UserID,
		AccountGroupID:      order.AccountGroupID,
		Symbol:              order.Symbol,
		Side:                order.Side,
		Type:                order.Type,
		TimeInForce:         order.TimeInForce,
		PostOnly:            order.PostOnly,
		SelfTradePrevention: order.SelfTradePrevention,
		Price:               order.Price,
		Quantity:            order.Quantity,
		RemainingQty:        order.RemainingQty,
		ExpiresAtMillis:     order.ExpiresAtMillis,
	}
}

func orderFromSnapshot(saved SnapshotOrder, side Side, price int64, symbol string) Order {
	order := Order{
		ID:                  saved.ID,
		Priority:            saved.Priority,
		UserID:              saved.UserID,
		AccountGroupID:      saved.AccountGroupID,
		Symbol:              saved.Symbol,
		Side:                saved.Side,
		Type:                saved.Type,
		TimeInForce:         saved.TimeInForce,
		PostOnly:            saved.PostOnly,
		SelfTradePrevention: saved.SelfTradePrevention,
		Price:               saved.Price,
		Quantity:            saved.Quantity,
		RemainingQty:        saved.RemainingQty,
		ExpiresAtMillis:     saved.ExpiresAtMillis,
	}
	if order.Symbol == "" {
		order.Symbol = symbol
	}
	if order.Side == "" {
		order.Side = side
	}
	if order.Price == 0 {
		order.Price = price
	}
	return order
}
