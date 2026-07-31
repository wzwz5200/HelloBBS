package model

import "time"

type Board struct {
	ID          int64     `gorm:"primaryKey" json:"id"`
	Name        string    `gorm:"size:32;not null" json:"name"`
	Slug        string    `gorm:"size:32;uniqueIndex;not null" json:"slug"`
	Description string    `gorm:"not null;default:''" json:"description"`
	Icon        string    `gorm:"not null;default:''" json:"icon"`
	SortOrder   int       `gorm:"not null;default:0" json:"sort_order"`
	IsVisible   bool      `gorm:"not null;default:true" json:"is_visible"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}
