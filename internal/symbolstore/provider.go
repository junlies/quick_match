package symbolstore

import (
	"context"
	"errors"

	"github.com/summer/quick_match/internal/order"
	symbolrules "github.com/summer/quick_match/internal/symbol"
	"github.com/summer/quick_match/model"
	"gorm.io/gorm"
)

type Provider struct {
	db *gorm.DB
}

func NewProvider(db *gorm.DB) *Provider {
	return &Provider{db: db}
}

func (p *Provider) GetSymbol(ctx context.Context, code string) (symbolrules.Symbol, error) {
	if p.db == nil {
		return symbolrules.Symbol{}, model.ErrNilDB
	}

	var saved model.Symbol
	err := p.db.WithContext(ctx).First(&saved, "code = ?", code).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return symbolrules.Symbol{}, order.ErrSymbolUnavailable
	}
	if err != nil {
		return symbolrules.Symbol{}, err
	}

	return saved.ToRule()
}
