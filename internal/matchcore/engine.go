package matchcore

import (
	"fmt"
	"time"

	"github.com/emirpasic/gods/trees/redblacktree"
	"github.com/emirpasic/gods/utils"
)

type Engine struct {
	spec        SymbolSpec
	bids        *redblacktree.Tree
	asks        *redblacktree.Tree
	orders      map[int64]*Order
	prioritySeq int64
	sequence    int64
	clockMillis func() int64
}

type EngineOption func(*Engine)

func WithClockMillis(clock func() int64) EngineOption {
	return func(engine *Engine) {
		if clock != nil {
			engine.clockMillis = clock
		}
	}
}

func WithInitialSequence(sequence int64) EngineOption {
	return func(engine *Engine) {
		if sequence > 0 {
			engine.sequence = sequence
		}
	}
}

func NewEngine(spec SymbolSpec, opts ...EngineOption) (*Engine, error) {
	if spec.Symbol == "" {
		return nil, fmt.Errorf("%w: symbol is required", ErrInvalidOrder)
	}
	if spec.TickSize <= 0 {
		return nil, fmt.Errorf("%w: tick size must be positive", ErrInvalidOrder)
	}
	if spec.LotSize <= 0 {
		return nil, fmt.Errorf("%w: lot size must be positive", ErrInvalidOrder)
	}
	if !normalizedSymbolStatus(spec.Status).valid() {
		return nil, fmt.Errorf("%w: unsupported symbol status %q", ErrInvalidOrder, spec.Status)
	}

	engine := &Engine{
		spec:   spec,
		bids:   redblacktree.NewWith(utils.Int64Comparator),
		asks:   redblacktree.NewWith(utils.Int64Comparator),
		orders: make(map[int64]*Order),
		clockMillis: func() int64 {
			return time.Now().UnixMilli()
		},
	}
	for _, opt := range opts {
		opt(engine)
	}

	return engine, nil
}

func (e *Engine) Process(order Order) (ProcessResult, error) {
	remaining, err := e.validate(order)
	if err != nil {
		return ProcessResult{}, err
	}

	incoming := order
	incoming.Type = normalizedOrderType(order.Type)
	incoming.TimeInForce = normalizedTimeInForce(order.TimeInForce)
	incoming.SelfTradePrevention = normalizedSelfTradePrevention(order.SelfTradePrevention)
	incoming.RemainingQty = remaining
	sequence := e.nextSequence()

	if incoming.TimeInForce == TimeInForceGTD && incoming.ExpiresAtMillis <= e.clockMillis() {
		return ProcessResult{
			Sequence:     sequence,
			OrderID:      order.ID,
			Status:       OrderStatusExpired,
			RemainingQty: incoming.RemainingQty,
		}, nil
	}

	symbolStatus := normalizedSymbolStatus(e.spec.Status)
	if symbolStatus.blocksMatching() {
		return ProcessResult{
			Sequence:     sequence,
			OrderID:      order.ID,
			Status:       OrderStatusRejected,
			RemainingQty: incoming.RemainingQty,
			RejectReason: RejectReasonSymbolNotTrading,
		}, nil
	}
	if symbolStatus.auctionOnly() {
		if incoming.RemainingQty > 0 && shouldRest(incoming) {
			e.insert(&incoming)
			return ProcessResult{
				Sequence:     sequence,
				OrderID:      order.ID,
				Status:       OrderStatusNew,
				RemainingQty: incoming.RemainingQty,
			}, nil
		}
		return ProcessResult{
			Sequence:     sequence,
			OrderID:      order.ID,
			Status:       OrderStatusExpired,
			RemainingQty: incoming.RemainingQty,
			RejectReason: RejectReasonSymbolNotTrading,
		}, nil
	}

	if incoming.PostOnly && e.wouldMatch(incoming) {
		return ProcessResult{
			Sequence:     sequence,
			OrderID:      order.ID,
			Status:       OrderStatusExpired,
			RemainingQty: incoming.RemainingQty,
			RejectReason: RejectReasonPostOnlyWouldTake,
		}, nil
	}

	if incoming.TimeInForce == TimeInForceFOK && !e.canFullyFill(incoming) {
		return ProcessResult{
			Sequence:     sequence,
			OrderID:      order.ID,
			Status:       OrderStatusExpired,
			RemainingQty: incoming.RemainingQty,
		}, nil
	}

	deals, stpResults, takerCanceled := e.match(&incoming)
	if !takerCanceled && incoming.RemainingQty > 0 && shouldRest(incoming) {
		e.insert(&incoming)
	}
	status := statusFor(incoming.Type, incoming.TimeInForce, order.Quantity, incoming.RemainingQty)
	rejectReason := ""
	if takerCanceled {
		status = OrderStatusCanceled
		rejectReason = RejectReasonSelfTradePrevention
	}

	return ProcessResult{
		Sequence:     sequence,
		OrderID:      order.ID,
		Status:       status,
		RemainingQty: incoming.RemainingQty,
		RejectReason: rejectReason,
		Deals:        deals,
		STPResults:   stpResults,
	}, nil
}

