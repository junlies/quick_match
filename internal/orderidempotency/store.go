package orderidempotency

import (
	"context"
	"encoding/json"
	"time"

	"github.com/summer/quick_match/internal/order"
	"github.com/summer/quick_match/model"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type Store struct {
	db    *gorm.DB
	clock func() time.Time
}

func NewStore(db *gorm.DB) *Store {
	return &Store{db: db, clock: time.Now}
}

func (s *Store) LookupSubmit(ctx context.Context, userID int64, clientRequestID string) (order.NormalizedOrder, bool, error) {
	if s.db == nil {
		return order.NormalizedOrder{}, false, model.ErrNilDB
	}
	var record model.ClientRequest
	err := s.db.WithContext(ctx).First(&record, "user_id = ? AND action = ? AND client_request_id = ?", userID, "submit", clientRequestID).Error
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			return order.NormalizedOrder{}, false, nil
		}
		return order.NormalizedOrder{}, false, err
	}
	var normalized order.NormalizedOrder
	if err := json.Unmarshal([]byte(record.Payload), &normalized); err != nil {
		return order.NormalizedOrder{}, false, err
	}
	return normalized, true, nil
}

func (s *Store) SaveSubmit(ctx context.Context, userID int64, clientRequestID string, normalized order.NormalizedOrder) error {
	if s.db == nil {
		return model.ErrNilDB
	}
	payload, err := json.Marshal(normalized)
	if err != nil {
		return err
	}
	now := s.clock()
	record := model.ClientRequest{
		UserID:          userID,
		Action:          "submit",
		ClientRequestID: clientRequestID,
		OrderID:         normalized.ID,
		Symbol:          normalized.Symbol,
		Payload:         string(payload),
		CreatedAt:       now,
		UpdatedAt:       now,
	}
	return s.db.WithContext(ctx).Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "user_id"}, {Name: "action"}, {Name: "client_request_id"}}, DoNothing: true}).Create(&record).Error
}
