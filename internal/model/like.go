package model

import "time"

type Like struct {
	ID         int64     `gorm:"primaryKey" json:"id"`
	UserID     int64     `gorm:"not null;index" json:"user_id"`
	TargetType string    `gorm:"size:16;not null" json:"target_type"`
	TargetID   int64     `gorm:"not null" json:"target_id"`
	CreatedAt  time.Time `json:"created_at"`
}

func (Like) TableName() string { return "likes" }