func (e *Engine) match(incoming *Order) ([]Deal, []SelfTradePreventionResult, bool) {
	var deals []Deal
	var stpResults []SelfTradePreventionResult
	takerCanceled := false

	for incoming.RemainingQty > 0 {
		node := e.bestOppositeNode(incoming.Side)
		level := levelFromNode(node)
		if level == nil || !crosses(incoming.Type, incoming.Side, incoming.Price, level.price) {
			break
		}

		maker := level.first()
		if maker == nil {
			e.oppositeBook(incoming.Side).Remove(level.price)
			continue
		}

		if isSelfTrade(incoming, maker) {
			result := SelfTradePreventionResult{
				Sequence:            e.nextSequence(),
				TakerOrderID:        incoming.ID,
				TakerUserID:         incoming.UserID,
				TakerAccountGroupID: incoming.AccountGroupID,
				MakerOrderID:        maker.ID,
				MakerUserID:         maker.UserID,
				MakerAccountGroupID: maker.AccountGroupID,
				Strategy:            incoming.SelfTradePrevention,
			}
			switch incoming.SelfTradePrevention {
			case SelfTradePreventionCancelMaker:
				result.CanceledMaker = true
				e.removeMaker(incoming.Side, level, maker)
			case SelfTradePreventionCancelBoth:
				result.CanceledTaker = true
				result.CanceledMaker = true
				e.removeMaker(incoming.Side, level, maker)
				takerCanceled = true
			default:
				result.CanceledTaker = true
				takerCanceled = true
			}
			stpResults = append(stpResults, result)
			if takerCanceled {
				break
			}
			continue
		}

		dealQty := minInt64(incoming.RemainingQty, maker.RemainingQty)
		incoming.RemainingQty -= dealQty
		maker.RemainingQty -= dealQty
		deals = append(deals, Deal{
			Sequence:     e.nextSequence(),
			TakerOrderID: incoming.ID,
			MakerOrderID: maker.ID,
			Symbol:       e.spec.Symbol,
			Price:        maker.Price,
			Quantity:     dealQty,
		})

		if maker.RemainingQty == 0 {
			e.removeMaker(incoming.Side, level, maker)
		}
	}

	return deals, stpResults, takerCanceled
}

func (e *Engine) removeMaker(incomingSide Side, level *priceLevel, maker *Order) {
	delete(e.orders, maker.ID)
	level.removeFirst()
	if level.empty() {
		e.oppositeBook(incomingSide).Remove(level.price)
	}
}

func isSelfTrade(incoming *Order, maker *Order) bool {
	return (incoming.UserID > 0 && incoming.UserID == maker.UserID) ||
		(incoming.AccountGroupID > 0 && incoming.AccountGroupID == maker.AccountGroupID)
}

