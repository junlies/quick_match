package model

import (
	"time"

	"gorm.io/gorm"
)

type OutboxStatus string

const (
	OutboxStatusPending    OutboxStatus = "PENDING"
	OutboxStatusProcessing OutboxStatus = "PROCESSING"
	OutboxStatusSucceeded  OutboxStatus = "SUCCEEDED"
	OutboxStatusFailed     OutboxStatus = "FAILED"
)

type MatchResultOutbox struct {
	ID          uint       `gorm:"primaryKey;column:id"`
	DealID      int64      `gorm:"column:deal_id;not null;uniqueIndex:idx_match_result_outboxes_deal_id"`
	Sequence    int64      `gorm:"column:sequence;not null;index:idx_match_result_outboxes_symbol_sequence,priority:2"`
	Symbol      string     `gorm:"column:symbol;size:32;not null;index:idx_match_result_outboxes_status_retry,priority:3;index:idx_match_result_outboxes_symbol_sequence,priority:1"`
	Payload     string     `gorm:"column:payload;type:text;not null"`
	Status      string     `gorm:"column:status;size:24;not null;index:idx_match_result_outboxes_status_retry,priority:1"`
	Attempts    int        `gorm:"column:attempts;not null;index:idx_match_result_outboxes_status_retry,priority:2"`
	NextRetryAt *time.Time `gorm:"column:next_retry_at;index:idx_match_result_outboxes_status_retry,priority:4"`
	LastError   string     `gorm:"column:last_error;type:text"`
	CreatedAt   time.Time  `gorm:"column:created_at;not null"`
	UpdatedAt   time.Time  `gorm:"column:updated_at;not null"`
}

func (MatchResultOutbox) TableName() string {
	return "match_result_outboxes"
}

func CanTransitionOutboxStatus(from, to OutboxStatus) bool {
	switch from {
	case OutboxStatusPending:
		return to == OutboxStatusProcessing
	case OutboxStatusProcessing:
		return to == OutboxStatusSucceeded || to == OutboxStatusFailed
	case OutboxStatusFailed:
		return to == OutboxStatusProcessing
	default:
		return false
	}
}

func ScopeRetryableOutbox(now time.Time, maxAttempts int) func(*gorm.DB) *gorm.DB {
	statuses := []string{string(OutboxStatusPending), string(OutboxStatusFailed)}
	return func(db *gorm.DB) *gorm.DB {
		return db.
			Where("status IN ?", statuses).
			Where("attempts < ?", maxAttempts).
			Where("next_retry_at IS NULL OR next_retry_at <= ?", now).
			Order("created_at ASC").
			Order("id ASC")
	}
}
