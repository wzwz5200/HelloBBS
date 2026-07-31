package model

import "time"

type Notification struct {
	ID          int64      `gorm:"primaryKey" json:"id"`
	RecipientID int64      `gorm:"not null;index" json:"recipient_id"`
	ActorID     *int64     `json:"actor_id"`
	Type        string     `gorm:"size:16;not null" json:"type"`
	RefType     string     `gorm:"size:16;not null" json:"ref_type"`
	RefID       int64      `gorm:"not null" json:"ref_id"`
	IsRead      bool       `gorm:"not null;default:false" json:"is_read"`
	ReadAt      *time.Time `json:"read_at"`
	CreatedAt   time.Time  `json:"created_at"`
}
