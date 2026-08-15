package notification

import (
	"errors"
	"time"

	"gorm.io/gorm"

	"bbs/internal/model"
)

var ErrNotFound = errors.New("记录不存在")

type Repo struct{ db *gorm.DB }

func NewRepo(db *gorm.DB) *Repo { return &Repo{db: db} }

func (r *Repo) Create(n *model.Notification) error { return r.db.Create(n).Error }

func (r *Repo) List(userID int64, page, pageSize int) ([]model.Notification, int64, error) {
	q := r.db.Model(&model.Notification{}).Where("recipient_id = ?", userID)
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var items []model.Notification
	if err := q.Order("created_at DESC, id DESC").
		Offset((page - 1) * pageSize).Limit(pageSize).Find(&items).Error; err != nil {
		return nil, 0, err
	}
	return items, total, nil
}

func (r *Repo) CountUnread(userID int64) (int64, error) {
	var n int64
	if err := r.db.Model(&model.Notification{}).
		Where("recipient_id = ? AND is_read = ?", userID, false).Count(&n).Error; err != nil {
		return 0, err
	}
	return n, nil
}

func (r *Repo) FindOwned(id, userID int64) (*model.Notification, error) {
	var n model.Notification
	if err := r.db.Where("id = ? AND recipient_id = ?", id, userID).First(&n).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return &n, nil
}

func (r *Repo) MarkRead(id, userID int64) error {
	now := time.Now()
	return r.db.Model(&model.Notification{}).
		Where("id = ? AND recipient_id = ?", id, userID).
		Updates(map[string]any{"is_read": true, "read_at": now}).Error
}

func (r *Repo) MarkAllRead(userID int64) error {
	now := time.Now()
	return r.db.Model(&model.Notification{}).
		Where("recipient_id = ? AND is_read = ?", userID, false).
		Updates(map[string]any{"is_read": true, "read_at": now}).Error
}

func (r *Repo) Delete(id, userID int64) error {
	return r.db.Where("id = ? AND recipient_id = ?", id, userID).
		Delete(&model.Notification{}).Error
}
