package model

import "time"

type RefreshToken struct {
	ID        int64      `gorm:"primaryKey" json:"id"`
	UserID    int64      `gorm:"not null;index" json:"user_id"`
	TokenHash string     `gorm:"uniqueIndex;not null" json:"-"`
	ExpiresAt time.Time  `gorm:"not null" json:"expires_at"`
	RevokedAt *time.Time `json:"revoked_at"`
	UserAgent string     `gorm:"not null;default:''" json:"-"`
	IP        string     `gorm:"not null;default:''" json:"-"`
	CreatedAt time.Time  `json:"created_at"`
}
