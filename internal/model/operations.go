package model

import (
	"time"
)

type PointRule struct {
	ID        int64     `gorm:"primaryKey" json:"id"`
	Action    string    `gorm:"size:64;uniqueIndex;not null" json:"action"`
	Name      string    `gorm:"size:64;not null" json:"name"`
	Points    int       `gorm:"not null" json:"points"`
	Enabled   bool      `gorm:"not null;default:true" json:"enabled"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

type Level struct {
	Level     int       `gorm:"primaryKey" json:"level"`
	MinPoints int       `gorm:"not null" json:"min_points"`
	Title     string    `gorm:"size:64;not null" json:"title"`
	UpdatedAt time.Time `json:"updated_at"`
}

type PointTransaction struct {
	ID           int64     `gorm:"primaryKey" json:"id"`
	UserID       int64     `gorm:"not null;index" json:"user_id"`
	Change       int       `gorm:"not null" json:"change"`
	BalanceAfter int       `gorm:"not null" json:"balance_after"`
	Action       string    `gorm:"size:64;not null" json:"action"`
	RefType      string    `gorm:"size:32;not null;default:''" json:"ref_type"`
	RefID        int64     `gorm:"not null;default:0" json:"ref_id"`
	Remark       string    `gorm:"not null;default:''" json:"remark"`
	CreatedAt    time.Time `json:"created_at"`
}

type Checkin struct {
	ID            int64     `gorm:"primaryKey" json:"id"`
	UserID        int64     `gorm:"not null;uniqueIndex:idx_checkin_user_date" json:"user_id"`
	CheckinDate   time.Time `gorm:"type:date;not null;uniqueIndex:idx_checkin_user_date" json:"checkin_date"`
	PointsAwarded int       `gorm:"not null;default:0" json:"points_awarded"`
	Streak        int       `gorm:"not null;default:1" json:"streak"`
	CreatedAt     time.Time `json:"created_at"`
}

type ThreadResource struct {
	ID               int64     `gorm:"primaryKey" json:"id"`
	ThreadID         int64     `gorm:"not null;uniqueIndex" json:"thread_id"`
	ResourceType     string    `gorm:"size:16;not null" json:"resource_type"`
	FileAttachmentID *int64    `json:"file_attachment_id"`
	ExternalURL      string    `gorm:"not null;default:''" json:"external_url"`
	TextContent      string    `gorm:"not null;default:''" json:"text_content"`
	Price            int       `gorm:"not null;default:0" json:"price"`
	CreatedAt        time.Time `json:"created_at"`
	UpdatedAt        time.Time `json:"updated_at"`
}

type AttachmentPurchase struct {
	ID           int64     `gorm:"primaryKey" json:"id"`
	ThreadID     int64     `gorm:"not null;uniqueIndex:idx_purchase_user_thread" json:"thread_id"`
	AttachmentID *int64    `json:"attachment_id"`
	UserID       int64     `gorm:"not null;uniqueIndex:idx_purchase_user_thread" json:"user_id"`
	PricePaid    int       `gorm:"not null" json:"price_paid"`
	CreatedAt    time.Time `json:"created_at"`
}

type Poll struct {
	ID        int64     `gorm:"primaryKey" json:"id"`
	ThreadID  int64     `gorm:"not null;uniqueIndex" json:"thread_id"`
	Status    string    `gorm:"size:16;not null;default:open" json:"status"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

type PollOption struct {
	ID        int64  `gorm:"primaryKey" json:"id"`
	PollID    int64  `gorm:"not null;index" json:"poll_id"`
	Content   string `gorm:"size:255;not null" json:"content"`
	VoteCount int    `gorm:"not null;default:0" json:"vote_count"`
	SortOrder int    `gorm:"not null;default:0" json:"sort_order"`
}

type PollVote struct {
	ID        int64     `gorm:"primaryKey" json:"id"`
	PollID    int64     `gorm:"not null;uniqueIndex:idx_vote_poll_user" json:"poll_id"`
	OptionID  int64     `gorm:"not null" json:"option_id"`
	UserID    int64     `gorm:"not null;uniqueIndex:idx_vote_poll_user" json:"user_id"`
	CreatedAt time.Time `json:"created_at"`
}
