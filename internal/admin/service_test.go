package admin

import (
	"context"
	"errors"
	"testing"

	"github.com/summer/quick_match/internal/matchcore"
	"github.com/summer/quick_match/internal/reconcile"
	symbolrules "github.com/summer/quick_match/internal/symbol"
)

type fakeAuth bool

func (a fakeAuth) Allow(context.Context, string) bool { return bool(a) }

type fakeAudit struct{ actions []string }

func (a *fakeAudit) Record(_ context.Context, actor string, action string) error {
	a.actions = append(a.actions, actor+":"+action)
	return nil
}

type fakeSymbols struct {
	rule   symbolrules.Symbol
	status symbolrules.Status
}

func (s *fakeSymbols) GetSymbol(context.Context, string) (symbolrules.Symbol, error) {
	return s.rule, nil
}

func (s *fakeSymbols) SetStatus(_ context.Context, _ string, status symbolrules.Status) error {
	s.status = status
	return nil
}

type fakeBooks struct{}

func (fakeBooks) OrderBookSnapshot(int) matchcore.BookSnapshot {
	return matchcore.BookSnapshot{Symbol: "BTC-USDT"}
}

type fakeReconciler struct{}

func (fakeReconciler) ReconcileSymbolSettlements(context.Context, string) (reconcile.Report, error) {
	return reconcile.Report{}, nil
}

func TestServiceRequiresAuthorization(t *testing.T) {
	_, err := NewService(fakeAuth(false), nil, nil, nil, nil).OrderBook(context.Background(), "ops", 10)
	if !errors.Is(err, ErrUnauthorized) {
		t.Fatalf("OrderBook() error = %v, want ErrUnauthorized", err)
	}
}

func TestServiceSetSymbolStatusAudits(t *testing.T) {
	audit := &fakeAudit{}
	symbols := &fakeSymbols{}
	service := NewService(fakeAuth(true), audit, symbols, fakeBooks{}, fakeReconciler{})
	if err := service.SetSymbolStatus(context.Background(), "ops", "BTC-USDT", symbolrules.StatusHalted); err != nil {
		t.Fatalf("SetSymbolStatus() error = %v", err)
	}
	if symbols.status != symbolrules.StatusHalted || len(audit.actions) != 1 {
		t.Fatalf("status=%s audit=%+v", symbols.status, audit.actions)
	}
}

func TestServiceOrderBookAndReconcile(t *testing.T) {
	service := NewService(fakeAuth(true), nil, nil, fakeBooks{}, fakeReconciler{})
	book, err := service.OrderBook(context.Background(), "ops", 10)
	if err != nil {
		t.Fatalf("OrderBook() error = %v", err)
	}
	if book.Symbol != "BTC-USDT" {
		t.Fatalf("book = %+v", book)
	}
	if _, err := service.Reconcile(context.Background(), "ops", "BTC-USDT"); err != nil {
		t.Fatalf("Reconcile() error = %v", err)
	}
}
