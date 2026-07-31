package model

import "time"

type Report struct {
	ID         int64      `gorm:"primaryKey" json:"id"`
	ReporterID int64      `gorm:"not null;index" json:"reporter_id"`
	TargetType string     `gorm:"size:16;not null" json:"target_type"`
	TargetID   int64      `gorm:"not null" json:"target_id"`
	Reason     string     `gorm:"not null" json:"reason"`
	Status     string     `gorm:"size:16;not null;default:pending" json:"status"`
	HandledBy  *int64     `json:"handled_by"`
	HandledAt  *time.Time `json:"handled_at"`
	Note       string     `gorm:"not null;default:''" json:"note"`
	CreatedAt  time.Time  `json:"created_at"`
}
