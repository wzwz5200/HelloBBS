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
	"time"

	"gorm.io/gorm"

	"bbs/internal/auth"
	"bbs/internal/config"
	"bbs/internal/model"
	"bbs/internal/response"
)

type Service struct {
	db        *gorm.DB
	uploadDir string
}

func NewService(db *gorm.DB, cfg *config.Config) *Service {
	return &Service{db: db, uploadDir: cfg.UploadDir}
}

type PublicUserDTO struct {
	ID        int64     `json:"id"`
	Username  string    `json:"username"`
	Role      string    `json:"role"`
	Status    string    `json:"status"`
	AvatarURL string    `json:"avatar_url"`
	Bio       string    `json:"bio"`
	CreatedAt time.Time `json:"created_at"`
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
	return &PublicUserDTO{
		ID: u.ID, Username: u.Username, Role: u.Role, Status: u.Status,
		AvatarURL: u.AvatarURL, Bio: u.Bio, CreatedAt: u.CreatedAt,
	}, nil
}

func (s *Service) UpdateProfile(ctx context.Context, userID int64, bio string) error {
	if len([]rune(bio)) > 500 {
		return response.NewError("bio_too_long", "签名不能超过 500 字", 400)
	}
	return s.db.WithContext(ctx).Model(&model.User{}).Where("id = ?", userID).Update("bio", bio).Error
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
