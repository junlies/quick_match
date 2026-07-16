package model

import (
	"time"

	"gorm.io/gorm"
)

type OrderStateEvent struct {
	ID                  uint      `gorm:"primaryKey;column:id"`
	EventID             string    `gorm:"column:event_id;size:128;not null;uniqueIndex:idx_order_state_events_event_id"`
	EventType           string    `gorm:"column:event_type;size:32;not null;index:idx_order_state_events_symbol_order,priority:3"`
	Sequence            int64     `gorm:"column:sequence;not null;index:idx_order_state_events_symbol_sequence,priority:2"`
	Symbol              string    `gorm:"column:symbol;size:32;not null;index:idx_order_state_events_symbol_order,priority:1;index:idx_order_state_events_symbol_sequence,priority:1"`
	OrderID             int64     `gorm:"column:order_id;not null;index:idx_order_state_events_symbol_order,priority:2"`
	UserID              int64     `gorm:"column:user_id;not null;index:idx_order_state_events_user_id"`
	AccountGroupID      int64     `gorm:"column:account_group_id;not null;default:0"`
	CounterOrderID      int64     `gorm:"column:counter_order_id;not null;default:0"`
	Status              string    `gorm:"column:status;size:24;not null"`
	Reason              string    `gorm:"column:reason;size:64;not null"`
	SelfTradePrevention string    `gorm:"column:self_trade_prevention;size:24;not null;default:''"`
	Payload             string    `gorm:"column:payload;type:text;not null"`
	CreatedAt           time.Time `gorm:"column:created_at;not null"`
}

func (OrderStateEvent) TableName() string {
	return "order_state_events"
}

type OrderEventOutbox struct {
	ID          uint       `gorm:"primaryKey;column:id"`
	EventID     string     `gorm:"column:event_id;size:128;not null;uniqueIndex:idx_order_event_outboxes_event_id"`
	Sequence    int64      `gorm:"column:sequence;not null;index:idx_order_event_outboxes_symbol_sequence,priority:2"`
	Symbol      string     `gorm:"column:symbol;size:32;not null;index:idx_order_event_outboxes_status_retry,priority:3;index:idx_order_event_outboxes_symbol_sequence,priority:1"`
	Payload     string     `gorm:"column:payload;type:text;not null"`
	Status      string     `gorm:"column:status;size:24;not null;index:idx_order_event_outboxes_status_retry,priority:1"`
	Attempts    int        `gorm:"column:attempts;not null;index:idx_order_event_outboxes_status_retry,priority:2"`
	NextRetryAt *time.Time `gorm:"column:next_retry_at;index:idx_order_event_outboxes_status_retry,priority:4"`
	LastError   string     `gorm:"column:last_error;type:text"`
	CreatedAt   time.Time  `gorm:"column:created_at;not null"`
	UpdatedAt   time.Time  `gorm:"column:updated_at;not null"`
}

func (OrderEventOutbox) TableName() string {
	return "order_event_outboxes"
}

func ScopeRetryableOrderEventOutbox(now time.Time, maxAttempts int) func(*gorm.DB) *gorm.DB {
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
