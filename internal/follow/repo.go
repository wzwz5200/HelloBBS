package follow

import (
	"gorm.io/gorm"

	"bbs/internal/model"
)

type Repo struct{ db *gorm.DB }

func NewRepo(db *gorm.DB) *Repo { return &Repo{db: db} }

func (r *Repo) Exists(followerID, followeeID int64) (bool, error) {
	var n int64
	if err := r.db.Model(&model.Follow{}).
		Where("follower_id = ? AND followee_id = ?", followerID, followeeID).Count(&n).Error; err != nil {
		return false, err
	}
	return n > 0, nil
}

func (r *Repo) Create(f *model.Follow) error { return r.db.Create(f).Error }

func (r *Repo) Delete(followerID, followeeID int64) error {
	return r.db.Where("follower_id = ? AND followee_id = ?", followerID, followeeID).
		Delete(&model.Follow{}).Error
}

func (r *Repo) FollowerIDs(userID int64, page, pageSize int) ([]int64, int64, error) {
	return r.userIDs("followee_id = ?", userID, page, pageSize)
}

func (r *Repo) FollowingIDs(userID int64, page, pageSize int) ([]int64, int64, error) {
	return r.userIDs("follower_id = ?", userID, page, pageSize)
}

func (r *Repo) userIDs(where string, userID int64, page, pageSize int) ([]int64, int64, error) {
	q := r.db.Model(&model.Follow{}).Where(where, userID)
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var rows []model.Follow
	if err := q.Order("created_at DESC").Offset((page - 1) * pageSize).Limit(pageSize).Find(&rows).Error; err != nil {
		return nil, 0, err
	}
	ids := make([]int64, 0, len(rows))
	for _, f := range rows {
		if where == "followee_id = ?" {
			ids = append(ids, f.FollowerID)
		} else {
			ids = append(ids, f.FolloweeID)
		}
	}
	return ids, total, nil
}
