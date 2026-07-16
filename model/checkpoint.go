package model

import "time"

type Checkpoint struct {
	ID        uint      `gorm:"primaryKey;column:id"`
	Symbol    string    `gorm:"column:symbol;size:32;not null;uniqueIndex:idx_checkpoints_symbol_topic_partition,priority:1"`
	Topic     string    `gorm:"column:topic;size:128;not null;uniqueIndex:idx_checkpoints_symbol_topic_partition,priority:2"`
	Partition int       `gorm:"column:partition;not null;uniqueIndex:idx_checkpoints_symbol_topic_partition,priority:3"`
	Offset    int64     `gorm:"column:offset;not null"`
	Sequence  int64     `gorm:"column:sequence;not null"`
	CreatedAt time.Time `gorm:"column:created_at;not null"`
	UpdatedAt time.Time `gorm:"column:updated_at;not null"`
}

func (Checkpoint) TableName() string {
	return "checkpoints"
}
