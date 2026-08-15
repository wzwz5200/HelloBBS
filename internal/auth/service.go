package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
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
	if s.cfg.CaptchaEnabled {
		if !VerifyCaptcha(s.rdb, p.CaptchaID, p.CaptchaCode) {
			return nil, response.NewError("captcha_invalid", "验证码错误", 400)
		}
	}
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

func hashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func (s *Service) issueTokens(ctx context.Context, user *model.User, userAgent, ip string) (string, string, error) {
	access, err := GenerateAccessToken(user.ID, user.Role, s.cfg.JWTSecret, s.cfg.AccessTokenTTL)
	if err != nil {
		return "", "", err
	}
	raw, err := randomToken()
	if err != nil {
		return "", "", err
	}
	rt := &model.RefreshToken{
		UserID:    user.ID,
		TokenHash: hashToken(raw),
		ExpiresAt: time.Now().Add(s.cfg.RefreshTokenTTL),
		UserAgent: userAgent,
		IP:        ip,
	}
	if err := s.repo.CreateRefreshToken(rt); err != nil {
		return "", "", err
	}
	return access, raw, nil
}

func (s *Service) Login(ctx context.Context, p LoginParams) (string, string, error) {
	if s.cfg.CaptchaEnabled {
		if !VerifyCaptcha(s.rdb, p.CaptchaID, p.CaptchaCode) {
			return "", "", response.NewError("captcha_invalid", "验证码错误", 400)
		}
	}
	user, err := s.repo.FindUserByUsername(p.UsernameOrEmail)
	if errors.Is(err, ErrNotFound) {
		user, err = s.repo.FindUserByEmail(p.UsernameOrEmail)
	}
	if errors.Is(err, ErrNotFound) {
		return "", "", response.NewError("auth_invalid", "用户名或密码错误", 401)
	}
	if err != nil {
		return "", "", err
	}
	if user.Status == "banned" {
		return "", "", response.NewError("account_banned", "账号已被封禁", 403)
	}
	ok, err := VerifyPassword(user.PasswordHash, p.Password)
	if err != nil || !ok {
		return "", "", response.NewError("auth_invalid", "用户名或密码错误", 401)
	}
	return s.issueTokens(ctx, user, p.UserAgent, p.IP)
}

func (s *Service) Refresh(ctx context.Context, raw string) (string, string, error) {
	rt, err := s.repo.FindRefreshTokenByHash(hashToken(raw))
	if err != nil {
		return "", "", response.NewError("refresh_invalid", "刷新令牌无效", 401)
	}
	if rt.RevokedAt != nil || time.Now().After(rt.ExpiresAt) {
		return "", "", response.NewError("refresh_invalid", "刷新令牌已失效", 401)
	}
	now := time.Now()
	if err := s.repo.RevokeRefreshToken(rt.ID, now); err != nil {
		return "", "", err
	}
	user, err := s.repo.FindUserByID(rt.UserID)
	if err != nil {
		return "", "", err
	}
	if user.Status == "banned" {
		return "", "", response.NewError("account_banned", "账号已被封禁", 403)
	}
	return s.issueTokens(ctx, user, rt.UserAgent, rt.IP)
}

func (s *Service) Logout(ctx context.Context, raw string) error {
	rt, err := s.repo.FindRefreshTokenByHash(hashToken(raw))
	if err != nil {
		return response.NewError("refresh_invalid", "刷新令牌无效", 401)
	}
	return s.repo.RevokeRefreshToken(rt.ID, time.Now())
}

func (s *Service) ForgotPassword(ctx context.Context, email string) error {
	user, err := s.repo.FindUserByEmail(email)
	if errors.Is(err, ErrNotFound) {
		return nil // 防止邮箱枚举
	}
	if err != nil {
		return err
	}
	token, err := randomToken()
	if err != nil {
		return err
	}
	if err := s.rdb.Set(ctx, resetPasswordKey+token, user.ID, resetPasswordTTL).Err(); err != nil {
		return err
	}
	if s.task != nil {
		payload, _ := json.Marshal(map[string]string{
			"to": user.Email, "subject": "重置密码",
			"html": mailer.ResetPasswordHTML(s.cfg.AppBaseURL, token),
		})
		_, _ = s.task.Enqueue(asynq.NewTask(task.TypeSendMail, payload))
	}
	return nil
}

func (s *Service) ResetPassword(ctx context.Context, token, newPassword string) error {
	val, err := s.rdb.Get(ctx, resetPasswordKey+token).Int64()
	if err == redis.Nil {
		return response.NewError("reset_token_invalid", "重置链接无效或已过期", 400)
	}
	if err != nil {
		return err
	}
	hash, err := HashPassword(newPassword)
	if err != nil {
		return err
	}
	if err := s.repo.UpdatePassword(val, hash); err != nil {
		return err
	}
	if err := s.repo.RevokeAllUserRefreshTokens(val, time.Now()); err != nil {
		return err
	}
	return s.rdb.Del(ctx, resetPasswordKey+token).Err()
}

func (s *Service) ChangePassword(ctx context.Context, userID int64, oldPassword, newPassword string) error {
	user, err := s.repo.FindUserByID(userID)
	if err == ErrNotFound {
		return response.NewError("user_not_found", "用户不存在", 404)
	}
	if err != nil {
		return err
	}
	ok, err := VerifyPassword(user.PasswordHash, oldPassword)
	if err != nil || !ok {
		return response.NewError("old_password_invalid", "原密码错误", 400)
	}
	hash, err := HashPassword(newPassword)
	if err != nil {
		return err
	}
	if err := s.repo.UpdatePassword(userID, hash); err != nil {
		return err
	}
	return s.repo.RevokeAllUserRefreshTokens(userID, time.Now())
}

func (s *Service) ResendVerification(ctx context.Context, email string) error {
	user, err := s.repo.FindUserByEmail(email)
	if errors.Is(err, ErrNotFound) {
		return nil // 防止邮箱枚举
	}
	if err != nil {
		return err
	}
	if user.EmailVerifiedAt != nil || !s.cfg.EmailVerificationRequired {
		return nil
	}
	token, err := randomToken()
	if err != nil {
		return err
	}
	if err := s.rdb.Set(ctx, verifyEmailKey+token, user.ID, verifyEmailTTL).Err(); err != nil {
		return err
	}
	if s.task != nil {
		payload, _ := json.Marshal(map[string]string{
			"to": user.Email, "subject": "验证您的邮箱",
			"html": mailer.VerifyEmailHTML(s.cfg.AppBaseURL, token),
		})
		_, _ = s.task.Enqueue(asynq.NewTask(task.TypeSendMail, payload))
	}
	return nil
}
