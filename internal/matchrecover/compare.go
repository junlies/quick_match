package matchrecover

import (
	"context"
	"fmt"

	"github.com/summer/quick_match/internal/matchcore"
	"github.com/summer/quick_match/model"
	"gorm.io/gorm"
)

func CompareOpenOrders(ctx context.Context, db *gorm.DB, engine *matchcore.Engine, symbol string) error {
	if db == nil {
		return model.ErrNilDB
	}
	state := engine.ExportSnapshot()
	book := flattenSnapshot(state)

	var orders []model.Order
	if err := db.WithContext(ctx).Scopes(model.ScopeOpenOrders(symbol)).Find(&orders).Error; err != nil {
		return err
	}
	if len(orders) != len(book) {
		return fmt.Errorf("%w: DB open orders %d, book orders %d", ErrRecoveryInconsistent, len(orders), len(book))
	}
	for _, order := range orders {
		saved, ok := book[order.ID]
		if !ok {
			return fmt.Errorf("%w: order %d missing from book", ErrRecoveryInconsistent, order.ID)
		}
		if saved.RemainingQty != order.RemainingQty || string(saved.Side) != order.Side || saved.Price != order.Price {
			return fmt.Errorf("%w: order %d DB/book mismatch", ErrRecoveryInconsistent, order.ID)
		}
	}
	return nil
}

func flattenSnapshot(state matchcore.SnapshotState) map[int64]matchcore.SnapshotOrder {
	orders := map[int64]matchcore.SnapshotOrder{}
	for _, level := range state.Bids {
		for _, order := range level.Orders {
			orders[order.ID] = order
		}
	}
	for _, level := range state.Asks {
		for _, order := range level.Orders {
			orders[order.ID] = order
		}
	}
	return orders
}
