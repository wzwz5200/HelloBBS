package model

import (
	"time"

	"gorm.io/gorm"
)

type User struct {
	ID              int64          `gorm:"primaryKey" json:"id"`
	Username        string         `gorm:"size:32;uniqueIndex;not null" json:"username"`
	Email           string         `gorm:"size:255;uniqueIndex;not null" json:"email"`
	PasswordHash    string         `gorm:"not null" json:"-"`
	Role            string         `gorm:"size:16;not null;default:user" json:"role"`
	Status          string         `gorm:"size:16;not null;default:normal" json:"status"`
	AvatarURL       string         `gorm:"not null;default:''" json:"avatar_url"`
	PointsBalance   int            `gorm:"not null;default:0" json:"points_balance"`
	TotalEarned     int            `gorm:"not null;default:0" json:"total_earned"`
	Bio             string         `gorm:"not null;default:''" json:"bio"`
	EmailVerifiedAt *time.Time     `json:"email_verified_at"`
	CreatedAt       time.Time      `json:"created_at"`
	UpdatedAt       time.Time      `json:"updated_at"`
	DeletedAt       gorm.DeletedAt `gorm:"index" json:"-"`
}
