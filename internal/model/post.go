package model

import (
	"time"

	"gorm.io/gorm"
)

type Post struct {
	ID        int64          `gorm:"primaryKey" json:"id"`
	ThreadID  int64          `gorm:"not null;index" json:"thread_id"`
	AuthorID  int64          `gorm:"not null;index" json:"author_id"`
	ParentID  *int64         `json:"parent_id"`
	Content   string         `gorm:"not null" json:"content"`
	Status    string         `gorm:"size:16;not null;default:normal" json:"status"`
	LikeCount int            `gorm:"not null;default:0" json:"like_count"`
	CreatedAt time.Time      `json:"created_at"`
	UpdatedAt time.Time      `json:"updated_at"`
	DeletedAt gorm.DeletedAt `gorm:"index" json:"-"`

	Author *User `gorm:"foreignKey:AuthorID" json:"-"`
}
