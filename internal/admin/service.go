package admin

import (
	"context"
	"errors"
	"fmt"

	"github.com/summer/quick_match/internal/matchcore"
	"github.com/summer/quick_match/internal/reconcile"
	symbolrules "github.com/summer/quick_match/internal/symbol"
)

var (
	ErrUnauthorized = errors.New("unauthorized admin operation")
	ErrInvalidAdmin = errors.New("invalid admin service")
)

type Authorizer interface {
	Allow(context.Context, string) bool
}

type AuditLogger interface {
	Record(context.Context, string, string) error
}

type SymbolAdmin interface {
	GetSymbol(context.Context, string) (symbolrules.Symbol, error)
	SetStatus(context.Context, string, symbolrules.Status) error
}

type BookProvider interface {
	OrderBookSnapshot(depth int) matchcore.BookSnapshot
}

type Reconciler interface {
	ReconcileSymbolSettlements(context.Context, string) (reconcile.Report, error)
}

type Service struct {
	auth       Authorizer
	audit      AuditLogger
	symbols    SymbolAdmin
	books      BookProvider
	reconciler Reconciler
}

func NewService(auth Authorizer, audit AuditLogger, symbols SymbolAdmin, books BookProvider, reconciler Reconciler) *Service {
	return &Service{auth: auth, audit: audit, symbols: symbols, books: books, reconciler: reconciler}
}

func (s *Service) SymbolStatus(ctx context.Context, actor string, symbol string) (symbolrules.Symbol, error) {
	if err := s.authorize(ctx, actor, "symbol_status"); err != nil {
		return symbolrules.Symbol{}, err
	}
	if s.symbols == nil {
		return symbolrules.Symbol{}, fmt.Errorf("%w: symbol admin is nil", ErrInvalidAdmin)
	}
	return s.symbols.GetSymbol(ctx, symbol)
}

func (s *Service) SetSymbolStatus(ctx context.Context, actor string, symbol string, status symbolrules.Status) error {
	if err := s.authorize(ctx, actor, "set_symbol_status"); err != nil {
		return err
	}
	if s.symbols == nil {
		return fmt.Errorf("%w: symbol admin is nil", ErrInvalidAdmin)
	}
	if err := s.symbols.SetStatus(ctx, symbol, status); err != nil {
		return err
	}
	return s.auditRecord(ctx, actor, "set_symbol_status")
}

func (s *Service) OrderBook(ctx context.Context, actor string, depth int) (matchcore.BookSnapshot, error) {
	if err := s.authorize(ctx, actor, "order_book"); err != nil {
		return matchcore.BookSnapshot{}, err
	}
	if s.books == nil {
		return matchcore.BookSnapshot{}, fmt.Errorf("%w: book provider is nil", ErrInvalidAdmin)
	}
	return s.books.OrderBookSnapshot(depth), nil
}

func (s *Service) Reconcile(ctx context.Context, actor string, symbol string) (reconcile.Report, error) {
	if err := s.authorize(ctx, actor, "reconcile"); err != nil {
		return reconcile.Report{}, err
	}
	if s.reconciler == nil {
		return reconcile.Report{}, fmt.Errorf("%w: reconciler is nil", ErrInvalidAdmin)
	}
	report, err := s.reconciler.ReconcileSymbolSettlements(ctx, symbol)
	if err != nil {
		return reconcile.Report{}, err
	}
	return report, s.auditRecord(ctx, actor, "reconcile")
}

func (s *Service) authorize(ctx context.Context, actor string, action string) error {
	if s.auth == nil || !s.auth.Allow(ctx, action) {
		return ErrUnauthorized
	}
	return nil
}

func (s *Service) auditRecord(ctx context.Context, actor string, action string) error {
	if s.audit == nil {
		return nil
	}
	return s.audit.Record(ctx, actor, action)
}
