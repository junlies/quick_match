package orderrisk

import (
	"context"
	"time"

	"github.com/summer/quick_match/internal/order"
	"github.com/summer/quick_match/model"
	"gorm.io/gorm"
)

type Store struct {
	db *gorm.DB
}

func NewStore(db *gorm.DB) *Store {
	return &Store{db: db}
}

func (s *Store) RecordRiskDecision(ctx context.Context, event order.RiskAuditEvent) error {
	if s.db == nil {
		return model.ErrNilDB
	}
	return s.db.WithContext(ctx).Create(&model.RiskDecisionAudit{
		OrderID:        event.OrderID,
		UserID:         event.UserID,
		AccountGroupID: event.AccountGroupID,
		Symbol:         event.Symbol,
		Reason:         event.Reason,
		CreatedAt:      time.UnixMilli(event.CreatedAtMillis),
	}).Error
}
