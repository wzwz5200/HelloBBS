package points

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"
	"gorm.io/gorm"

	"bbs/internal/model"
	"bbs/internal/response"
)

type Service struct {
	db   *gorm.DB
	repo *Repo
	rdb  *redis.Client
}

func NewService(db *gorm.DB, rdb ...*redis.Client) *Service {
	s := &Service{db: db, repo: NewRepo(db)}
	if len(rdb) > 0 {
		s.rdb = rdb[0]
	}
	return s
}

func (s *Service) AwardTx(tx *gorm.DB, userID int64, action, refType string, refID int64) error {
	rule, err := s.repo.GetRuleTx(tx, action)
	if errors.Is(err, ErrNotFound) || !rule.Enabled || rule.Points == 0 {
		return nil
	}
	if err != nil {
		return err
	}
	return s.repo.AppendTx(tx, userID, rule.Points, action, refType, refID, rule.Name)
}

func (s *Service) Award(ctx context.Context, userID int64, action, refType string, refID int64) error {
	return s.db.Transaction(func(tx *gorm.DB) error {
		return s.AwardTx(tx, userID, action, refType, refID)
	})
}

func (s *Service) DeductTx(tx *gorm.DB, userID int64, amount int, refType string, refID int64) error {
	if amount <= 0 {
		return response.NewError("points_adjust_invalid", "扣除积分数必须大于 0", 400)
	}
	return s.repo.AppendTx(tx, userID, -amount, "unlock_attachment", refType, refID, "附件积分解锁")
}

func (s *Service) Profile(ctx context.Context, userID int64) (*ProfileDTO, error) {
	balance, total, err := s.repo.GetUserPoints(userID)
	if err != nil {
		return nil, err
	}
	current, next, err := s.repo.LevelFor(total)
	if err != nil {
		return nil, err
	}
	dto := &ProfileDTO{
		Balance: balance, TotalEarned: total, Level: current.Level, LevelTitle: current.Title,
	}
	if next != nil {
		dto.NextLevel = &next.Level
		dto.NextMinPoints = &next.MinPoints
	}
	return dto, nil
}

func (s *Service) Transactions(ctx context.Context, userID int64, page, pageSize int) ([]TransactionDTO, int64, error) {
	if page < 1 {
		page = 1
	}
	if pageSize < 1 || pageSize > 50 {
		pageSize = 20
	}
	items, total, err := s.repo.ListTransactions(userID, page, pageSize)
	if err != nil {
		return nil, 0, err
	}
	out := make([]TransactionDTO, 0, len(items))
	for i := range items {
		out = append(out, toTransactionDTO(&items[i]))
	}
	return out, total, nil
}

func (s *Service) Rules(ctx context.Context) ([]RuleDTO, error) {
	items, err := s.repo.ListRules()
	if err != nil {
		return nil, err
	}
	out := make([]RuleDTO, 0, len(items))
	for _, r := range items {
		out = append(out, RuleDTO{Action: r.Action, Name: r.Name, Points: r.Points, Enabled: r.Enabled})
	}
	return out, nil
}

func (s *Service) UpdateRule(ctx context.Context, action string, points int, enabled bool) error {
	if points < 0 {
		return response.NewError("points_adjust_invalid", "积分值不能为负", 400)
	}
	if err := s.repo.UpdateRule(action, points, enabled); errors.Is(err, ErrNotFound) {
		return response.NewError("rule_not_found", "积分规则不存在", 404)
	} else if err != nil {
		return err
	}
	return nil
}

func (s *Service) Levels(ctx context.Context) ([]LevelDTO, error) {
	items, err := s.repo.ListLevels()
	if err != nil {
		return nil, err
	}
	out := make([]LevelDTO, 0, len(items))
	for _, l := range items {
		out = append(out, LevelDTO{Level: l.Level, MinPoints: l.MinPoints, Title: l.Title})
	}
	return out, nil
}

func (s *Service) UpdateLevel(ctx context.Context, level, minPoints int, title string) error {
	if minPoints < 0 || title == "" {
		return response.NewError("points_adjust_invalid", "等级参数无效", 400)
	}
	if err := s.repo.UpdateLevel(level, minPoints, title); errors.Is(err, ErrNotFound) {
		return response.NewError("level_not_found", "等级不存在", 404)
	} else if err != nil {
		return err
	}
	return nil
}

func (s *Service) Adjust(ctx context.Context, userID int64, change int, remark string) error {
	if change == 0 {
		return response.NewError("points_adjust_invalid", "调整值不能为 0", 400)
	}
	if remark == "" {
		remark = "管理员手动调整"
	}
	return s.db.Transaction(func(tx *gorm.DB) error {
		return s.repo.AppendTx(tx, userID, change, "admin_adjust", "", 0, fmt.Sprintf("%s", remark))
	})
}

