package auth

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"time"

	"github.com/hibiken/asynq"
	"github.com/redis/go-redis/v9"
	"gorm.io/gorm"

	"bbs/internal/config"
	"bbs/internal/mailer"
	"bbs/internal/model"
	"bbs/internal/response"
	"bbs/internal/task"
	"bbs/internal/validation"
)

const (
	tokenTTL15m      = 15 * time.Minute
	tokenTTL30d      = 30 * 24 * time.Hour
	verifyEmailTTL   = 24 * time.Hour
	resetPasswordTTL = 30 * time.Minute
	verifyEmailKey   = "auth:email_verify:"
	resetPasswordKey = "auth:reset:"
)

type Service struct {
	repo *Repo
	rdb  *redis.Client
	cfg  *config.Config
	task *asynq.Client
}

func NewService(db *gorm.DB, rdb *redis.Client, cfg *config.Config, taskClient *asynq.Client) *Service {
	return &Service{repo: NewRepo(db), rdb: rdb, cfg: cfg, task: taskClient}
}

func randomToken() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

func (s *Service) Register(ctx context.Context, p RegisterParams) (*model.User, error) {
	if !validation.IsUsernameValid(p.Username) {
		return nil, response.NewError("username_invalid", "用户名需为 3-20 位字母、数字或下划线,且不能以下划线开头或结尾", 400)
	}
	if _, err := s.repo.FindUserByUsername(p.Username); err == nil {
		return nil, response.NewError("username_taken", "用户名已被占用", 409)
	} else if !errors.Is(err, ErrNotFound) {
		return nil, err
	}
	if _, err := s.repo.FindUserByEmail(p.Email); err == nil {
		return nil, response.NewError("email_taken", "邮箱已被注册", 409)
	} else if !errors.Is(err, ErrNotFound) {
		return nil, err
	}
	hash, err := HashPassword(p.Password)
	if err != nil {
		return nil, err
	}
	user := &model.User{
		Username:     p.Username,
		Email:        p.Email,
		PasswordHash: hash,
		Role:         "user",
		Status:       "normal",
	}
	if err := s.repo.CreateUser(user); err != nil {
		return nil, err
	}
	if s.cfg.EmailVerificationRequired {
		token, err := randomToken()
		if err != nil {
			return nil, err
		}
		if err := s.rdb.Set(ctx, verifyEmailKey+token, user.ID, verifyEmailTTL).Err(); err != nil {
			return nil, err
		}
		if s.task != nil {
			payload, _ := json.Marshal(map[string]string{
				"to": user.Email, "subject": "验证您的邮箱",
				"html": mailer.VerifyEmailHTML(s.cfg.AppBaseURL, token),
			})
			_, _ = s.task.Enqueue(asynq.NewTask(task.TypeSendMail, payload))
		}
	}
	return user, nil
}

func (s *Service) VerifyEmail(ctx context.Context, token string) error {
	val, err := s.rdb.Get(ctx, verifyEmailKey+token).Int64()
	if err == redis.Nil {
		return response.NewError("verify_token_invalid", "验证链接无效或已过期", 400)
	}
	if err != nil {
		return err
	}
	if err := s.repo.SetEmailVerified(val, time.Now()); err != nil {
		return err
	}
	return s.rdb.Del(ctx, verifyEmailKey+token).Err()
}
