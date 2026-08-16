package user

import (
	"context"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"gorm.io/gorm"

	"bbs/internal/auth"
	"bbs/internal/config"
	"bbs/internal/model"
	"bbs/internal/points"
	"bbs/internal/response"
	"bbs/internal/validation"
)

type Service struct {
	db        *gorm.DB
	uploadDir string
	points    *points.Service
}

func NewService(db *gorm.DB, cfg *config.Config, pointsSvc ...*points.Service) *Service {
	s := &Service{db: db, uploadDir: cfg.UploadDir}
	if len(pointsSvc) > 0 {
		s.points = pointsSvc[0]
	}
	return s
}

type PublicUserDTO struct {
	ID           int64     `json:"id"`
	Username     string    `json:"username"`
	Role         string    `json:"role"`
	Status       string    `json:"status"`
	AvatarURL    string    `json:"avatar_url"`
	Bio          string    `json:"bio"`
	PointsBalance int      `json:"points_balance"`
	TotalEarned  int       `json:"total_earned"`
	Level        int       `json:"level"`
	LevelTitle   string    `json:"level_title"`
	CreatedAt    time.Time `json:"created_at"`
}

type UpdateProfileParams struct {
	Username *string
	Bio      *string
}

func (s *Service) GetProfile(ctx context.Context, userID int64) (*model.User, error) {
	var u model.User
	if err := s.db.WithContext(ctx).First(&u, userID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, response.NewError("user_not_found", "用户不存在", 404)
		}
		return nil, err
	}
	return &u, nil
}

func (s *Service) GetPublicProfile(ctx context.Context, userID int64) (*PublicUserDTO, error) {
	u, err := s.GetProfile(ctx, userID)
	if err != nil {
		return nil, err
	}
	dto := &PublicUserDTO{
		ID: u.ID, Username: u.Username, Role: u.Role, Status: u.Status,
		AvatarURL: u.AvatarURL, Bio: u.Bio, CreatedAt: u.CreatedAt,
		PointsBalance: u.PointsBalance, TotalEarned: u.TotalEarned,
	}
	if s.points != nil {
		if p, err := s.points.Profile(ctx, userID); err == nil {
			dto.Level = p.Level
			dto.LevelTitle = p.LevelTitle
		}
	}
	return dto, nil
}

func (s *Service) UpdateProfile(ctx context.Context, userID int64, p UpdateProfileParams) (*model.User, error) {
	u, err := s.GetProfile(ctx, userID)
	if err != nil {
		return nil, err
	}
	updates := map[string]any{}
	if p.Username != nil {
		name := strings.TrimSpace(*p.Username)
		if !validation.IsUsernameValid(name) {
			return nil, response.NewError("username_invalid", "用户名需为 3-20 位字母、数字或下划线,且不能以下划线开头或结尾", 400)
		}
		if name != u.Username {
			var n int64
			if err := s.db.WithContext(ctx).Model(&model.User{}).
				Where("username = ? AND id <> ?", name, userID).Count(&n).Error; err != nil {
				return nil, err
			}
			if n > 0 {
				return nil, response.NewError("username_taken", "用户名已被占用", 409)
			}
			updates["username"] = name
		}
	}
	if p.Bio != nil {
		bio := strings.TrimSpace(*p.Bio)
		if len([]rune(bio)) > 500 {
			return nil, response.NewError("bio_too_long", "签名不能超过 500 字", 400)
		}
		updates["bio"] = bio
	}
	if len(updates) == 0 {
		return u, nil
	}
	if err := s.db.WithContext(ctx).Model(&model.User{}).
		Where("id = ?", userID).Updates(updates).Error; err != nil {
		return nil, err
	}
	return s.GetProfile(ctx, userID)
}

func (s *Service) SaveAvatar(ctx context.Context, userID int64, file multipart.File, header *multipart.FileHeader) (string, error) {
	if header.Size > 2*1024*1024 {
		return "", response.NewError("avatar_too_large", "头像不能超过 2MB", 400)
	}
	buf := make([]byte, 512)
	n, err := file.Read(buf)
	if err != nil && err != io.EOF {
		return "", err
	}
	ctype := http.DetectContentType(buf[:n])
	ext, ok := map[string]string{
		"image/jpeg": ".jpg", "image/png": ".png", "image/gif": ".gif", "image/webp": ".webp",
	}[ctype]
	if !ok {
		return "", response.NewError("avatar_type_invalid", "仅支持 jpg/png/gif/webp 图片", 400)
	}
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return "", err
	}
	dir := filepath.Join(s.uploadDir, "avatars")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	filename := fmt.Sprintf("u%d-%d%s", userID, time.Now().UnixNano(), ext)
	dst, err := os.Create(filepath.Join(dir, filename))
	if err != nil {
		return "", err
	}
	defer dst.Close()
	if _, err := io.Copy(dst, file); err != nil {
		return "", err
	}
	url := "/uploads/avatars/" + filename
	if err := s.db.WithContext(ctx).Model(&model.User{}).Where("id = ?", userID).Update("avatar_url", url).Error; err != nil {
		return "", err
	}
	return url, nil
}

// CreateTestUser 仅用于集成测试:直接插入测试账号并返回其 ID。
func (s *Service) CreateTestUser(username string) (int64, error) {
	hash, _ := auth.HashPassword("Password123")
	u := &model.User{
		Username: username, Email: username + "@example.com",
		PasswordHash: hash, Role: "user", Status: "normal",
	}
	if err := s.db.Create(u).Error; err != nil {
		return 0, err
	}
	return u.ID, nil
}
