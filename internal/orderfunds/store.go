package orderfunds

import (
	"context"
	"errors"
	"fmt"
	"math/big"
	"time"

	"github.com/summer/quick_match/internal/order"
	"github.com/summer/quick_match/model"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var (
	ErrInvalidFreeze      = errors.New("invalid freeze")
	ErrInvalidAmount      = errors.New("invalid amount")
	ErrInsufficientFunds  = errors.New("insufficient funds")
	ErrBalanceUnavailable = errors.New("balance unavailable")
)

type StoreOption func(*Store)

type Store struct {
	db    *gorm.DB
	clock func() time.Time
}

func NewStore(db *gorm.DB, opts ...StoreOption) *Store {
	store := &Store{db: db, clock: time.Now}
	for _, opt := range opts {
		opt(store)
	}
	return store
}

func WithClock(clock func() time.Time) StoreOption {
	return func(store *Store) {
		if clock != nil {
			store.clock = clock
		}
	}
}

func (s *Store) Freeze(ctx context.Context, req order.FreezeRequest) error {
	if s.db == nil {
		return model.ErrNilDB
	}
	if err := validateFreeze(req); err != nil {
		return err
	}
	amount, err := parsePositiveAmount(req.Amount)
	if err != nil {
		return err
	}

	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		inserted, err := s.insertFreeze(tx, req)
		if err != nil || !inserted {
			return err
		}

		var balance model.Balance
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("user_id = ? AND asset = ?", req.UserID, req.Asset).
			First(&balance).
			Error; err != nil {
			return fmt.Errorf("%w: %w", ErrBalanceUnavailable, err)
		}

		available, err := parseNonNegativeAmount(balance.Available)
		if err != nil {
			return err
		}
		frozen, err := parseNonNegativeAmount(balance.Frozen)
		if err != nil {
			return err
		}
		if available.Cmp(amount) < 0 {
			return fmt.Errorf("%w: available %s < amount %s", ErrInsufficientFunds, available.String(), amount.String())
		}
		beforeAvailable := available.String()
		beforeFrozen := frozen.String()
		available.Sub(available, amount)
		frozen.Add(frozen, amount)
		now := s.clock()
		if err := insertLedger(tx, model.Ledger{
			BusinessKey:     req.IdempotencyKey + ":ledger:freeze",
			UserID:          req.UserID,
			Asset:           req.Asset,
			Type:            string(model.LedgerTypeFreeze),
			Amount:          req.Amount,
			AvailableBefore: beforeAvailable,
			AvailableAfter:  available.String(),
			FrozenBefore:    beforeFrozen,
			FrozenAfter:     frozen.String(),
			ReferenceType:   "ORDER",
			ReferenceID:     fmt.Sprintf("%d", req.OrderID),
			CreatedAt:       now,
		}); err != nil {
			return err
		}

		return tx.Model(&model.Balance{}).
			Where("id = ?", balance.ID).
			Updates(map[string]any{
				"available":  available.String(),
				"frozen":     frozen.String(),
				"updated_at": now,
			}).
			Error
	})
}

func (s *Store) ReleaseFreeze(ctx context.Context, req order.FreezeRequest) error {
	if s.db == nil {
		return model.ErrNilDB
	}
	if err := validateFreeze(req); err != nil {
		return err
	}
	amount, err := parsePositiveAmount(req.Amount)
	if err != nil {
		return err
	}

	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var record model.FundFreeze
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("idempotency_key = ?", req.IdempotencyKey).
			First(&record).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return nil
			}
			return err
		}
		if record.Status == string(model.FundFreezeStatusReleased) {
			return nil
		}
		if record.UserID != req.UserID || record.OrderID != req.OrderID || record.Symbol != req.Symbol || record.Asset != req.Asset || record.Amount != req.Amount {
			return fmt.Errorf("%w: release request does not match frozen record", ErrInvalidFreeze)
		}

		var balance model.Balance
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("user_id = ? AND asset = ?", req.UserID, req.Asset).
			First(&balance).
			Error; err != nil {
			return fmt.Errorf("%w: %w", ErrBalanceUnavailable, err)
		}

		available, err := parseNonNegativeAmount(balance.Available)
		if err != nil {
			return err
		}
		frozen, err := parseNonNegativeAmount(balance.Frozen)
		if err != nil {
			return err
		}
		if frozen.Cmp(amount) < 0 {
			return fmt.Errorf("%w: frozen %s < amount %s", ErrInsufficientFunds, frozen.String(), amount.String())
		}
		beforeAvailable := available.String()
		beforeFrozen := frozen.String()
		available.Add(available, amount)
		frozen.Sub(frozen, amount)

		now := s.clock()
		if err := insertLedger(tx, model.Ledger{
			BusinessKey:     req.IdempotencyKey + ":ledger:release",
			UserID:          req.UserID,
			Asset:           req.Asset,
			Type:            string(model.LedgerTypeRelease),
			Amount:          req.Amount,
			AvailableBefore: beforeAvailable,
			AvailableAfter:  available.String(),
			FrozenBefore:    beforeFrozen,
			FrozenAfter:     frozen.String(),
			ReferenceType:   "ORDER",
			ReferenceID:     fmt.Sprintf("%d", req.OrderID),
			CreatedAt:       now,
		}); err != nil {
			return err
		}
		if err := tx.Model(&model.Balance{}).
			Where("id = ?", balance.ID).
			Updates(map[string]any{
				"available":  available.String(),
				"frozen":     frozen.String(),
				"updated_at": now,
			}).
			Error; err != nil {
			return err
		}

		return tx.Model(&model.FundFreeze{}).
			Where("id = ?", record.ID).
			Updates(map[string]any{
				"status":     string(model.FundFreezeStatusReleased),
				"updated_at": now,
			}).
			Error
	})
}

