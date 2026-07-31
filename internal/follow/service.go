package follow

import (
	"context"

	"bbs/internal/model"
)

type Service struct{ repo *Repo }

func NewService(repo *Repo) *Service { return &Service{repo: repo} }

func (s *Service) Toggle(ctx context.Context, followerID, followeeID int64) (bool, error) {
	if followerID == followeeID {
		return false, ErrSelfFollow
	}
	exists, err := s.repo.Exists(followerID, followeeID)
	if err != nil {
		return false, err
	}
	if exists {
		if err := s.repo.Delete(followerID, followeeID); err != nil {
			return false, err
		}
		return false, nil
	}
	if err := s.repo.Create(&model.Follow{FollowerID: followerID, FolloweeID: followeeID}); err != nil {
		return false, err
	}
	return true, nil
}

func (s *Service) Followers(ctx context.Context, userID int64, page, pageSize int) ([]int64, int64, error) {
	return s.repo.FollowerIDs(userID, page, pageSize)
}

func (s *Service) Following(ctx context.Context, userID int64, page, pageSize int) ([]int64, int64, error) {
	return s.repo.FollowingIDs(userID, page, pageSize)
}
