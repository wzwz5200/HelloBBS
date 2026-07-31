package model

import "time"

type Message struct {
	ID          int64      `gorm:"primaryKey" json:"id"`
	SenderID    int64      `gorm:"not null;index" json:"sender_id"`
	RecipientID int64      `gorm:"not null;index" json:"recipient_id"`
	Content     string     `gorm:"not null" json:"content"`
	IsRead      bool       `gorm:"not null;default:false" json:"is_read"`
	ReadAt      *time.Time `json:"read_at"`
	CreatedAt   time.Time  `json:"created_at"`
}
