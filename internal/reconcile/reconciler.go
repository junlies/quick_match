package reconcile

import (
	"context"
	"errors"
	"fmt"
	"math/big"
	"strings"

	"github.com/summer/quick_match/model"
	"gorm.io/gorm"
)

var ErrInvalidReconciler = errors.New("invalid reconciler")

type Discrepancy struct {
	Scope    string
	Key      string
	Expected string
	Actual   string
	Reason   string
}

type Report struct {
	Discrepancies []Discrepancy
}

func (r Report) OK() bool {
	return len(r.Discrepancies) == 0
}

func (r Report) Table() string {
	if len(r.Discrepancies) == 0 {
		return "scope | key | expected | actual | reason\n"
	}
	var builder strings.Builder
	builder.WriteString("scope | key | expected | actual | reason\n")
	for _, d := range r.Discrepancies {
		builder.WriteString(d.Scope)
		builder.WriteString(" | ")
		builder.WriteString(d.Key)
		builder.WriteString(" | ")
		builder.WriteString(d.Expected)
		builder.WriteString(" | ")
		builder.WriteString(d.Actual)
		builder.WriteString(" | ")
		builder.WriteString(d.Reason)
		builder.WriteString("\n")
	}
	return builder.String()
}

type Reconciler struct {
	db *gorm.DB
}

func New(db *gorm.DB) *Reconciler {
	return &Reconciler{db: db}
}

func (r *Reconciler) ReconcileUserAsset(ctx context.Context, userID int64, asset string) (Report, error) {
	if r.db == nil {
		return Report{}, model.ErrNilDB
	}
	if userID <= 0 || asset == "" {
		return Report{}, fmt.Errorf("%w: user id and asset are required", ErrInvalidReconciler)
	}

	var balance model.Balance
	if err := r.db.WithContext(ctx).First(&balance, "user_id = ? AND asset = ?", userID, asset).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return Report{Discrepancies: []Discrepancy{{
				Scope:    "user_asset",
				Key:      userAssetKey(userID, asset),
				Expected: "balance row",
				Actual:   "missing",
				Reason:   "balance_missing",
			}}}, nil
		}
		return Report{}, err
	}

	var ledger model.Ledger
	if err := r.db.WithContext(ctx).
		Where("user_id = ? AND asset = ?", userID, asset).
		Order("created_at DESC").
		Order("id DESC").
		First(&ledger).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			if balance.Available == "0" && balance.Frozen == "0" {
				return Report{}, nil
			}
			return Report{Discrepancies: []Discrepancy{{
				Scope:    "user_asset",
				Key:      userAssetKey(userID, asset),
				Expected: "ledger",
				Actual:   fmt.Sprintf("available=%s,frozen=%s", balance.Available, balance.Frozen),
				Reason:   "ledger_missing",
			}}}, nil
		}
		return Report{}, err
	}

	var report Report
	if balance.Available != ledger.AvailableAfter {
		report.Discrepancies = append(report.Discrepancies, Discrepancy{
			Scope:    "user_asset",
			Key:      userAssetKey(userID, asset) + ":available",
			Expected: ledger.AvailableAfter,
			Actual:   balance.Available,
			Reason:   "available_mismatch",
		})
	}
	if balance.Frozen != ledger.FrozenAfter {
		report.Discrepancies = append(report.Discrepancies, Discrepancy{
			Scope:    "user_asset",
			Key:      userAssetKey(userID, asset) + ":frozen",
			Expected: ledger.FrozenAfter,
			Actual:   balance.Frozen,
			Reason:   "frozen_mismatch",
		})
	}
	return report, nil
}

func (r *Reconciler) ReconcileSymbolSettlements(ctx context.Context, symbol string) (Report, error) {
	if r.db == nil {
		return Report{}, model.ErrNilDB
	}
	if symbol == "" {
		return Report{}, fmt.Errorf("%w: symbol is required", ErrInvalidReconciler)
	}

	var deals []model.Deal
	if err := r.db.WithContext(ctx).Find(&deals, "symbol = ?", symbol).Error; err != nil {
		return Report{}, err
	}
	var report Report
	for _, deal := range deals {
		var count int64
		if err := r.db.WithContext(ctx).Model(&model.ProcessedSettlement{}).Where("deal_id = ?", deal.ID).Count(&count).Error; err != nil {
			return Report{}, err
		}
		if count == 0 {
			report.Discrepancies = append(report.Discrepancies, Discrepancy{
				Scope:    "symbol_settlement",
				Key:      fmt.Sprintf("%s:deal:%d", symbol, deal.ID),
				Expected: "processed_settlement",
				Actual:   "missing",
				Reason:   "deal_not_settled",
			})
		}
	}

	var processed []model.ProcessedSettlement
	if err := r.db.WithContext(ctx).Find(&processed, "symbol = ?", symbol).Error; err != nil {
		return Report{}, err
	}
	for _, settlement := range processed {
		var count int64
		if err := r.db.WithContext(ctx).Model(&model.Deal{}).Where("id = ? AND symbol = ?", settlement.DealID, symbol).Count(&count).Error; err != nil {
			return Report{}, err
		}
		if count == 0 {
			report.Discrepancies = append(report.Discrepancies, Discrepancy{
				Scope:    "symbol_settlement",
				Key:      fmt.Sprintf("%s:settlement:%d", symbol, settlement.DealID),
				Expected: "deal",
				Actual:   "missing",
				Reason:   "settlement_without_deal",
			})
		}
	}
	return report, nil
}

