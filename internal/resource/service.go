package resource

import (
	"context"
	"errors"
	"strings"

	"gorm.io/gorm"

	"bbs/internal/points"
	"bbs/internal/response"
)

type Service struct {
	db     *gorm.DB
	repo   *Repo
	points *points.Service
}

func NewService(db *gorm.DB, pointsSvc *points.Service) *Service {
	return &Service{db: db, repo: NewRepo(db), points: pointsSvc}
}

func (s *Service) validate(in *ResourceInput) error {
	switch in.Type {
	case "file":
		if in.FileAttachmentID == nil {
			return response.NewError("resource_invalid", "文件资源缺少附件", 400)
		}
	case "link":
		if strings.TrimSpace(in.ExternalURL) == "" {
			return response.NewError("resource_invalid", "链接资源缺少地址", 400)
		}
	case "text":
		if strings.TrimSpace(in.TextContent) == "" {
			return response.NewError("resource_invalid", "文本资源缺少内容", 400)
		}
	default:
		return response.NewError("resource_invalid", "资源类型无效", 400)
	}
	if in.Price < 0 {
		return response.NewError("resource_invalid", "价格不能为负", 400)
	}
	return nil
}

func (s *Service) SaveTx(tx *gorm.DB, threadID int64, in *ResourceInput) error {
	if err := s.validate(in); err != nil {
		return err
	}
	return s.repo.SaveTx(tx, threadID, in)
}

func (s *Service) DeleteTx(tx *gorm.DB, threadID int64) error {
	return s.repo.DeleteTx(tx, threadID)
}

func (s *Service) DTO(ctx context.Context, threadID, userID int64, isAuthor bool) (*ResourceDTO, error) {
	res, err := s.repo.FindByThreadID(threadID)
	if errors.Is(err, ErrNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	dto := &ResourceDTO{Type: res.ResourceType, Price: res.Price}
	locked := res.Price > 0 && !isAuthor
	if locked {
		purchased, err := s.repo.PurchaseExists(threadID, userID)
		if err != nil {
			return nil, err
		}
		locked = !purchased
	}
	dto.Locked = locked
	if !locked {
		dto.FileAttachmentID = res.FileAttachmentID
		dto.ExternalURL = res.ExternalURL
		dto.TextContent = res.TextContent
	}
	return dto, nil
}

func (s *Service) Unlock(ctx context.Context, threadID, userID int64) (*ResourceDTO, error) {
	res, err := s.repo.FindByThreadID(threadID)
	if errors.Is(err, ErrNotFound) {
		return nil, response.NewError("resource_not_found", "帖子没有资源", 404)
	}
	if err != nil {
		return nil, err
	}
	if res.Price <= 0 {
		return s.DTO(ctx, threadID, userID, false)
	}
	authorID, err := s.repo.ThreadAuthor(threadID)
	if err != nil {
		return nil, err
	}
	if userID == authorID {
		return s.DTO(ctx, threadID, userID, true)
	}
	purchased, err := s.repo.PurchaseExists(threadID, userID)
	if err != nil {
		return nil, err
	}
	if purchased {
		return s.DTO(ctx, threadID, userID, false)
	}
	err = s.db.Transaction(func(tx *gorm.DB) error {
		if err := s.points.DeductTx(tx, userID, res.Price, "thread", threadID); err != nil {
			return err
		}
		return s.repo.CreatePurchaseTx(tx, threadID, res.FileAttachmentID, userID, res.Price)
	})
	if err != nil {
		return nil, err
	}
	return s.DTO(ctx, threadID, userID, false)
}

func (s *Service) CheckFileAccess(ctx context.Context, attachmentID, userID int64) (bool, error) {
	res, err := s.repo.FindByAttachmentID(attachmentID)
	if errors.Is(err, ErrNotFound) {
		return true, nil
	}
	if err != nil {
		return false, err
	}
	if res.Price <= 0 {
		return true, nil
	}
	if userID == 0 {
		return false, nil
	}
	authorID, err := s.repo.ThreadAuthor(res.ThreadID)
	if err != nil {
		return false, err
	}
	if userID == authorID {
		return true, nil
	}
	return s.repo.PurchaseExists(res.ThreadID, userID)
}
