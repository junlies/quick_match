package model

import "time"

type SymbolAssignment struct {
	ID            uint      `gorm:"primaryKey;column:id"`
	Symbol        string    `gorm:"column:symbol;size:32;not null;uniqueIndex:idx_symbol_assignments_symbol"`
	OwnerInstance string    `gorm:"column:owner_instance;size:128;not null;index:idx_symbol_assignments_owner"`
	LeaseUntil    time.Time `gorm:"column:lease_until;not null;index:idx_symbol_assignments_lease_until"`
	Version       int64     `gorm:"column:version;not null"`
	CreatedAt     time.Time `gorm:"column:created_at;not null"`
	UpdatedAt     time.Time `gorm:"column:updated_at;not null"`
}

func (SymbolAssignment) TableName() string {
	return "symbol_assignments"
}