func (e *Engine) wouldMatch(incoming Order) bool {
	node := e.bestOppositeNode(incoming.Side)
	level := levelFromNode(node)
	return level != nil && crosses(incoming.Type, incoming.Side, incoming.Price, level.price)
}

func (e *Engine) canFullyFill(incoming Order) bool {
	remaining := incoming.RemainingQty

	visitLevel := func(level *priceLevel) bool {
		if level == nil || !crosses(incoming.Type, incoming.Side, incoming.Price, level.price) {
			return false
		}
		for _, order := range level.orders {
			if remaining <= 0 {
				break
			}
			remaining -= minInt64(remaining, order.RemainingQty)
		}
		return remaining > 0
	}

	if incoming.Side == SideBuy {
		iterator := e.asks.Iterator()
		for iterator.Begin(); iterator.Next(); {
			if !visitLevel(iterator.Value().(*priceLevel)) {
				break
			}
		}
	} else {
		iterator := e.bids.Iterator()
		for iterator.End(); iterator.Prev(); {
			if !visitLevel(iterator.Value().(*priceLevel)) {
				break
			}
		}
	}

	return remaining == 0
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
	order.Priority = e.normalizedPriority(order.Priority, order.ID)
	book := e.ownBook(order.Side)
	value, found := book.Get(order.Price)
	if found {
		level := value.(*priceLevel)
		level.insert(order)
		e.orders[order.ID] = order
		return
	}

	level := newPriceLevel(order.Price)
	level.insert(order)
	book.Put(order.Price, level)
	e.orders[order.ID] = order
}

func (e *Engine) normalizedPriority(priority int64, orderID int64) int64 {
	if priority <= 0 {
		priority = orderID
	}
	if priority > e.prioritySeq {
		e.prioritySeq = priority
	}
	return priority
}

func (e *Engine) nextPriority() int64 {
	e.prioritySeq++
	return e.prioritySeq
}

func (e *Engine) nextSequence() int64 {
	e.sequence++
	return e.sequence
}

func (e *Engine) Sequence() int64 {
	return e.sequence
}

func (e *Engine) SetSequence(sequence int64) {
	if sequence > e.sequence {
		e.sequence = sequence
	}
}

func (e *Engine) Cancel(symbol string, orderID int64) (CancelResult, error) {
	if symbol != e.spec.Symbol {
		return CancelResult{}, fmt.Errorf("%w: got %q want %q", ErrSymbolMismatch, symbol, e.spec.Symbol)
	}
	if orderID <= 0 {
		return CancelResult{}, fmt.Errorf("%w: order id must be positive", ErrInvalidOrder)
	}

	order, ok := e.orders[orderID]
	if !ok {
		return CancelResult{}, fmt.Errorf("%w: %d", ErrOrderNotFound, orderID)
	}

	book := e.ownBook(order.Side)
	value, found := book.Get(order.Price)
	if !found {
		delete(e.orders, orderID)
		return CancelResult{}, fmt.Errorf("%w: %d", ErrOrderNotFound, orderID)
	}
	level := value.(*priceLevel)
	removed, found := level.removeByID(orderID)
	if !found {
		delete(e.orders, orderID)
		return CancelResult{}, fmt.Errorf("%w: %d", ErrOrderNotFound, orderID)
	}
	if level.empty() {
		book.Remove(order.Price)
	}
	delete(e.orders, orderID)

	return CancelResult{
		Sequence:     e.nextSequence(),
		OrderID:      removed.ID,
		Status:       OrderStatusCanceled,
		RemainingQty: removed.RemainingQty,
	}, nil
}

