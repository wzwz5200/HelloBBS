package admin

import (
	"time"

	"gorm.io/gorm"

	"bbs/internal/model"
)

type Repo struct{ db *gorm.DB }

func NewRepo(db *gorm.DB) *Repo { return &Repo{db: db} }

func (r *Repo) CreateReport(rep *model.Report) error { return r.db.Create(rep).Error }

func (r *Repo) ListReports(status string, page, pageSize int) ([]model.Report, int64, error) {
	q := r.db.Model(&model.Report{})
	if status != "" {
		q = q.Where("status = ?", status)
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var items []model.Report
	if err := q.Order("created_at DESC").Offset((page - 1) * pageSize).Limit(pageSize).Find(&items).Error; err != nil {
		return nil, 0, err
	}
	return items, total, nil
}

func (r *Repo) FindReportByID(id int64) (*model.Report, error) {
	var rep model.Report
	if err := r.db.First(&rep, id).Error; err != nil {
		return nil, err
	}
	return &rep, nil
}

func (r *Repo) UpdateReportStatus(id int64, status string, handledBy int64, note string) error {
	now := time.Now()
	return r.db.Model(&model.Report{}).Where("id = ?", id).
		Updates(map[string]any{"status": status, "handled_by": handledBy, "handled_at": now, "note": note}).Error
}

func (r *Repo) CreateLog(l *model.ModerationLog) error { return r.db.Create(l).Error }

func (r *Repo) ListLogs(page, pageSize int) ([]model.ModerationLog, int64, error) {
	q := r.db.Model(&model.ModerationLog{})
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var items []model.ModerationLog
	if err := q.Order("created_at DESC").Offset((page - 1) * pageSize).Limit(pageSize).Find(&items).Error; err != nil {
		return nil, 0, err
	}
	return items, total, nil
}

func (r *Repo) SetUserStatus(userID int64, status string) error {
	return r.db.Model(&model.User{}).Where("id = ?", userID).Update("status", status).Error
}

func (r *Repo) ListSensitiveWords() ([]model.SensitiveWord, error) {
	var items []model.SensitiveWord
	if err := r.db.Where("is_enabled = ?", true).Order("id ASC").Find(&items).Error; err != nil {
		return nil, err
	}
	return items, nil
}

func (r *Repo) CreateSensitiveWord(w *model.SensitiveWord) error { return r.db.Create(w).Error }

func (r *Repo) DeleteSensitiveWord(id int64) error {
	return r.db.Delete(&model.SensitiveWord{}, id).Error
}

func (r *Repo) SetThreadStatus(id int64, status string) error {
	return r.db.Model(&model.Thread{}).Where("id = ?", id).Update("status", status).Error
}

func (r *Repo) MoveThread(id, boardID int64) error {
	return r.db.Model(&model.Thread{}).Where("id = ?", id).Update("board_id", boardID).Error
}

func (r *Repo) FindBoardIDBySlug(slug string) (int64, error) {
	var id int64
	if err := r.db.Model(&model.Board{}).Where("slug = ?", slug).Select("id").Scan(&id).Error; err != nil {
		return 0, err
	}
	return id, nil
}

func (r *Repo) DeleteThread(id int64) error { return r.db.Delete(&model.Thread{}, id).Error }

func (r *Repo) DeletePost(id int64) error { return r.db.Delete(&model.Post{}, id).Error }
