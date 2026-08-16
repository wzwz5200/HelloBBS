package poll

import (
	"context"
	"errors"

	"gorm.io/gorm"

	"bbs/internal/model"
	"bbs/internal/response"
)

type Service struct {
	db   *gorm.DB
	repo *Repo
}

func NewService(db *gorm.DB) *Service { return &Service{db: db, repo: NewRepo(db)} }

func (s *Service) CreateTx(tx *gorm.DB, threadID int64, options []string) error {
	_, err := s.repo.CreateTx(tx, threadID, options)
	return err
}

func (s *Service) Vote(ctx context.Context, pollID, userID, optionID int64) (*PollDTO, error) {
	err := s.db.Transaction(func(tx *gorm.DB) error {
		p, err := s.repo.FindByID(pollID)
		if err != nil {
			return err
		}
		if p.Status != "open" {
			return response.NewError("poll_closed", "投票已关闭", 400)
		}
		options, err := s.repo.Options(pollID)
		if err != nil {
			return err
		}
		valid := false
		for _, o := range options {
			if o.ID == optionID {
				valid = true
				break
			}
		}
		if !valid {
			return response.NewError("poll_invalid", "选项不存在", 400)
		}
		if _, err := s.repo.MyVote(pollID, userID); err == nil {
			return response.NewError("already_voted", "已投过票", 400)
		} else if !errors.Is(err, ErrNotFound) {
			return err
		}
		return s.repo.VoteTx(tx, pollID, optionID, userID)
	})
	if err != nil {
		return nil, err
	}
	return s.Results(ctx, pollID, userID)
}

func (s *Service) Results(ctx context.Context, pollID, userID int64) (*PollDTO, error) {
	p, err := s.repo.FindByID(pollID)
	if errors.Is(err, ErrNotFound) {
		return nil, response.NewError("poll_invalid", "投票不存在", 404)
	}
	if err != nil {
		return nil, err
	}
	options, err := s.repo.Options(pollID)
	if err != nil {
		return nil, err
	}
	myVote, _ := s.repo.MyVote(pollID, userID)
	dto := &PollDTO{ID: p.ID, ThreadID: p.ThreadID, Status: p.Status}
	var myOption *int64
	if myVote != nil {
		myOption = &myVote.OptionID
	}
	dto.MyOptionID = myOption
	dto.ShowResults = p.Status == "closed" || myVote != nil
	for i := range options {
		o := &options[i]
		dto.Options = append(dto.Options, toOptionDTO(o))
		dto.TotalVotes += o.VoteCount
	}
	if !dto.ShowResults {
		for i := range dto.Options {
			dto.Options[i].VoteCount = 0
		}
		dto.TotalVotes = 0
	}
	return dto, nil
}

func (s *Service) Close(ctx context.Context, pollID, userID int64, role string) error {
	p, err := s.repo.FindByID(pollID)
	if err != nil {
		return response.NewError("poll_invalid", "投票不存在", 404)
	}
	authorID, err := s.repo.ThreadAuthor(p.ThreadID)
	if err != nil {
		return err
	}
	if userID != authorID && role != "admin" {
		return response.NewError("forbidden", "没有权限", 403)
	}
	if p.Status == "closed" {
		return response.NewError("poll_closed", "投票已关闭", 400)
	}
	return s.repo.Close(pollID)
}

func (s *Service) Reopen(ctx context.Context, pollID, userID int64, role string) error {
	p, err := s.repo.FindByID(pollID)
	if err != nil {
		return response.NewError("poll_invalid", "投票不存在", 404)
	}
	authorID, err := s.repo.ThreadAuthor(p.ThreadID)
	if err != nil {
		return err
	}
	if userID != authorID && role != "admin" {
		return response.NewError("forbidden", "没有权限", 403)
	}
	if p.Status != "closed" {
		return response.NewError("poll_closed", "投票未关闭", 400)
	}
	return s.db.Model(&model.Poll{}).Where("id = ?", pollID).Update("status", "open").Error
}

func (s *Service) SummaryByThread(ctx context.Context, threadID, userID int64) (*PollDTO, error) {
	p, err := s.repo.FindByThreadID(threadID)
	if err != nil {
		return nil, err
	}
	return s.Results(ctx, p.ID, userID)
}

func (s *Service) DeleteByThreadTx(tx *gorm.DB, threadID int64) error {
	var pollIDs []int64
	if err := tx.Model(&model.Poll{}).Where("thread_id = ?", threadID).Pluck("id", &pollIDs).Error; err != nil {
		return err
	}
	if len(pollIDs) == 0 {
		return nil
	}
	if err := tx.Where("poll_id IN ?", pollIDs).Delete(&model.PollVote{}).Error; err != nil {
		return err
	}
	if err := tx.Where("poll_id IN ?", pollIDs).Delete(&model.PollOption{}).Error; err != nil {
		return err
	}
	return tx.Where("thread_id = ?", threadID).Delete(&model.Poll{}).Error
}
