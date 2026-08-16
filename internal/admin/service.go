package admin

import (
	"context"
	"encoding/json"
	"fmt"

	"bbs/internal/model"
	"bbs/internal/response"
)

type Service struct {
	repo          *Repo
	cleanupThread func(ctx context.Context, threadID int64) error
}

func NewService(repo *Repo, cleanup ...any) *Service {
	s := &Service{repo: repo}
	for _, c := range cleanup {
		if fn, ok := c.(func(context.Context, int64) error); ok {
			s.cleanupThread = fn
		}
	}
	return s
}

func (s *Service) CreateReport(ctx context.Context, reporterID int64, targetType string, targetID int64, reason string) (*model.Report, error) {
	if targetType != "thread" && targetType != "post" && targetType != "user" {
		return nil, response.NewError("target_type_invalid", "举报目标类型无效", 400)
	}
	if len([]rune(reason)) < 5 || len([]rune(reason)) > 200 {
		return nil, response.NewError("reason_invalid", "举报理由需为 5-200 字", 400)
	}
	rep := &model.Report{ReporterID: reporterID, TargetType: targetType, TargetID: targetID, Reason: reason, Status: "pending"}
	if err := s.repo.CreateReport(rep); err != nil {
		return nil, err
	}
	return rep, nil
}

func (s *Service) ListReports(ctx context.Context, status string, page, pageSize int) ([]model.Report, int64, error) {
	return s.repo.ListReports(status, page, pageSize)
}

func (s *Service) ProcessReport(ctx context.Context, reportID, operatorID int64, action, note string) error {
	rep, err := s.repo.FindReportByID(reportID)
	if err != nil {
		return response.NewError("report_not_found", "举报不存在", 404)
	}
	if rep.Status != "pending" {
		return response.NewError("report_processed", "举报已处理", 400)
	}
	switch action {
	case "dismiss":
		if err := s.repo.UpdateReportStatus(reportID, "rejected", operatorID, note); err != nil {
			return err
		}
		return s.log(ctx, operatorID, "dismiss_report", "report", reportID, note)
	case "delete_thread":
		if rep.TargetType != "thread" {
			return response.NewError("target_mismatch", "举报目标不是帖子", 400)
		}
		if err := s.repo.DeleteThread(rep.TargetID); err != nil {
			return err
		}
		if err := s.repo.UpdateReportStatus(reportID, "processed", operatorID, note); err != nil {
			return err
		}
		return s.log(ctx, operatorID, "delete_thread", "thread", rep.TargetID, note)
	case "delete_post":
		if rep.TargetType != "post" {
			return response.NewError("target_mismatch", "举报目标不是回复", 400)
		}
		if err := s.repo.DeletePost(rep.TargetID); err != nil {
			return err
		}
		if err := s.repo.UpdateReportStatus(reportID, "processed", operatorID, note); err != nil {
			return err
		}
		return s.log(ctx, operatorID, "delete_post", "post", rep.TargetID, note)
	case "ban_user":
		if err := s.repo.SetUserStatus(rep.TargetID, "banned"); err != nil {
			return err
		}
		if err := s.repo.UpdateReportStatus(reportID, "processed", operatorID, note); err != nil {
			return err
		}
		return s.log(ctx, operatorID, "ban_user", "user", rep.TargetID, note)
	default:
		return response.NewError("action_invalid", "处理动作无效", 400)
	}
}

func (s *Service) log(ctx context.Context, operatorID int64, action, targetType string, targetID int64, reason string) error {
	return s.repo.CreateLog(&model.ModerationLog{
		OperatorID: operatorID, Action: action,
		TargetType: targetType, TargetID: targetID, Reason: reason,
		Detail: json.RawMessage(`{}`),
	})
}

func (s *Service) ListLogs(ctx context.Context, page, pageSize int) ([]model.ModerationLog, int64, error) {
	return s.repo.ListLogs(page, pageSize)
}

