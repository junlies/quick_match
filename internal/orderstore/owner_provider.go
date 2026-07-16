package orderstore

import (
	"context"
	"errors"

	"github.com/summer/quick_match/internal/settlepersist"
	"github.com/summer/quick_match/model"
	"gorm.io/gorm"
)

type OwnerProvider struct {
	db *gorm.DB
}

func NewOwnerProvider(db *gorm.DB) *OwnerProvider {
	return &OwnerProvider{db: db}
}

func (p *OwnerProvider) UserIDForOrder(ctx context.Context, orderID int64) (int64, error) {
	if p.db == nil {
		return 0, model.ErrNilDB
	}

	var saved model.Order
	err := p.db.WithContext(ctx).Select("id", "user_id").First(&saved, "id = ?", orderID).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return 0, settlepersist.ErrOrderOwnerNotFound
	}
	if err != nil {
		return 0, err
	}

	return saved.UserID, nil
}
