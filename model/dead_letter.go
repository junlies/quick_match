package model

import "time"

type DeadLetter struct {
	ID        uint      `gorm:"primaryKey;column:id"`
	Topic     string    `gorm:"column:topic;size:128;not null;index:idx_dead_letters_topic_partition_offset,priority:1"`
	Partition int       `gorm:"column:partition;not null;index:idx_dead_letters_topic_partition_offset,priority:2"`
	Offset    int64     `gorm:"column:offset;not null;index:idx_dead_letters_topic_partition_offset,priority:3"`
	Key       string    `gorm:"column:key;size:256;not null"`
	Payload   string    `gorm:"column:payload;type:text;not null"`
	Error     string    `gorm:"column:error;type:text;not null"`
	CreatedAt time.Time `gorm:"column:created_at;not null"`
}

func (DeadLetter) TableName() string {
	return "dead_letters"
}
