package model

import (
	"encoding/json"
	"time"
)

type ModerationLog struct {
	ID         int64           `gorm:"primaryKey" json:"id"`
	OperatorID int64           `gorm:"not null;index" json:"operator_id"`
	Action     string          `gorm:"size:32;not null" json:"action"`
	TargetType string          `gorm:"size:16;not null" json:"target_type"`
	TargetID   int64           `gorm:"not null" json:"target_id"`
	Reason     string          `gorm:"not null;default:''" json:"reason"`
	Detail     json.RawMessage `gorm:"type:jsonb;not null;default:'{}'" json:"detail"`
	CreatedAt  time.Time       `json:"created_at"`
}
