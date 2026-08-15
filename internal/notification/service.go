package notification

import (
	"context"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"

	"bbs/internal/model"
	"bbs/internal/response"
)

const unreadKey = "notify:unread:"

type Service struct {
	repo *Repo
	rdb  *redis.Client
}

func NewService(repo *Repo, rdb ...*redis.Client) *Service {
	s := &Service{repo: repo}
	if len(rdb) > 0 {
		s.rdb = rdb[0]
	}
	return s
}

func (s *Service) Create(ctx context.Context, recipientID, actorID int64, typ, refType string, refID int64) error {
	var actor *int64
	if actorID > 0 {
		actor = &actorID
	}
	n := &model.Notification{
		RecipientID: recipientID, ActorID: actor, Type: typ,
		RefType: refType, RefID: refID,
	}
	if err := s.repo.Create(n); err != nil {
		return err
	}
	if s.rdb != nil {
		key := unreadKey + itoa(recipientID)
		_ = s.rdb.Incr(ctx, key).Err()
		_ = s.rdb.Expire(ctx, key, 30*24*time.Hour).Err()
	}
	return nil
}

func itoa(v int64) string { return fmt.Sprintf("%d", v) }

func (s *Service) List(ctx context.Context, userID int64, page, pageSize int) ([]model.Notification, int64, error) {
	return s.repo.List(userID, page, pageSize)
}

func (s *Service) UnreadCount(ctx context.Context, userID int64) (int64, error) {
	if s.rdb != nil {
		v, err := s.rdb.Get(ctx, unreadKey+itoa(userID)).Int64()
		if err == nil {
			if v < 0 {
				return 0, nil
			}
			return v, nil
		}
	}
	n, err := s.repo.CountUnread(userID)
	if err != nil {
		return 0, err
	}
	if s.rdb != nil {
		_ = s.rdb.Set(ctx, unreadKey+itoa(userID), n, 30*24*time.Hour).Err()
	}
	return n, nil
}

func (s *Service) MarkRead(ctx context.Context, id, userID int64) error {
	n, err := s.repo.FindOwned(id, userID)
	if err == ErrNotFound {
		return response.NewError("notification_not_found", "通知不存在", 404)
	}
	if err != nil {
		return err
	}
	if n.IsRead {
		return nil
	}
	if err := s.repo.MarkRead(id, userID); err != nil {
		return err
	}
	if s.rdb != nil {
		key := unreadKey + itoa(userID)
		if v, err := s.rdb.Decr(ctx, key).Result(); err == nil && v < 0 {
			_ = s.rdb.Set(ctx, key, 0, 30*24*time.Hour).Err()
		}
	}
	return nil
}

func (s *Service) Delete(ctx context.Context, id, userID int64) error {
	n, err := s.repo.FindOwned(id, userID)
	if err == ErrNotFound {
		return response.NewError("notification_not_found", "通知不存在", 404)
	}
	if err != nil {
		return err
	}
	if err := s.repo.Delete(id, userID); err != nil {
		return err
	}
	if !n.IsRead && s.rdb != nil {
		key := unreadKey + itoa(userID)
		if v, err := s.rdb.Decr(ctx, key).Result(); err == nil && v < 0 {
			_ = s.rdb.Set(ctx, key, 0, 30*24*time.Hour).Err()
		}
	}
	return nil
}

func (s *Service) MarkAllRead(ctx context.Context, userID int64) error {
	if err := s.repo.MarkAllRead(userID); err != nil {
		return err
	}
	if s.rdb != nil {
		_ = s.rdb.Set(ctx, unreadKey+itoa(userID), 0, 30*24*time.Hour).Err()
	}
	return nil
}
