package attachment

import (
	"errors"

	"gorm.io/gorm"

	"bbs/internal/model"
)

var ErrNotFound = errors.New("记录不存在")

type Repo struct{ db *gorm.DB }

func NewRepo(db *gorm.DB) *Repo { return &Repo{db: db} }

func (r *Repo) Create(a *model.Attachment) error { return r.db.Create(a).Error }

func (r *Repo) FindByID(id int64) (*model.Attachment, error) {
	var a model.Attachment
	if err := r.db.First(&a, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return &a, nil
}

func (r *Repo) FindActiveByID(id int64) (*model.Attachment, error) {
	var a model.Attachment
	if err := r.db.Where("id = ? AND status = 'active'", id).First(&a).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return &a, nil
}

func (r *Repo) ListMine(uploaderID int64, status string, page, pageSize int) ([]model.Attachment, int64, error) {
	q := r.db.Model(&model.Attachment{}).Where("uploader_id = ?", uploaderID)
	if status != "" {
		q = q.Where("status = ?", status)
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var items []model.Attachment
	if err := q.Order("id DESC").Offset((page - 1) * pageSize).Limit(pageSize).Find(&items).Error; err != nil {
		return nil, 0, err
	}
	return items, total, nil
}

func (r *Repo) FindPendingByIDsTx(tx *gorm.DB, ids []int64, userID int64) ([]model.Attachment, error) {
	var items []model.Attachment
	if err := tx.Where("id IN ? AND uploader_id = ? AND status = 'pending' AND target_type = '' AND deleted_at IS NULL", ids, userID).
		Find(&items).Error; err != nil {
		return nil, err
	}
	return items, nil
}

func (r *Repo) BindTx(tx *gorm.DB, ids []int64, targetType string, targetID int64) error {
	return tx.Model(&model.Attachment{}).
		Where("id IN ? AND status = 'pending' AND target_type = '' AND deleted_at IS NULL", ids).
		Updates(map[string]any{"target_type": targetType, "target_id": targetID, "status": "active"}).Error
}

func (r *Repo) UnbindTargetTx(tx *gorm.DB, targetType string, targetID int64) error {
	return tx.Model(&model.Attachment{}).
		Where("target_type = ? AND target_id = ? AND status = 'active' AND deleted_at IS NULL", targetType, targetID).
		Updates(map[string]any{"target_type": "", "target_id": 0, "status": "pending"}).Error
}

func (r *Repo) ListByTargets(targetType string, targetIDs []int64) ([]model.Attachment, error) {
	var items []model.Attachment
	if err := r.db.Where("target_type = ? AND target_id IN ? AND status = 'active' AND deleted_at IS NULL", targetType, targetIDs).
		Order("id ASC").Find(&items).Error; err != nil {
		return nil, err
	}
	return items, nil
}

func (r *Repo) SoftDelete(id int64) error {
	return r.db.Delete(&model.Attachment{}, id).Error
}

func (r *Repo) ListAll(status string, uploaderID int64, page, pageSize int) ([]model.Attachment, int64, error) {
	q := r.db.Model(&model.Attachment{})
	if status != "" {
		q = q.Where("status = ?", status)
	}
	if uploaderID > 0 {
		q = q.Where("uploader_id = ?", uploaderID)
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var items []model.Attachment
	if err := q.Order("id DESC").Offset((page - 1) * pageSize).Limit(pageSize).Find(&items).Error; err != nil {
		return nil, 0, err
	}
	return items, total, nil
}

func (r *Repo) Usernames(ids []int64) (map[int64]string, error) {
	if len(ids) == 0 {
		return map[int64]string{}, nil
	}
	type row struct {
		ID       int64
		Username string
	}
	var rows []row
	if err := r.db.Model(&model.User{}).Select("id, username").
		Where("id IN ?", ids).Scan(&rows).Error; err != nil {
		return nil, err
	}
	out := make(map[int64]string, len(rows))
	for _, r := range rows {
		out[r.ID] = r.Username
	}
	return out, nil
}
