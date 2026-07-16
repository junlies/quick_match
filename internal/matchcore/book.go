package matchcore

import "github.com/emirpasic/gods/trees/redblacktree"

type priceLevel struct {
	price  int64
	orders []*Order
}

func newPriceLevel(price int64) *priceLevel {
	return &priceLevel{price: price}
}

func (level *priceLevel) insert(order *Order) {
	if len(level.orders) == 0 || !lessPriority(order, level.orders[len(level.orders)-1]) {
		level.orders = append(level.orders, order)
		return
	}

	insertAt := len(level.orders)
	for i, existing := range level.orders {
		if lessPriority(order, existing) {
			insertAt = i
			break
		}
	}

	level.orders = append(level.orders, nil)
	copy(level.orders[insertAt+1:], level.orders[insertAt:])
	level.orders[insertAt] = order
}

func lessPriority(a *Order, b *Order) bool {
	if a.Priority != b.Priority {
		return a.Priority < b.Priority
	}

	return a.ID < b.ID
}

func (level *priceLevel) first() *Order {
	if len(level.orders) == 0 {
		return nil
	}

	return level.orders[0]
}

func (level *priceLevel) removeFirst() {
	if len(level.orders) == 0 {
		return
	}

	level.orders[0] = nil
	level.orders = level.orders[1:]
}

func (level *priceLevel) removeByID(orderID int64) (*Order, bool) {
	for i, order := range level.orders {
		if order.ID != orderID {
			continue
		}

		removed := order
		copy(level.orders[i:], level.orders[i+1:])
		level.orders[len(level.orders)-1] = nil
		level.orders = level.orders[:len(level.orders)-1]
		return removed, true
	}

	return nil, false
}

func (level *priceLevel) empty() bool {
	return len(level.orders) == 0
}

func levelFromNode(node *redblacktree.Node) *priceLevel {
	if node == nil {
		return nil
	}

	level, _ := node.Value.(*priceLevel)
	return level
}
