package search

import (
	"gorm.io/gorm"

	"bbs/internal/model"
)

type Repo struct{ db *gorm.DB }

func NewRepo(db *gorm.DB) *Repo { return &Repo{db: db} }

type Query struct {
	Keyword  string
	Page     int
	PageSize int
}

func (r *Repo) SearchThreads(q Query) ([]model.Thread, int64, error) {
	pattern := "%" + q.Keyword + "%"
	base := r.db.Model(&model.Thread{}).Preload("Author").Preload("Board").
		Where("status = ?", "normal").
		Where("title ILIKE ? OR content ILIKE ?", pattern, pattern)
	var total int64
	if err := base.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var threads []model.Thread
	if err := base.
		Order(gorm.Expr("CASE WHEN title ILIKE ? THEN 0 ELSE 1 END", pattern)).
		Order("last_replied_at DESC, id DESC").
		Offset((q.Page - 1) * q.PageSize).Limit(q.PageSize).
		Find(&threads).Error; err != nil {
		return nil, 0, err
	}
	return threads, total, nil
}
