package model

import (
	"time"

	"gorm.io/gorm"
)

type Attachment struct {
	ID           int64          `gorm:"primaryKey" json:"id"`
	UploaderID   int64          `gorm:"not null;index" json:"uploader_id"`
	TargetType   string         `gorm:"size:16;not null;default:''" json:"target_type"`
	TargetID     int64          `gorm:"not null;default:0" json:"target_id"`
	OriginalName string         `gorm:"size:255;not null" json:"original_name"`
	StorageKey   string         `gorm:"size:512;not null;uniqueIndex" json:"-"`
	ContentType  string         `gorm:"size:128;not null" json:"content_type"`
	Size         int64          `gorm:"not null" json:"size"`
	SHA256       string         `gorm:"size:64;not null;default:''" json:"sha256"`
	Width        *int           `json:"width"`
	Height       *int           `json:"height"`
	Kind         string         `gorm:"size:16;not null;default:file" json:"kind"`
	Status       string         `gorm:"size:16;not null;default:pending" json:"status"`
	CreatedAt    time.Time      `json:"created_at"`
	UpdatedAt    time.Time      `json:"updated_at"`
	DeletedAt    gorm.DeletedAt `gorm:"index" json:"-"`
}
