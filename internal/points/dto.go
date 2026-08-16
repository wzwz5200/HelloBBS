package points

import (
	"time"

	"bbs/internal/model"
)

type ProfileDTO struct {
	Balance       int    `json:"balance"`
	TotalEarned   int    `json:"total_earned"`
	Level         int    `json:"level"`
	LevelTitle    string `json:"level_title"`
	NextLevel     *int   `json:"next_level"`
	NextMinPoints *int   `json:"next_min_points"`
}

type TransactionDTO struct {
	ID           int64     `json:"id"`
	UserID       int64     `json:"user_id"`
	Change       int       `json:"change"`
	BalanceAfter int       `json:"balance_after"`
	Action       string    `json:"action"`
	RefType      string    `json:"ref_type"`
	RefID        int64     `json:"ref_id"`
	Remark       string    `json:"remark"`
	CreatedAt    time.Time `json:"created_at"`
}

type RuleDTO struct {
	Action  string `json:"action"`
	Name    string `json:"name"`
	Points  int    `json:"points"`
	Enabled bool   `json:"enabled"`
}

type LevelDTO struct {
	Level     int    `json:"level"`
	MinPoints int    `json:"min_points"`
	Title     string `json:"title"`
}

type LeaderboardItemDTO struct {
	Rank      int    `json:"rank"`
	UserID    int64  `json:"user_id"`
	Username  string `json:"username"`
	AvatarURL string `json:"avatar_url"`
	Value     int    `json:"value"`
}

type CheckinDTO struct {
	CheckinDate   string `json:"checkin_date"`
	PointsAwarded int    `json:"points_awarded"`
	Streak        int    `json:"streak"`
}

type CheckinStatusDTO struct {
	CheckedToday  bool `json:"checked_today"`
	CurrentStreak int  `json:"current_streak"`
	TotalDays     int  `json:"total_days"`
}

func toTransactionDTO(t *model.PointTransaction) TransactionDTO {
	return TransactionDTO{
		ID: t.ID, UserID: t.UserID, Change: t.Change, BalanceAfter: t.BalanceAfter,
		Action: t.Action, RefType: t.RefType, RefID: t.RefID, Remark: t.Remark, CreatedAt: t.CreatedAt,
	}
}
