package model

import "time"

type RiskDecisionAudit struct {
	ID             uint      `gorm:"primaryKey;column:id"`
	OrderID        int64     `gorm:"column:order_id;not null;index:idx_risk_decision_audits_order_id"`
	UserID         int64     `gorm:"column:user_id;not null;index:idx_risk_decision_audits_user_id"`
	AccountGroupID int64     `gorm:"column:account_group_id;not null;default:0"`
	Symbol         string    `gorm:"column:symbol;size:32;not null;index:idx_risk_decision_audits_symbol"`
	Reason         string    `gorm:"column:reason;size:64;not null;index:idx_risk_decision_audits_reason"`
	CreatedAt      time.Time `gorm:"column:created_at;not null"`
}

func (RiskDecisionAudit) TableName() string {
	return "risk_decision_audits"
}
