package model

import (
	"time"

	"gorm.io/gorm"
)

type Thread struct {
	ID            int64          `gorm:"primaryKey" json:"id"`
	BoardID       int64          `gorm:"not null;index" json:"board_id"`
	AuthorID      int64          `gorm:"not null;index" json:"author_id"`
	Title         string         `gorm:"size:100;not null" json:"title"`
	Content       string         `gorm:"not null" json:"content"`
	ThreadType    string         `gorm:"size:16;not null;default:normal" json:"thread_type"`
	Status        string         `gorm:"size:16;not null;default:normal" json:"status"`
	IsSticky      bool           `gorm:"not null;default:false" json:"is_sticky"`
	IsEssence     bool           `gorm:"not null;default:false" json:"is_essence"`
	ViewCount     int64          `gorm:"not null;default:0" json:"view_count"`
	ReplyCount    int            `gorm:"not null;default:0" json:"reply_count"`
	LikeCount     int            `gorm:"not null;default:0" json:"like_count"`
	LastRepliedAt time.Time      `gorm:"not null" json:"last_replied_at"`
	LastReplierID *int64         `json:"last_replier_id"`
	CreatedAt     time.Time      `json:"created_at"`
	UpdatedAt     time.Time      `json:"updated_at"`
	DeletedAt     gorm.DeletedAt `gorm:"index" json:"-"`

	Author *User  `gorm:"foreignKey:AuthorID" json:"-"`
	Board  *Board `gorm:"foreignKey:BoardID" json:"-"`
}