func (s *Store) ReleaseOrder(ctx context.Context, orderID int64, reason string) error {
	if s.db == nil {
		return model.ErrNilDB
	}
	if orderID <= 0 {
		return fmt.Errorf("%w: order id must be positive", ErrInvalidFreeze)
	}
	if reason == "" {
		reason = "ORDER_STATE_RELEASE"
	}

	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var record model.FundFreeze
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("order_id = ?", orderID).
			First(&record).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return nil
			}
			return err
		}
		if record.Status == string(model.FundFreezeStatusReleased) {
			return nil
		}
		return s.releaseRecord(tx, record, record.IdempotencyKey+":ledger:"+reason)
	})
}

func (s *Store) releaseRecord(tx *gorm.DB, record model.FundFreeze, ledgerKey string) error {
	amount, err := parsePositiveAmount(record.Amount)
	if err != nil {
		return err
	}

	var balance model.Balance
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("user_id = ? AND asset = ?", record.UserID, record.Asset).
		First(&balance).
		Error; err != nil {
		return fmt.Errorf("%w: %w", ErrBalanceUnavailable, err)
	}

	available, err := parseNonNegativeAmount(balance.Available)
	if err != nil {
		return err
	}
	frozen, err := parseNonNegativeAmount(balance.Frozen)
	if err != nil {
		return err
	}
	if frozen.Cmp(amount) < 0 {
		return fmt.Errorf("%w: frozen %s < amount %s", ErrInsufficientFunds, frozen.String(), amount.String())
	}
	beforeAvailable := available.String()
	beforeFrozen := frozen.String()
	available.Add(available, amount)
	frozen.Sub(frozen, amount)

	now := s.clock()
	if err := insertLedger(tx, model.Ledger{
		BusinessKey:     ledgerKey,
		UserID:          record.UserID,
		Asset:           record.Asset,
		Type:            string(model.LedgerTypeRelease),
		Amount:          record.Amount,
		AvailableBefore: beforeAvailable,
		AvailableAfter:  available.String(),
		FrozenBefore:    beforeFrozen,
		FrozenAfter:     frozen.String(),
		ReferenceType:   "ORDER",
		ReferenceID:     fmt.Sprintf("%d", record.OrderID),
		CreatedAt:       now,
	}); err != nil {
		return err
	}
	if err := tx.Model(&model.Balance{}).
		Where("id = ?", balance.ID).
		Updates(map[string]any{
			"available":  available.String(),
			"frozen":     frozen.String(),
			"updated_at": now,
		}).
		Error; err != nil {
		return err
	}

	return tx.Model(&model.FundFreeze{}).
		Where("id = ?", record.ID).
		Updates(map[string]any{
			"status":     string(model.FundFreezeStatusReleased),
			"updated_at": now,
		}).
		Error
}

func insertLedger(tx *gorm.DB, ledger model.Ledger) error {
	return tx.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "business_key"}}, DoNothing: true}).
		Create(&ledger).
		Error
}

func (s *Store) insertFreeze(tx *gorm.DB, req order.FreezeRequest) (bool, error) {
	now := s.clock()
	record := model.FundFreeze{
		IdempotencyKey: req.IdempotencyKey,
		UserID:         req.UserID,
		OrderID:        req.OrderID,
		Symbol:         req.Symbol,
		Asset:          req.Asset,
		Amount:         req.Amount,
		Reason:         "ORDER_FREEZE",
		Status:         string(model.FundFreezeStatusFrozen),
		CreatedAt:      now,
		UpdatedAt:      now,
	}
	result := tx.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "idempotency_key"}}, DoNothing: true}).Create(&record)
	if result.Error != nil {
		return false, result.Error
	}
	return result.RowsAffected == 1, nil
}

func validateFreeze(req order.FreezeRequest) error {
	if req.UserID <= 0 {
		return fmt.Errorf("%w: user id must be positive", ErrInvalidFreeze)
	}
	if req.OrderID <= 0 {
		return fmt.Errorf("%w: order id must be positive", ErrInvalidFreeze)
	}
	if req.Symbol == "" {
		return fmt.Errorf("%w: symbol is required", ErrInvalidFreeze)
	}
	if req.Asset == "" {
		return fmt.Errorf("%w: asset is required", ErrInvalidFreeze)
	}
	if req.IdempotencyKey == "" {
		return fmt.Errorf("%w: idempotency key is required", ErrInvalidFreeze)
	}
	_, err := parsePositiveAmount(req.Amount)
	return err
}

func parsePositiveAmount(value string) (*big.Int, error) {
	amount, err := parseNonNegativeAmount(value)
	if err != nil {
		return nil, err
	}
	if amount.Sign() <= 0 {
		return nil, fmt.Errorf("%w: %q", ErrInvalidAmount, value)
	}
	return amount, nil
}

func parseNonNegativeAmount(value string) (*big.Int, error) {
	if value == "" {
		return nil, fmt.Errorf("%w: amount is required", ErrInvalidAmount)
	}
	amount, ok := new(big.Int).SetString(value, 10)
	if !ok || amount.Sign() < 0 {
		return nil, fmt.Errorf("%w: %q", ErrInvalidAmount, value)
	}
	return amount, nil
}
