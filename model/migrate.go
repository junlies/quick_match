package model

import (
	"errors"

	"gorm.io/gorm"
)

var ErrNilDB = errors.New("nil database")

func AutoMigrate(db *gorm.DB) error {
	if db == nil {
		return ErrNilDB
	}

	return db.AutoMigrate(&Symbol{}, &SymbolAssignment{}, &Balance{}, &Ledger{}, &FundFreeze{}, &RiskDecisionAudit{}, &AuditLog{}, &ClientRequest{}, &Order{}, &Deal{}, &FeeSchedule{}, &FeeRecord{}, &OrderStateEvent{}, &MatchResultOutbox{}, &OrderEventOutbox{}, &OrderBookSnapshot{}, &Checkpoint{}, &DeadLetter{}, &ProcessedSettlement{})
}