func (e *Engine) Amend(symbol string, orderID int64, price int64, quantity int64) (ProcessResult, error) {
	if symbol != e.spec.Symbol {
		return ProcessResult{}, fmt.Errorf("%w: got %q want %q", ErrSymbolMismatch, symbol, e.spec.Symbol)
	}
	if orderID <= 0 {
		return ProcessResult{}, fmt.Errorf("%w: order id must be positive", ErrInvalidOrder)
	}

	existing, ok := e.orders[orderID]
	if !ok {
		return ProcessResult{}, fmt.Errorf("%w: %d", ErrOrderNotFound, orderID)
	}

	amended := Order{
		ID:                  existing.ID,
		Priority:            existing.Priority,
		UserID:              existing.UserID,
		AccountGroupID:      existing.AccountGroupID,
		Symbol:              existing.Symbol,
		Side:                existing.Side,
		Type:                OrderTypeLimit,
		TimeInForce:         existing.TimeInForce,
		PostOnly:            existing.PostOnly,
		SelfTradePrevention: existing.SelfTradePrevention,
		Price:               price,
		Quantity:            quantity,
		ExpiresAtMillis:     existing.ExpiresAtMillis,
	}
	if _, err := e.validate(amended); err != nil {
		return ProcessResult{}, err
	}
	if price == existing.Price && quantity <= existing.Quantity {
		filledQty := existing.Quantity - existing.RemainingQty
		newRemaining := quantity - filledQty
		if newRemaining <= 0 {
			return ProcessResult{}, fmt.Errorf("%w: amended quantity must exceed filled quantity", ErrInvalidOrder)
		}
		existing.Quantity = quantity
		existing.RemainingQty = newRemaining
		return ProcessResult{
			Sequence:     e.nextSequence(),
			OrderID:      existing.ID,
			Status:       OrderStatusNew,
			RemainingQty: existing.RemainingQty,
		}, nil
	}
	amended.Priority = e.nextPriority()
	if _, err := e.Cancel(symbol, orderID); err != nil {
		return ProcessResult{}, err
	}

	return e.Process(amended)
}

func (e *Engine) Snapshot(depth int) BookSnapshot {
	if depth < 0 {
		depth = 0
	}
	return BookSnapshot{
		Symbol: e.spec.Symbol,
		Bids:   snapshotSide(e.bids, false, depth),
		Asks:   snapshotSide(e.asks, true, depth),
	}
}

func (e *Engine) OrderPosition(symbol string, orderID int64) (OrderPosition, error) {
	if symbol != e.spec.Symbol {
		return OrderPosition{}, fmt.Errorf("%w: got %q want %q", ErrSymbolMismatch, symbol, e.spec.Symbol)
	}
	order, ok := e.orders[orderID]
	if !ok {
		return OrderPosition{}, fmt.Errorf("%w: %d", ErrOrderNotFound, orderID)
	}
	value, found := e.ownBook(order.Side).Get(order.Price)
	if !found {
		return OrderPosition{}, fmt.Errorf("%w: %d", ErrOrderNotFound, orderID)
	}
	level := value.(*priceLevel)
	for i, queued := range level.orders {
		if queued.ID == orderID {
			return OrderPosition{
				OrderID:      order.ID,
				Side:         order.Side,
				Price:        order.Price,
				Position:     i + 1,
				RemainingQty: order.RemainingQty,
			}, nil
		}
	}

	return OrderPosition{}, fmt.Errorf("%w: %d", ErrOrderNotFound, orderID)
}

func snapshotSide(book *redblacktree.Tree, ascending bool, depth int) []BookLevel {
	if depth == 0 {
		return nil
	}
	levels := make([]BookLevel, 0)
	appendLevel := func(level *priceLevel) {
		if level == nil {
			return
		}
		bookLevel := BookLevel{Price: level.price, OrderCount: len(level.orders)}
		for _, order := range level.orders {
			bookLevel.Quantity += order.RemainingQty
		}
		levels = append(levels, bookLevel)
	}
	if ascending {
		iterator := book.Iterator()
		for iterator.Begin(); iterator.Next(); {
			if depth > 0 && len(levels) >= depth {
				break
			}
			appendLevel(iterator.Value().(*priceLevel))
		}
		return levels
	}

	iterator := book.Iterator()
	for iterator.End(); iterator.Prev(); {
		if depth > 0 && len(levels) >= depth {
			break
		}
		appendLevel(iterator.Value().(*priceLevel))
	}
	return levels
}

