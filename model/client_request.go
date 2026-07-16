package model

import "time"

type ClientRequest struct {
	ID              uint      `gorm:"primaryKey;column:id"`
	UserID          int64     `gorm:"column:user_id;not null;uniqueIndex:idx_client_requests_user_action_id,priority:1"`
	Action          string    `gorm:"column:action;size:32;not null;uniqueIndex:idx_client_requests_user_action_id,priority:2"`
	ClientRequestID string    `gorm:"column:client_request_id;size:128;not null;uniqueIndex:idx_client_requests_user_action_id,priority:3"`
	OrderID         int64     `gorm:"column:order_id;not null"`
	Symbol          string    `gorm:"column:symbol;size:32;not null"`
	Payload         string    `gorm:"column:payload;type:text;not null"`
	CreatedAt       time.Time `gorm:"column:created_at;not null"`
	UpdatedAt       time.Time `gorm:"column:updated_at;not null"`
}

func (ClientRequest) TableName() string {
	return "client_requests"
}
