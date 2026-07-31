package message

import (
	"time"

	"gorm.io/gorm"

	"bbs/internal/model"
)

type Repo struct{ db *gorm.DB }

func NewRepo(db *gorm.DB) *Repo { return &Repo{db: db} }

func (r *Repo) Create(m *model.Message) error { return r.db.Create(m).Error }

func (r *Repo) Conversation(userID, otherID int64, page, pageSize int) ([]model.Message, int64, error) {
	q := r.db.Model(&model.Message{}).
		Where("(sender_id = ? AND recipient_id = ?) OR (sender_id = ? AND recipient_id = ?)",
			userID, otherID, otherID, userID)
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var items []model.Message
	if err := q.Order("created_at DESC, id DESC").
		Offset((page - 1) * pageSize).Limit(pageSize).Find(&items).Error; err != nil {
		return nil, 0, err
	}
	return items, total, nil
}

func (r *Repo) CountUnread(userID int64) (int64, error) {
	var n int64
	if err := r.db.Model(&model.Message{}).
		Where("recipient_id = ? AND is_read = ?", userID, false).Count(&n).Error; err != nil {
		return 0, err
	}
	return n, nil
}

func (r *Repo) MarkRead(id, userID int64) error {
	now := time.Now()
	return r.db.Model(&model.Message{}).
		Where("id = ? AND recipient_id = ?", id, userID).
		Updates(map[string]any{"is_read": true, "read_at": now}).Error
}

func (r *Repo) Recent(userID int64, limit int) ([]model.Message, error) {
	var items []model.Message
	if err := r.db.Model(&model.Message{}).
		Where("sender_id = ? OR recipient_id = ?", userID, userID).
		Order("created_at DESC, id DESC").Limit(limit).Find(&items).Error; err != nil {
		return nil, err
	}
	return items, nil
}
