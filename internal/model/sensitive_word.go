package model

import "time"

type SensitiveWord struct {
	ID        int64     `gorm:"primaryKey" json:"id"`
	Word      string    `gorm:"size:64;uniqueIndex;not null" json:"word"`
	IsEnabled bool      `gorm:"not null;default:true" json:"is_enabled"`
	CreatedAt time.Time `json:"created_at"`
}