func (r *Reconciler) ReconcileFrozenOpenOrders(ctx context.Context, symbol string) (Report, error) {
	if r.db == nil {
		return Report{}, model.ErrNilDB
	}
	if symbol == "" {
		return Report{}, fmt.Errorf("%w: symbol is required", ErrInvalidReconciler)
	}

	var rule model.Symbol
	if err := r.db.WithContext(ctx).First(&rule, "code = ?", symbol).Error; err != nil {
		return Report{}, err
	}
	var orders []model.Order
	if err := r.db.WithContext(ctx).Scopes(model.ScopeOpenOrders(symbol)).Find(&orders).Error; err != nil {
		return Report{}, err
	}

	expectedByUserAsset := map[string]*big.Int{}
	var report Report
	for _, order := range orders {
		asset, expected := expectedFreeze(rule, order)
		key := fmt.Sprintf("order:%d", order.ID)
		expectedByUserAsset[userAssetKey(order.UserID, asset)] = add(expectedByUserAsset[userAssetKey(order.UserID, asset)], expected)

		var freeze model.FundFreeze
		if err := r.db.WithContext(ctx).First(&freeze, "order_id = ?", order.ID).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				report.Discrepancies = append(report.Discrepancies, Discrepancy{Scope: "frozen_open_order", Key: key, Expected: expected.String(), Actual: "missing", Reason: "freeze_missing"})
				continue
			}
			return Report{}, err
		}
		if freeze.Status != string(model.FundFreezeStatusFrozen) || freeze.Asset != asset || freeze.Amount != expected.String() {
			report.Discrepancies = append(report.Discrepancies, Discrepancy{
				Scope:    "frozen_open_order",
				Key:      key,
				Expected: fmt.Sprintf("asset=%s,amount=%s,status=%s", asset, expected.String(), model.FundFreezeStatusFrozen),
				Actual:   fmt.Sprintf("asset=%s,amount=%s,status=%s", freeze.Asset, freeze.Amount, freeze.Status),
				Reason:   "freeze_mismatch",
			})
		}
	}

	for key, expected := range expectedByUserAsset {
		userID, asset := splitUserAssetKey(key)
		var balance model.Balance
		if err := r.db.WithContext(ctx).First(&balance, "user_id = ? AND asset = ?", userID, asset).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				report.Discrepancies = append(report.Discrepancies, Discrepancy{Scope: "frozen_balance", Key: key, Expected: expected.String(), Actual: "missing", Reason: "balance_missing"})
				continue
			}
			return Report{}, err
		}
		if balance.Frozen != expected.String() {
			report.Discrepancies = append(report.Discrepancies, Discrepancy{Scope: "frozen_balance", Key: key, Expected: expected.String(), Actual: balance.Frozen, Reason: "frozen_balance_mismatch"})
		}
	}
	return report, nil
}

func expectedFreeze(rule model.Symbol, order model.Order) (string, *big.Int) {
	if order.Side == "BUY" {
		return rule.QuoteAsset, new(big.Int).Mul(big.NewInt(order.Price), big.NewInt(order.RemainingQty))
	}
	return rule.BaseAsset, big.NewInt(order.RemainingQty)
}

func add(current *big.Int, amount *big.Int) *big.Int {
	if current == nil {
		return new(big.Int).Set(amount)
	}
	return current.Add(current, amount)
}

func userAssetKey(userID int64, asset string) string {
	return fmt.Sprintf("user:%d:asset:%s", userID, asset)
}

func splitUserAssetKey(key string) (int64, string) {
	var userID int64
	var asset string
	_, _ = fmt.Sscanf(key, "user:%d:asset:%s", &userID, &asset)
	return userID, asset
}
