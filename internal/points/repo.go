package points

import (
	"errors"
	"sort"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"bbs/internal/model"
	"bbs/internal/response"
)

var ErrNotFound = errors.New("记录不存在")

type Repo struct{ db *gorm.DB }

func NewRepo(db *gorm.DB) *Repo { return &Repo{db: db} }

func (r *Repo) GetRuleTx(tx *gorm.DB, action string) (*model.PointRule, error) {
	var rule model.PointRule
	if err := tx.Where("action = ?", action).First(&rule).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return &rule, nil
}

func (r *Repo) AppendTx(tx *gorm.DB, userID int64, change int, action, refType string, refID int64, remark string) error {
	var u model.User
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&u, userID).Error; err != nil {
		return err
	}
	balance := u.PointsBalance + change
	if balance < 0 {
		return response.NewError("points_insufficient", "积分不足", 400)
	}
	total := u.TotalEarned
	if change > 0 {
		total += change
	}
	if err := tx.Model(&model.User{}).Where("id = ?", userID).
		Updates(map[string]any{"points_balance": balance, "total_earned": total}).Error; err != nil {
		return err
	}
	return tx.Create(&model.PointTransaction{
		UserID: userID, Change: change, BalanceAfter: balance,
		Action: action, RefType: refType, RefID: refID, Remark: remark,
	}).Error
}

func (r *Repo) GetUserPoints(userID int64) (int, int, error) {
	var u model.User
	if err := r.db.First(&u, userID).Error; err != nil {
		return 0, 0, err
	}
	return u.PointsBalance, u.TotalEarned, nil
}

func (r *Repo) ListTransactions(userID int64, page, pageSize int) ([]model.PointTransaction, int64, error) {
	q := r.db.Model(&model.PointTransaction{}).Where("user_id = ?", userID)
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var items []model.PointTransaction
	if err := q.Order("id DESC").Offset((page - 1) * pageSize).Limit(pageSize).Find(&items).Error; err != nil {
		return nil, 0, err
	}
	return items, total, nil
}

func (r *Repo) LevelFor(total int) (*model.Level, *model.Level, error) {
	var levels []model.Level
	if err := r.db.Order("min_points ASC").Find(&levels).Error; err != nil {
		return nil, nil, err
	}
	var current, next *model.Level
	for i := range levels {
		if levels[i].MinPoints <= total {
			current = &levels[i]
			if i+1 < len(levels) {
				next = &levels[i+1]
			}
		}
	}
	return current, next, nil
}

func (r *Repo) ListRules() ([]model.PointRule, error) {
	var items []model.PointRule
	if err := r.db.Order("id ASC").Find(&items).Error; err != nil {
		return nil, err
	}
	return items, nil
}

func (r *Repo) UpdateRule(action string, points int, enabled bool) error {
	res := r.db.Model(&model.PointRule{}).Where("action = ?", action).
		Updates(map[string]any{"points": points, "enabled": enabled})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *Repo) ListLevels() ([]model.Level, error) {
	var items []model.Level
	if err := r.db.Order("min_points ASC").Find(&items).Error; err != nil {
		return nil, err
	}
	return items, nil
}

func (r *Repo) UpdateLevel(level, minPoints int, title string) error {
	res := r.db.Model(&model.Level{}).Where("level = ?", level).
		Updates(map[string]any{"min_points": minPoints, "title": title})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return ErrNotFound
	}
	return nil
}

type LeaderboardRow struct {
	UserID    int64
	Username  string
	AvatarURL string
	Value     int
}

func (r *Repo) LastCheckin(userID int64) (*model.Checkin, error) {
	var c model.Checkin
	if err := r.db.Where("user_id = ?", userID).Order("checkin_date DESC").First(&c).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return &c, nil
}

func (r *Repo) CheckinCount(userID int64) (int64, error) {
	var n int64
	if err := r.db.Model(&model.Checkin{}).Where("user_id = ?", userID).Count(&n).Error; err != nil {
		return 0, err
	}
	return n, nil
}

func (r *Repo) CheckinDates(userID int64, month string) ([]string, error) {
	var dates []string
	if err := r.db.Model(&model.Checkin{}).
		Where("user_id = ? AND to_char(checkin_date, 'YYYY-MM') = ?", userID, month).
		Order("checkin_date ASC").
		Pluck("to_char(checkin_date, 'YYYY-MM-DD')", &dates).Error; err != nil {
		return nil, err
	}
	return dates, nil
}

func (r *Repo) TotalRanking(limit int) ([]LeaderboardRow, error) {
	var rows []LeaderboardRow
	if err := r.db.Model(&model.User{}).
		Select("users.id AS user_id, users.username, users.avatar_url, users.total_earned AS value").
		Where("users.deleted_at IS NULL").
		Order("users.total_earned DESC, users.id ASC").
		Limit(limit).Scan(&rows).Error; err != nil {
		return nil, err
	}
	return rows, nil
}

func (r *Repo) WeeklyRanking(limit int) ([]LeaderboardRow, error) {
	var rows []LeaderboardRow
	if err := r.db.Model(&model.PointTransaction{}).
		Select("point_transactions.user_id, users.username, users.avatar_url, SUM(point_transactions.change) AS value").
		Joins("JOIN users ON users.id = point_transactions.user_id").
		Where("point_transactions.change > 0 AND point_transactions.created_at >= date_trunc('week', now())").
		Group("point_transactions.user_id, users.username, users.avatar_url").
		Order("value DESC, user_id ASC").
		Limit(limit).Scan(&rows).Error; err != nil {
		return nil, err
	}
	return rows, nil
}

func (r *Repo) CheckinRanking(limit int) ([]LeaderboardRow, error) {
	var rows []LeaderboardRow
	if err := r.db.Model(&model.Checkin{}).
		Select("DISTINCT ON (checkins.user_id) checkins.user_id, users.username, users.avatar_url, checkins.streak AS value").
		Joins("JOIN users ON users.id = checkins.user_id").
		Order("checkins.user_id, checkins.checkin_date DESC").
		Scan(&rows).Error; err != nil {
		return nil, err
	}
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].Value == rows[j].Value {
			return rows[i].UserID < rows[j].UserID
		}
		return rows[i].Value > rows[j].Value
	})
	if len(rows) > limit {
		rows = rows[:limit]
	}
	return rows, nil
}
