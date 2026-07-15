package matchcore

import (
	"fmt"

	"github.com/emirpasic/gods/trees/redblacktree"
	"github.com/emirpasic/gods/utils"
)

type Engine struct {
	spec SymbolSpec
	bids *redblacktree.Tree
	asks *redblacktree.Tree
}

func NewEngine(spec SymbolSpec) (*Engine, error) {
	if spec.Symbol == "" {
		return nil, fmt.Errorf("%w: symbol is required", ErrInvalidOrder)
	}
	if spec.TickSize <= 0 {
		return nil, fmt.Errorf("%w: tick size must be positive", ErrInvalidOrder)
	}
	if spec.LotSize <= 0 {
		return nil, fmt.Errorf("%w: lot size must be positive", ErrInvalidOrder)
	}

	return &Engine{
		spec: spec,
		bids: redblacktree.NewWith(utils.Int64Comparator),
		asks: redblacktree.NewWith(utils.Int64Comparator),
	}, nil
}

func (e *Engine) Process(order Order) (ProcessResult, error) {
	remaining, err := e.validate(order)
	if err != nil {
		return ProcessResult{}, err
	}

	incoming := order
	incoming.RemainingQty = remaining

	deals := e.match(&incoming)
	if incoming.RemainingQty > 0 {
		e.insert(&incoming)
	}

	return ProcessResult{
		OrderID:      order.ID,
		Status:       statusFor(order.Quantity, incoming.RemainingQty),
		RemainingQty: incoming.RemainingQty,
		Deals:        deals,
	}, nil
}

func (e *Engine) match(incoming *Order) []Deal {
	var deals []Deal

	for incoming.RemainingQty > 0 {
		node := e.bestOppositeNode(incoming.Side)
		level := levelFromNode(node)
		if level == nil || !crosses(incoming.Side, incoming.Price, level.price) {
			break
		}

		maker := level.first()
		if maker == nil {
			e.oppositeBook(incoming.Side).Remove(level.price)
			continue
		}

		dealQty := minInt64(incoming.RemainingQty, maker.RemainingQty)
		incoming.RemainingQty -= dealQty
		maker.RemainingQty -= dealQty
		deals = append(deals, Deal{
			TakerOrderID: incoming.ID,
			MakerOrderID: maker.ID,
			Symbol:       e.spec.Symbol,
			Price:        maker.Price,
			Quantity:     dealQty,
		})

		if maker.RemainingQty == 0 {
			level.removeFirst()
			if level.empty() {
				e.oppositeBook(incoming.Side).Remove(level.price)
			}
		}
	}

	return deals
}

func (e *Engine) bestOppositeNode(side Side) *redblacktree.Node {
	if side == SideBuy {
		return e.asks.Left()
	}

	return e.bids.Right()
}

func (e *Engine) oppositeBook(side Side) *redblacktree.Tree {
	if side == SideBuy {
		return e.asks
	}

	return e.bids
}

func (e *Engine) ownBook(side Side) *redblacktree.Tree {
	if side == SideBuy {
		return e.bids
	}

	return e.asks
}

func (e *Engine) insert(order *Order) {
	book := e.ownBook(order.Side)
	value, found := book.Get(order.Price)
	if found {
		level := value.(*priceLevel)
		level.insert(order)
		return
	}

	level := newPriceLevel(order.Price)
	level.insert(order)
	book.Put(order.Price, level)
}

func crosses(side Side, incomingPrice, makerPrice int64) bool {
	if side == SideBuy {
		return makerPrice <= incomingPrice
	}

	return makerPrice >= incomingPrice
}

func (e *Engine) validate(order Order) (int64, error) {
	if order.Symbol != e.spec.Symbol {
		return 0, fmt.Errorf("%w: got %q want %q", ErrSymbolMismatch, order.Symbol, e.spec.Symbol)
	}
	if order.ID <= 0 {
		return 0, fmt.Errorf("%w: id must be positive", ErrInvalidOrder)
	}
	if order.Side != SideBuy && order.Side != SideSell {
		return 0, fmt.Errorf("%w: side must be BUY or SELL", ErrInvalidOrder)
	}
	if order.Price <= 0 {
		return 0, fmt.Errorf("%w: price must be positive", ErrInvalidOrder)
	}
	if order.Quantity <= 0 {
		return 0, fmt.Errorf("%w: quantity must be positive", ErrInvalidOrder)
	}
	if e.spec.TickSize <= 0 {
		return 0, fmt.Errorf("%w: tick size must be positive", ErrInvalidOrder)
	}
	if e.spec.LotSize <= 0 {
		return 0, fmt.Errorf("%w: lot size must be positive", ErrInvalidOrder)
	}
	if order.Price%e.spec.TickSize != 0 {
		return 0, fmt.Errorf("%w: price must be divisible by tick size", ErrInvalidOrder)
	}
	if order.Quantity%e.spec.LotSize != 0 {
		return 0, fmt.Errorf("%w: quantity must be divisible by lot size", ErrInvalidOrder)
	}

	remaining := order.RemainingQty
	if remaining <= 0 {
		remaining = order.Quantity
	}
	if remaining > order.Quantity {
		return 0, fmt.Errorf("%w: remaining quantity exceeds quantity", ErrInvalidOrder)
	}
	if remaining%e.spec.LotSize != 0 {
		return 0, fmt.Errorf("%w: remaining quantity must be divisible by lot size", ErrInvalidOrder)
	}

	return remaining, nil
}

func statusFor(quantity, remaining int64) OrderStatus {
	switch {
	case remaining == 0:
		return OrderStatusFilled
	case remaining == quantity:
		return OrderStatusNew
	default:
		return OrderStatusPartialFilled
	}
}

func minInt64(a, b int64) int64 {
	if a < b {
		return a
	}

	return b
}