func crosses(orderType OrderType, side Side, incomingPrice, makerPrice int64) bool {
	if orderType == OrderTypeMarket {
		return true
	}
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
	orderType := normalizedOrderType(order.Type)
	if orderType != OrderTypeLimit && orderType != OrderTypeMarket {
		return 0, fmt.Errorf("%w: type must be LIMIT or MARKET", ErrInvalidOrder)
	}
	timeInForce := normalizedTimeInForce(order.TimeInForce)
	if timeInForce != TimeInForceGTC &&
		timeInForce != TimeInForceIOC &&
		timeInForce != TimeInForceFOK &&
		timeInForce != TimeInForceGTD {
		return 0, fmt.Errorf("%w: time in force must be GTC, IOC, FOK, or GTD", ErrInvalidOrder)
	}
	if timeInForce == TimeInForceGTD && order.ExpiresAtMillis <= 0 {
		return 0, fmt.Errorf("%w: GTD expiration is required", ErrInvalidOrder)
	}
	stp := normalizedSelfTradePrevention(order.SelfTradePrevention)
	if stp != SelfTradePreventionCancelTaker &&
		stp != SelfTradePreventionCancelMaker &&
		stp != SelfTradePreventionCancelBoth {
		return 0, fmt.Errorf("%w: self trade prevention must be CANCEL_TAKER, CANCEL_MAKER, or CANCEL_BOTH", ErrInvalidOrder)
	}
	if orderType == OrderTypeLimit && order.Price <= 0 {
		return 0, fmt.Errorf("%w: price must be positive", ErrInvalidOrder)
	}
	if order.PostOnly && orderType != OrderTypeLimit {
		return 0, fmt.Errorf("%w: post-only requires limit order", ErrInvalidOrder)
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
	if orderType == OrderTypeLimit && order.Price%e.spec.TickSize != 0 {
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

func normalizedOrderType(orderType OrderType) OrderType {
	if orderType == "" {
		return OrderTypeLimit
	}

	return orderType
}

func normalizedTimeInForce(timeInForce TimeInForce) TimeInForce {
	if timeInForce == "" {
		return TimeInForceGTC
	}

	return timeInForce
}

func normalizedSymbolStatus(status SymbolStatus) SymbolStatus {
	if status == "" {
		return SymbolStatusTrading
	}

	return status
}

func (status SymbolStatus) valid() bool {
	switch status {
	case SymbolStatusTrading, SymbolStatusHalted, SymbolStatusAuctionOpen, SymbolStatusAuctionClose, SymbolStatusClosed, SymbolStatusDelisted:
		return true
	default:
		return false
	}
}

func (status SymbolStatus) blocksMatching() bool {
	switch status {
	case SymbolStatusHalted, SymbolStatusClosed, SymbolStatusDelisted:
		return true
	default:
		return false
	}
}

func (status SymbolStatus) auctionOnly() bool {
	return status == SymbolStatusAuctionOpen || status == SymbolStatusAuctionClose
}

func normalizedSelfTradePrevention(stp SelfTradePrevention) SelfTradePrevention {
	if stp == "" {
		return SelfTradePreventionCancelTaker
	}

	return stp
}

func shouldRest(order Order) bool {
	return order.Type == OrderTypeLimit &&
		(order.TimeInForce == TimeInForceGTC || order.TimeInForce == TimeInForceGTD)
}

func statusFor(orderType OrderType, timeInForce TimeInForce, quantity, remaining int64) OrderStatus {
	switch {
	case remaining == 0:
		return OrderStatusFilled
	case remaining == quantity:
		if orderType == OrderTypeMarket || timeInForce == TimeInForceIOC || timeInForce == TimeInForceFOK {
			return OrderStatusExpired
		}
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
