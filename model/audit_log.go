package model

import "time"

type AuditLog struct {
	ID             uint      `gorm:"primaryKey;column:id"`
	TraceID        string    `gorm:"column:trace_id;size:128;not null;index:idx_audit_logs_trace_id"`
	ActorID        string    `gorm:"column:actor_id;size:128;not null;index:idx_audit_logs_actor_id"`
	Action         string    `gorm:"column:action;size:64;not null;index:idx_audit_logs_action"`
	Symbol         string    `gorm:"column:symbol;size:32;not null;index:idx_audit_logs_symbol"`
	OrderID        int64     `gorm:"column:order_id;not null;default:0;index:idx_audit_logs_order_id"`
	DealID         int64     `gorm:"column:deal_id;not null;default:0;index:idx_audit_logs_deal_id"`
	UserID         int64     `gorm:"column:user_id;not null;default:0;index:idx_audit_logs_user_id"`
	RequestSummary string    `gorm:"column:request_summary;type:text;not null"`
	Result         string    `gorm:"column:result;size:64;not null"`
	Reason         string    `gorm:"column:reason;size:128;not null"`
	CreatedAt      time.Time `gorm:"column:created_at;not null"`
}

func (AuditLog) TableName() string {
	return "audit_logs"
}
