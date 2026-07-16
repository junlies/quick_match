package settlepersist

import (
	"context"
	"errors"
	"fmt"
	"math/big"
	"time"

	"github.com/summer/quick_match/internal/settle"
	"github.com/summer/quick_match/model"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var (
	ErrInvalidPlan         = errors.New("invalid settlement plan")
	ErrInvalidAmount       = errors.New("invalid amount")
	ErrInsufficientBalance = errors.New("insufficient balance")
	ErrOrderOwnerNotFound  = errors.New("order owner not found")
)

type OrderOwnerProvider interface {
	UserIDForOrder(context.Context, int64) (int64, error)
}

type StoreOption func(*Store)

type Store struct {
	db            *gorm.DB
	ownerProvider OrderOwnerProvider
	clock         func() time.Time
}

func NewStore(db *gorm.DB, ownerProvider OrderOwnerProvider, opts ...StoreOption) *Store {
	store := &Store{
		db:            db,
		ownerProvider: ownerProvider,
		clock:         time.Now,
	}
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

func (s *Store) ApplyPlan(ctx context.Context, plan settle.Plan) error {
	if s.db == nil {
		return model.ErrNilDB
	}
	if s.ownerProvider == nil {
		return fmt.Errorf("%w: owner provider is nil", ErrOrderOwnerNotFound)
	}
	if err := validatePlan(plan); err != nil {
		return err
	}

	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		inserted, err := s.markProcessed(tx, plan)
		if err != nil || !inserted {
			return err
		}

		for _, mutation := range plan.Mutations {
			userID, err := s.ownerProvider.UserIDForOrder(ctx, mutation.OrderID)
			if err != nil {
				return fmt.Errorf("%w: %w", ErrOrderOwnerNotFound, err)
			}
			if err := applyMutation(tx, userID, plan.DealID, mutation, s.clock()); err != nil {
				return err
			}
		}
		for _, fee := range plan.Fees {
			userID, err := s.ownerProvider.UserIDForOrder(ctx, fee.OrderID)
			if err != nil {
				return fmt.Errorf("%w: %w", ErrOrderOwnerNotFound, err)
			}
			if err := persistFee(tx, userID, fee, s.clock()); err != nil {
				return err
			}
		}

		return nil
	})
}

func (s *Store) markProcessed(tx *gorm.DB, plan settle.Plan) (bool, error) {
	processed := model.ProcessedSettlement{
		DealID:    plan.DealID,
		Symbol:    plan.Symbol,
		CreatedAt: s.clock(),
	}
	result := tx.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "deal_id"}}, DoNothing: true}).Create(&processed)
	if result.Error != nil {
		return false, result.Error
	}
	return result.RowsAffected == 1, nil
}