func (s *Service) BanUser(ctx context.Context, userID, operatorID int64, reason string) error {
	if err := s.repo.SetUserStatus(userID, "banned"); err != nil {
		return err
	}
	return s.log(ctx, operatorID, "ban_user", "user", userID, reason)
}

func (s *Service) UnbanUser(ctx context.Context, userID, operatorID int64, reason string) error {
	if err := s.repo.SetUserStatus(userID, "normal"); err != nil {
		return err
	}
	return s.log(ctx, operatorID, "unban_user", "user", userID, reason)
}

func (s *Service) DeleteThread(ctx context.Context, threadID, operatorID int64, reason string) error {
	if err := s.repo.DeleteThread(threadID); err != nil {
		return err
	}
	if s.cleanupThread != nil {
		if err := s.cleanupThread(ctx, threadID); err != nil {
			return fmt.Errorf("清理帖子附属数据失败: %w", err)
		}
	}
	return s.log(ctx, operatorID, "delete_thread", "thread", threadID, reason)
}

func (s *Service) DeletePost(ctx context.Context, postID, operatorID int64, reason string) error {
	if err := s.repo.DeletePost(postID); err != nil {
		return err
	}
	return s.log(ctx, operatorID, "delete_post", "post", postID, reason)
}

func (s *Service) MoveThread(ctx context.Context, threadID, boardID, operatorID int64, reason string) error {
	if err := s.repo.MoveThread(threadID, boardID); err != nil {
		return err
	}
	return s.log(ctx, operatorID, "move_thread", "thread", threadID, reason)
}

func (s *Service) MoveThreadBySlug(ctx context.Context, threadID int64, boardSlug string, operatorID int64, reason string) error {
	boardID, err := s.repo.FindBoardIDBySlug(boardSlug)
	if err != nil || boardID == 0 {
		return response.NewError("board_not_found", "版块不存在", 404)
	}
	return s.MoveThread(ctx, threadID, boardID, operatorID, reason)
}

func (s *Service) ListSensitiveWords(ctx context.Context) ([]model.SensitiveWord, error) {
	return s.repo.ListSensitiveWords()
}

func (s *Service) AddSensitiveWord(ctx context.Context, word string) error {
	if len([]rune(word)) < 1 || len([]rune(word)) > 32 {
		return response.NewError("word_invalid", "敏感词需为 1-32 字", 400)
	}
	return s.repo.CreateSensitiveWord(&model.SensitiveWord{Word: word})
}

func (s *Service) DeleteSensitiveWord(ctx context.Context, id int64) error {
	return s.repo.DeleteSensitiveWord(id)
}

func (s *Service) ListUsers(ctx context.Context, status string, page, pageSize int) ([]model.User, int64, error) {
	page, pageSize = normalizePage(page, pageSize)
	return s.repo.ListUsers(status, page, pageSize)
}

func (s *Service) ListThreads(ctx context.Context, status string, page, pageSize int) ([]model.Thread, int64, error) {
	page, pageSize = normalizePage(page, pageSize)
	return s.repo.ListThreads(status, page, pageSize)
}

func (s *Service) ListPosts(ctx context.Context, status string, page, pageSize int) ([]model.Post, int64, error) {
	page, pageSize = normalizePage(page, pageSize)
	return s.repo.ListPosts(status, page, pageSize)
}

func (s *Service) ListBoards(ctx context.Context, page, pageSize int) ([]model.Board, int64, error) {
	page, pageSize = normalizePage(page, pageSize)
	return s.repo.ListBoards(page, pageSize)
}

func (s *Service) Stats(ctx context.Context) (Stats, error) {
	return s.repo.Stats()
}

func normalizePage(page, pageSize int) (int, int) {
	if page < 1 {
		page = 1
	}
	if pageSize < 1 || pageSize > 50 {
		pageSize = 20
	}
	return page, pageSize
}
