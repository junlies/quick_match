package model

import "time"

type LedgerType string

const (
	LedgerTypeFreeze  LedgerType = "FREEZE"
	LedgerTypeRelease LedgerType = "RELEASE"
	LedgerTypeDebit   LedgerType = "DEBIT"
	LedgerTypeCredit  LedgerType = "CREDIT"
	LedgerTypeFee     LedgerType = "FEE"
	LedgerTypeRebate  LedgerType = "REBATE"
)

type Ledger struct {
	ID              uint      `gorm:"primaryKey;column:id"`
	BusinessKey     string    `gorm:"column:business_key;size:160;not null;uniqueIndex:idx_ledgers_business_key"`
	UserID          int64     `gorm:"column:user_id;not null;index:idx_ledgers_user_asset"`
	Asset           string    `gorm:"column:asset;size:32;not null;index:idx_ledgers_user_asset"`
	Type            string    `gorm:"column:type;size:32;not null;index:idx_ledgers_type"`
	Amount          string    `gorm:"column:amount;type:text;not null"`
	AvailableBefore string    `gorm:"column:available_before;type:text;not null"`
	AvailableAfter  string    `gorm:"column:available_after;type:text;not null"`
	FrozenBefore    string    `gorm:"column:frozen_before;type:text;not null"`
	FrozenAfter     string    `gorm:"column:frozen_after;type:text;not null"`
	ReferenceType   string    `gorm:"column:reference_type;size:32;not null;index:idx_ledgers_reference"`
	ReferenceID     string    `gorm:"column:reference_id;size:80;not null;index:idx_ledgers_reference"`
	CreatedAt       time.Time `gorm:"column:created_at;not null"`
}

func (Ledger) TableName() string {
	return "ledgers"
}
