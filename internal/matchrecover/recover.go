package matchrecover

import (
	"context"
	"database/sql"

	"github.com/summer/quick_match/internal/matchcore"
	"github.com/summer/quick_match/model"
	"gorm.io/gorm"
)

func RecoverOpenOrders(ctx context.Context, db *gorm.DB, engine *matchcore.Engine, symbol string) (int, error) {
	if db == nil {
		return 0, model.ErrNilDB
	}

	var orders []model.Order
	if err := db.WithContext(ctx).Scopes(model.ScopeOpenOrders(symbol)).Find(&orders).Error; err != nil {
		return 0, err
	}

	for _, saved := range orders {
		_, err := engine.Process(matchcore.Order{
			ID:                  saved.ID,
			UserID:              saved.UserID,
			AccountGroupID:      saved.AccountGroupID,
			Symbol:              saved.Symbol,
			Side:                matchcore.Side(saved.Side),
			TimeInForce:         matchcore.TimeInForce(saved.TimeInForce),
			PostOnly:            saved.PostOnly,
			SelfTradePrevention: matchcore.SelfTradePrevention(saved.SelfTradePrevention),
			Price:               saved.Price,
			Quantity:            saved.Quantity,
			RemainingQty:        saved.RemainingQty,
			ExpiresAtMillis:     saved.ExpiresAtMillis,
		})
		if err != nil {
			return 0, err
		}
	}

	return len(orders), nil
}

func RecoverLatestSequence(ctx context.Context, db *gorm.DB, symbol string) (int64, error) {
	if db == nil {
		return 0, model.ErrNilDB
	}
	if symbol == "" {
		return 0, nil
	}

	var dealSequence sql.NullInt64
	if err := db.WithContext(ctx).
		Model(&model.Deal{}).
		Select("MAX(sequence)").
		Where("symbol = ?", symbol).
		Scan(&dealSequence).Error; err != nil {
		return 0, err
	}
	var eventSequence sql.NullInt64
	if err := db.WithContext(ctx).
		Model(&model.OrderStateEvent{}).
		Select("MAX(sequence)").
		Where("symbol = ?", symbol).
		Scan(&eventSequence).Error; err != nil {
		return 0, err
	}
	if eventSequence.Valid && eventSequence.Int64 > dealSequence.Int64 {
		return eventSequence.Int64, nil
	}
	if dealSequence.Valid {
		return dealSequence.Int64, nil
	}
	return 0, nil
}