func (s *Service) Checkin(ctx context.Context, userID int64) (*CheckinDTO, error) {
	now := time.Now()
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	last, err := s.repo.LastCheckin(userID)
	if err != nil && !errors.Is(err, ErrNotFound) {
		return nil, err
	}
	if err == nil {
		lastDay := time.Date(last.CheckinDate.Year(), last.CheckinDate.Month(), last.CheckinDate.Day(), 0, 0, 0, 0, now.Location())
		if lastDay.Equal(today) {
			return nil, response.NewError("already_checked_in", "今天已签到", 400)
		}
	}
	streak := 1
	if err == nil {
		yesterday := today.AddDate(0, 0, -1)
		lastDay := time.Date(last.CheckinDate.Year(), last.CheckinDate.Month(), last.CheckinDate.Day(), 0, 0, 0, 0, now.Location())
		if lastDay.Equal(yesterday) {
			streak = last.Streak + 1
		}
	}
	rule, rerr := s.repo.GetRuleTx(s.db, "checkin")
	if rerr != nil {
		return nil, rerr
	}
	base := rule.Points
	bonus := 0
	if streak >= 3 {
		bonus = streak - 2
		if bonus > 4 {
			bonus = 4
		}
	}
	awarded := base + bonus
	var dto CheckinDTO
	err = s.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(&model.Checkin{
			UserID: userID, CheckinDate: today, PointsAwarded: awarded, Streak: streak,
		}).Error; err != nil {
			return err
		}
		if err := s.repo.AppendTx(tx, userID, awarded, "checkin", "checkin", 0,
			fmt.Sprintf("每日签到(连续 %d 天)", streak)); err != nil {
			return err
		}
		dto = CheckinDTO{CheckinDate: today.Format("2006-01-02"), PointsAwarded: awarded, Streak: streak}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &dto, nil
}

func (s *Service) CheckinStatus(ctx context.Context, userID int64) (*CheckinStatusDTO, error) {
	now := time.Now()
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	last, err := s.repo.LastCheckin(userID)
	if errors.Is(err, ErrNotFound) {
		return &CheckinStatusDTO{}, nil
	}
	if err != nil {
		return nil, err
	}
	total, err := s.repo.CheckinCount(userID)
	if err != nil {
		return nil, err
	}
	lastDay := time.Date(last.CheckinDate.Year(), last.CheckinDate.Month(), last.CheckinDate.Day(), 0, 0, 0, 0, now.Location())
	return &CheckinStatusDTO{
		CheckedToday: lastDay.Equal(today), CurrentStreak: last.Streak, TotalDays: int(total),
	}, nil
}

func (s *Service) CheckinHistory(ctx context.Context, userID int64, month string) ([]string, error) {
	if month == "" {
		month = time.Now().Format("2006-01")
	}
	return s.repo.CheckinDates(userID, month)
}

func (s *Service) LeaderboardPoints(ctx context.Context, typ string, limit int) ([]LeaderboardItemDTO, error) {
	if limit < 1 || limit > 100 {
		limit = 20
	}
	if typ == "" {
		typ = "total"
	}
	key := "bbs:lb:points:" + typ
	if s.rdb != nil {
		if cached, err := s.rdb.Get(ctx, key).Bytes(); err == nil {
			var items []LeaderboardItemDTO
			if json.Unmarshal(cached, &items) == nil {
				return items, nil
			}
		}
	}
	var rows []LeaderboardRow
	var err error
	if typ == "weekly" {
		rows, err = s.repo.WeeklyRanking(limit)
	} else {
		rows, err = s.repo.TotalRanking(limit)
	}
	if err != nil {
		return nil, err
	}
	out := make([]LeaderboardItemDTO, 0, len(rows))
	for i, row := range rows {
		out = append(out, LeaderboardItemDTO{
			Rank: i + 1, UserID: row.UserID, Username: row.Username,
			AvatarURL: row.AvatarURL, Value: row.Value,
		})
	}
	if s.rdb != nil {
		if b, err := json.Marshal(out); err == nil {
			_ = s.rdb.Set(ctx, key, b, 60*time.Second).Err()
		}
	}
	return out, nil
}

func (s *Service) LeaderboardCheckin(ctx context.Context, limit int) ([]LeaderboardItemDTO, error) {
	if limit < 1 || limit > 100 {
		limit = 20
	}
	key := "bbs:lb:checkin"
	if s.rdb != nil {
		if cached, err := s.rdb.Get(ctx, key).Bytes(); err == nil {
			var items []LeaderboardItemDTO
			if json.Unmarshal(cached, &items) == nil {
				return items, nil
			}
		}
	}
	rows, err := s.repo.CheckinRanking(limit)
	if err != nil {
		return nil, err
	}
	out := make([]LeaderboardItemDTO, 0, len(rows))
	for i, row := range rows {
		out = append(out, LeaderboardItemDTO{
			Rank: i + 1, UserID: row.UserID, Username: row.Username,
			AvatarURL: row.AvatarURL, Value: row.Value,
		})
	}
	if s.rdb != nil {
		if b, err := json.Marshal(out); err == nil {
			_ = s.rdb.Set(ctx, key, b, 60*time.Second).Err()
		}
	}
	return out, nil
}