func applyMutation(tx *gorm.DB, userID int64, dealID int64, mutation settle.BalanceMutation, now time.Time) error {
	amount, err := parsePositiveAmount(mutation.Amount)
	if err != nil {
		return err
	}

	balance, err := loadBalance(tx, userID, mutation.Asset, mutation.Type == settle.MutationCreditAvailable, now)
	if err != nil {
		return err
	}

	available, err := parseAmount(balance.Available)
	if err != nil {
		return err
	}
	frozen, err := parseAmount(balance.Frozen)
	if err != nil {
		return err
	}

	switch mutation.Type {
	case settle.MutationReleaseFrozen:
		if frozen.Cmp(amount) < 0 {
			return fmt.Errorf("%w: frozen %s < amount %s", ErrInsufficientBalance, frozen.String(), amount.String())
		}
		frozen.Sub(frozen, amount)
		available.Add(available, amount)
	case settle.MutationDebitAvailable:
		if available.Cmp(amount) < 0 {
			return fmt.Errorf("%w: available %s < amount %s", ErrInsufficientBalance, available.String(), amount.String())
		}
		available.Sub(available, amount)
	case settle.MutationCreditAvailable:
		available.Add(available, amount)
	default:
		return fmt.Errorf("%w: unsupported mutation type %s", ErrInvalidPlan, mutation.Type)
	}
	if err := insertLedger(tx, model.Ledger{
		BusinessKey:     fmt.Sprintf("settlement:%d:order:%d:%s:%s", dealID, mutation.OrderID, mutation.Asset, mutation.Type),
		UserID:          userID,
		Asset:           mutation.Asset,
		Type:            ledgerTypeForMutation(mutation.Type),
		Amount:          mutation.Amount,
		AvailableBefore: balance.Available,
		AvailableAfter:  available.String(),
		FrozenBefore:    balance.Frozen,
		FrozenAfter:     frozen.String(),
		ReferenceType:   "DEAL",
		ReferenceID:     fmt.Sprintf("%d", dealID),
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
}

func ledgerTypeForMutation(mutationType settle.MutationType) string {
	switch mutationType {
	case settle.MutationReleaseFrozen:
		return string(model.LedgerTypeRelease)
	case settle.MutationDebitAvailable:
		return string(model.LedgerTypeDebit)
	case settle.MutationCreditAvailable:
		return string(model.LedgerTypeCredit)
	default:
		return string(mutationType)
	}
}

func loadBalance(tx *gorm.DB, userID int64, asset string, createIfMissing bool, now time.Time) (model.Balance, error) {
	var balance model.Balance
	err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("user_id = ? AND asset = ?", userID, asset).
		First(&balance).
		Error
	if err == nil {
		return balance, nil
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) || !createIfMissing {
		return model.Balance{}, err
	}

	balance = model.Balance{
		UserID:    userID,
		Asset:     asset,
		Available: "0",
		Frozen:    "0",
		CreatedAt: now,
		UpdatedAt: now,
	}
	if err := tx.Create(&balance).Error; err != nil {
		return model.Balance{}, err
	}
	return balance, nil
}

func validatePlan(plan settle.Plan) error {
	if plan.DealID <= 0 {
		return fmt.Errorf("%w: deal id must be positive", ErrInvalidPlan)
	}
	if plan.Symbol == "" {
		return fmt.Errorf("%w: symbol is required", ErrInvalidPlan)
	}
	if len(plan.Mutations) == 0 {
		return fmt.Errorf("%w: mutations are required", ErrInvalidPlan)
	}
	for _, mutation := range plan.Mutations {
		if mutation.OrderID <= 0 {
			return fmt.Errorf("%w: mutation order id must be positive", ErrInvalidPlan)
		}
		if mutation.Asset == "" {
			return fmt.Errorf("%w: mutation asset is required", ErrInvalidPlan)
		}
		if _, err := parsePositiveAmount(mutation.Amount); err != nil {
			return err
		}
	}
	for _, fee := range plan.Fees {
		if fee.DealID != plan.DealID {
			return fmt.Errorf("%w: fee deal id mismatch", ErrInvalidPlan)
		}
		if fee.OrderID <= 0 {
			return fmt.Errorf("%w: fee order id must be positive", ErrInvalidPlan)
		}
		if fee.Symbol != plan.Symbol {
			return fmt.Errorf("%w: fee symbol mismatch", ErrInvalidPlan)
		}
		if fee.Role == "" {
			return fmt.Errorf("%w: fee role is required", ErrInvalidPlan)
		}
		if fee.Asset == "" {
			return fmt.Errorf("%w: fee asset is required", ErrInvalidPlan)
		}
		if _, err := parseAmount(fee.Amount); err != nil {
			return err
		}
		if _, err := parseAmount(fee.RebateAmount); err != nil {
			return err
		}
	}
	return nil
}

func persistFee(tx *gorm.DB, userID int64, fee settle.FeeLine, now time.Time) error {
	record := model.FeeRecord{
		DealID:       fee.DealID,
		OrderID:      fee.OrderID,
		UserID:       userID,
		Symbol:       fee.Symbol,
		Role:         string(fee.Role),
		UserTier:     fee.UserTier,
		Asset:        fee.Asset,
		Amount:       fee.Amount,
		RebateAmount: fee.RebateAmount,
		CreatedAt:    now,
	}
	if err := tx.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "deal_id"}, {Name: "order_id"}, {Name: "role"}}, DoNothing: true}).
		Create(&record).
		Error; err != nil {
		return err
	}
	if fee.Amount != "0" {
		if err := insertLedger(tx, model.Ledger{
			BusinessKey:     fmt.Sprintf("fee:%d:order:%d:%s:fee", fee.DealID, fee.OrderID, fee.Role),
			UserID:          userID,
			Asset:           fee.Asset,
			Type:            string(model.LedgerTypeFee),
			Amount:          fee.Amount,
			AvailableBefore: "0",
			AvailableAfter:  "0",
			FrozenBefore:    "0",
			FrozenAfter:     "0",
			ReferenceType:   "DEAL",
			ReferenceID:     fmt.Sprintf("%d", fee.DealID),
			CreatedAt:       now,
		}); err != nil {
			return err
		}
	}
	if fee.RebateAmount != "0" {
		if err := insertLedger(tx, model.Ledger{
			BusinessKey:     fmt.Sprintf("fee:%d:order:%d:%s:rebate", fee.DealID, fee.OrderID, fee.Role),
			UserID:          userID,
			Asset:           fee.Asset,
			Type:            string(model.LedgerTypeRebate),
			Amount:          fee.RebateAmount,
			AvailableBefore: "0",
			AvailableAfter:  "0",
			FrozenBefore:    "0",
			FrozenAfter:     "0",
			ReferenceType:   "DEAL",
			ReferenceID:     fmt.Sprintf("%d", fee.DealID),
			CreatedAt:       now,
		}); err != nil {
			return err
		}
	}
	return nil
}

func insertLedger(tx *gorm.DB, ledger model.Ledger) error {
	return tx.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "business_key"}}, DoNothing: true}).
		Create(&ledger).
		Error
}

func parsePositiveAmount(value string) (*big.Int, error) {
	amount, err := parseAmount(value)
	if err != nil {
		return nil, err
	}
	if amount.Sign() <= 0 {
		return nil, fmt.Errorf("%w: amount must be positive", ErrInvalidAmount)
	}
	return amount, nil
}

func parseAmount(value string) (*big.Int, error) {
	if value == "" {
		return nil, fmt.Errorf("%w: amount is required", ErrInvalidAmount)
	}
	amount, ok := new(big.Int).SetString(value, 10)
	if !ok || amount.Sign() < 0 {
		return nil, fmt.Errorf("%w: %q", ErrInvalidAmount, value)
	}
	return amount, nil
}
