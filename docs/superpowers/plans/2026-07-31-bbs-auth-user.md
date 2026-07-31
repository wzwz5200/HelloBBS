# BBS 第一期 · 计划 2:用户与认证 Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 实现用户体系(auth/user 领域):注册、登录、刷新/撤销令牌、邮箱验证、找回密码、图形验证码、个人资料、头像上传,以及配套的 JWT 鉴权中间件、SMTP 邮件发送与异步邮件任务。

**Architecture:** 在计划 1 的骨架之上,新增 `internal/auth`、`internal/user`、`internal/mailer`、`internal/model`、`internal/validation` 包。auth 领域负责凭证与令牌,user 领域负责资料与头像,邮件一律通过 asynq 异步发送(未配置 SMTP 时用 NoopMailer 跳过并记日志,保证开发/测试环境可运行)。令牌采用短时 access(JWT)+ 可撤销 refresh(哈希入库)双令牌;验证码/邮箱验证/找回密码的一次性令牌存 Redis(天然 TTL)。

**Tech Stack:** 计划 1 全部依赖 + golang.org/x/image(验证码图片绘制)。users、refresh_tokens 表已在计划 1 迁移中创建,本计划不新增迁移。

---

### Task 1: 密码哈希(argon2id)

**Files:**
- Create: `internal/auth/password.go`
- Test: `internal/auth/password_test.go`

- [ ] **Step 1: 写失败测试**

```go
package auth

import "testing"

func TestHashAndVerify(t *testing.T) {
	hash, err := HashPassword("P@ssw0rd123")
	if err != nil {
		t.Fatalf("HashPassword() error = %v", err)
	}
	if hash == "P@ssw0rd123" {
		t.Fatal("哈希不应等于明文")
	}
	ok, err := VerifyPassword(hash, "P@ssw0rd123")
	if err != nil {
		t.Fatalf("VerifyPassword() error = %v", err)
	}
	if !ok {
		t.Error("正确密码应验证通过")
	}
	ok, _ = VerifyPassword(hash, "wrong-password")
	if ok {
		t.Error("错误密码不应验证通过")
	}
}

func TestVerifyRejectsMalformed(t *testing.T) {
	if _, err := VerifyPassword("not-a-hash", "x"); err == nil {
		t.Error("畸形哈希应返回错误")
	}
}

func TestHashIsUnique(t *testing.T) {
	h1, _ := HashPassword("same-password")
	h2, _ := HashPassword("same-password")
	if h1 == h2 {
		t.Error("同一密码两次哈希不应相同(盐随机)")
	}
}
```

- [ ] **Step 2: 运行确认失败**

Run: `go test ./internal/auth/ -run TestHash -v`

Expected: FAIL,`undefined: HashPassword`。

- [ ] **Step 3: 实现密码哈希**

```go
package auth

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"

	"golang.org/x/crypto/argon2"
)

const (
	argonTime    = 1
	argonMemory  = 64 * 1024 // 64MB
	argonThreads = 2
	argonKeyLen  = 32
	saltLen      = 16
)

func HashPassword(password string) (string, error) {
	salt := make([]byte, saltLen)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	hash := argon2.IDKey([]byte(password), salt, argonTime, argonMemory, argonThreads, argonKeyLen)
	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s",
		argon2.Version, argonMemory, argonTime, argonThreads,
		base64.RawStdEncoding.EncodeToString(salt),
		base64.RawStdEncoding.EncodeToString(hash)), nil
}

func VerifyPassword(encoded, password string) (bool, error) {
	parts := strings.Split(encoded, "$")
	if len(parts) != 6 || parts[1] != "argon2id" {
		return false, errors.New("无效的密码哈希格式")
	}
	var memory, timeIterations, threads uint32
	if _, err := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &memory, &timeIterations, &threads); err != nil {
		return false, err
	}
	salt, err := base64.RawStdEncoding.DecodeString(parts[4])
	if err != nil {
		return false, err
	}
	expected, err := base64.RawStdEncoding.DecodeString(parts[5])
	if err != nil {
		return false, err
	}
	actual := argon2.IDKey([]byte(password), salt, timeIterations, memory, uint8(threads), uint32(len(expected)))
	return subtle.ConstantTimeCompare(actual, expected) == 1, nil
}
```

- [ ] **Step 4: 运行确认通过**

Run: `go test ./internal/auth/ -v`

Expected: 3 个测试全部 PASS。

- [ ] **Step 5: 提交**

```bash
git add internal/auth/
git commit -m "feat: 密码哈希(argon2id)"
```

---

### Task 2: JWT 令牌签发与解析

**Files:**
- Create: `internal/auth/token.go`
- Test: `internal/auth/token_test.go`

- [ ] **Step 1: 写失败测试**

```go
package auth

import (
	"testing"
	"time"
)

func TestAccessTokenRoundTrip(t *testing.T) {
	token, err := GenerateAccessToken(42, "user", "secret", 15*time.Minute)
	if err != nil {
		t.Fatalf("GenerateAccessToken() error = %v", err)
	}
	claims, err := ParseAccessToken(token, "secret")
	if err != nil {
		t.Fatalf("ParseAccessToken() error = %v", err)
	}
	if claims.UserID != 42 {
		t.Errorf("UserID = %d, want 42", claims.UserID)
	}
	if claims.Role != "user" {
		t.Errorf("Role = %q, want user", claims.Role)
	}
}

func TestAccessTokenWrongSecret(t *testing.T) {
	token, _ := GenerateAccessToken(1, "user", "secret-a", time.Minute)
	if _, err := ParseAccessToken(token, "secret-b"); err == nil {
		t.Error("错误密钥应解析失败")
	}
}

func TestAccessTokenExpired(t *testing.T) {
	token, _ := GenerateAccessToken(1, "user", "secret", -time.Minute)
	if _, err := ParseAccessToken(token, "secret"); err == nil {
		t.Error("过期令牌应解析失败")
	}
}
```

- [ ] **Step 2: 运行确认失败**

Run: `go test ./internal/auth/ -run TestAccessToken -v`

Expected: FAIL,`undefined: GenerateAccessToken`。

- [ ] **Step 3: 实现令牌**

```go
package auth

import (
	"errors"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

type Claims struct {
	UserID int64  `json:"uid"`
	Role   string `json:"role"`
	jwt.RegisteredClaims
}

func GenerateAccessToken(userID int64, role, secret string, ttl time.Duration) (string, error) {
	claims := Claims{
		UserID: userID,
		Role:   role,
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(ttl)),
			IssuedAt:  jwt.NewNumericDate(time.Now()),
		},
	}
	return jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString([]byte(secret))
}

func ParseAccessToken(tokenString, secret string) (*Claims, error) {
	claims := &Claims{}
	token, err := jwt.ParseWithClaims(tokenString, claims, func(t *jwt.Token) (any, error) {
		if t.Method != jwt.SigningMethodHS256 {
			return nil, errors.New("非预期的签名算法")
		}
		return []byte(secret), nil
	})
	if err != nil {
		return nil, err
	}
	if !token.Valid {
		return nil, errors.New("令牌无效")
	}
	return claims, nil
}
```

- [ ] **Step 4: 运行确认通过**

Run: `go test ./internal/auth/ -v`

Expected: 全部 PASS。

- [ ] **Step 5: 提交**

```bash
git add internal/auth/token.go internal/auth/token_test.go
git commit -m "feat: JWT 令牌签发与解析"
```

---

### Task 3: JWT 鉴权中间件

**Files:**
- Create: `internal/middleware/jwt.go`
- Test: `internal/middleware/jwt_test.go`

- [ ] **Step 1: 写失败测试**

```go
package middleware

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gofiber/fiber/v3"

	"bbs/internal/auth"
	"bbs/internal/response"
)

const testSecret = "test-secret"

func jwtApp() *fiber.App {
	app := fiber.New()
	app.Use(AuthRequired(testSecret))
	app.Get("/me", func(c fiber.Ctx) error {
		return response.OK(c, map[string]any{
			"user_id": UserID(c),
			"role":    Role(c),
		})
	})
	return app
}

func TestAuthRequiredMissingHeader(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/me", nil)
	resp, err := jwtApp().Test(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401", resp.StatusCode)
	}
}

func TestAuthRequiredValidToken(t *testing.T) {
	token, _ := auth.GenerateAccessToken(7, "user", testSecret, time.Minute)
	req := httptest.NewRequest(http.MethodGet, "/me", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := jwtApp().Test(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}
	var env response.Envelope
	_ = json.NewDecoder(resp.Body).Decode(&env)
	data, ok := env.Data.(map[string]any)
	if !ok || data["user_id"] != float64(7) || data["role"] != "user" {
		t.Errorf("Data = %v, want user_id=7 role=user", env.Data)
	}
}

func TestAuthRequiredInvalidToken(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/me", nil)
	req.Header.Set("Authorization", "Bearer not-a-jwt")
	resp, err := jwtApp().Test(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401", resp.StatusCode)
	}
}
```

- [ ] **Step 2: 运行确认失败**

Run: `go test ./internal/middleware/ -run TestAuthRequired -v`

Expected: FAIL,`undefined: AuthRequired`。

- [ ] **Step 3: 实现中间件**

```go
package middleware

import (
	"strings"

	"github.com/gofiber/fiber/v3"

	"bbs/internal/auth"
	"bbs/internal/response"
)

const (
	LocalsUserID = "user_id"
	LocalsRole   = "role"
)

func AuthRequired(secret string) fiber.Handler {
	return func(c fiber.Ctx) error {
		header := c.Get("Authorization")
		if !strings.HasPrefix(header, "Bearer ") {
			return response.WriteError(c, response.NewError("auth_required", "请先登录", fiber.StatusUnauthorized))
		}
		token := strings.TrimSpace(strings.TrimPrefix(header, "Bearer "))
		claims, err := auth.ParseAccessToken(token, secret)
		if err != nil {
			return response.WriteError(c, response.NewError("auth_invalid", "登录状态无效或已过期", fiber.StatusUnauthorized))
		}
		c.Locals(LocalsUserID, claims.UserID)
		c.Locals(LocalsRole, claims.Role)
		return c.Next()
	}
}

func UserID(c fiber.Ctx) int64 {
	if v, ok := c.Locals(LocalsUserID).(int64); ok {
		return v
	}
	return 0
}

func Role(c fiber.Ctx) string {
	if v, ok := c.Locals(LocalsRole).(string); ok {
		return v
	}
	return ""
}
```

- [ ] **Step 4: 运行确认通过**

Run: `go test ./internal/middleware/ -run TestAuthRequired -v`

Expected: 3 个测试全部 PASS。

- [ ] **Step 5: 提交**

```bash
git add internal/middleware/jwt.go internal/middleware/jwt_test.go
git commit -m "feat: JWT 鉴权中间件"
```

---

### Task 4: 邮件发送(mailer)

**Files:**
- Create: `internal/mailer/mailer.go`
- Create: `internal/mailer/templates.go`
- Test: `internal/mailer/mailer_test.go`

- [ ] **Step 1: 写失败测试**

```go
package mailer

import (
	"io"
	"log/slog"
	"strings"
	"testing"

	"bbs/internal/config"
)

func TestNewReturnsNoopWithoutSMTP(t *testing.T) {
	m := New(&config.Config{}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err := m.Send("a@example.com", "测试", "<p>hi</p>"); err != nil {
		t.Fatalf("Send() error = %v", err)
	}
}

func TestVerifyEmailHTML(t *testing.T) {
	html := VerifyEmailHTML("http://localhost:8080", "tok123")
	if !strings.Contains(html, "tok123") || !strings.Contains(html, "http://localhost:8080") {
		t.Errorf("验证邮件链接缺失 token 或 baseURL: %s", html)
	}
}

func TestResetPasswordHTML(t *testing.T) {
	html := ResetPasswordHTML("http://localhost:8080", "tok456")
	if !strings.Contains(html, "tok456") {
		t.Errorf("重置邮件链接缺失 token: %s", html)
	}
}
```

- [ ] **Step 2: 运行确认失败**

Run: `go test ./internal/mailer/ -v`

Expected: FAIL,`undefined: New`。

- [ ] **Step 3: 实现邮件发送**

```go
package mailer

import (
	"fmt"
	"log/slog"
	"net/smtp"

	"bbs/internal/config"
)

type Mailer interface {
	Send(to, subject, htmlBody string) error
}

type SMTPMailer struct {
	host     string
	port     int
	user     string
	password string
	from     string
	log      *slog.Logger
}

func New(cfg *config.Config, log *slog.Logger) Mailer {
	if cfg.SMTPHost == "" {
		return &NoopMailer{log: log}
	}
	return &SMTPMailer{
		host:     cfg.SMTPHost,
		port:     cfg.SMTPPort,
		user:     cfg.SMTPUser,
		password: cfg.SMTPPassword,
		from:     cfg.SMTPFrom,
		log:      log,
	}
}

func (m *SMTPMailer) Send(to, subject, htmlBody string) error {
	addr := fmt.Sprintf("%s:%d", m.host, m.port)
	msg := fmt.Sprintf("From: %s\r\nTo: %s\r\nSubject: %s\r\nMIME-Version: 1.0\r\nContent-Type: text/html; charset=UTF-8\r\n\r\n%s",
		m.from, to, subject, htmlBody)
	var auth smtp.Auth
	if m.user != "" {
		auth = smtp.PlainAuth("", m.user, m.password, m.host)
	}
	m.log.Info("mail_send", "to", to, "subject", subject)
	return smtp.SendMail(addr, auth, m.from, []string{to}, []byte(msg))
}

type NoopMailer struct{ log *slog.Logger }

func (m *NoopMailer) Send(to, subject, htmlBody string) error {
	m.log.Info("mail_skipped", "to", to, "subject", subject)
	return nil
}
```

- [ ] **Step 4: 实现邮件模板**

```go
package mailer

import "fmt"

func VerifyEmailHTML(appBaseURL, token string) string {
	link := fmt.Sprintf("%s/api/v1/auth/verify-email?token=%s", appBaseURL, token)
	return fmt.Sprintf("<p>请点击以下链接验证邮箱:</p><p><a href=\"%s\">%s</a></p>", link, link)
}

func ResetPasswordHTML(appBaseURL, token string) string {
	link := fmt.Sprintf("%s/api/v1/auth/reset-password?token=%s", appBaseURL, token)
	return fmt.Sprintf("<p>请点击以下链接重置密码(30 分钟内有效):</p><p><a href=\"%s\">%s</a></p>", link, link)
}
```

- [ ] **Step 5: 运行确认通过**

Run: `go test ./internal/mailer/ -v`

Expected: 3 个测试全部 PASS。

- [ ] **Step 6: 提交**

```bash
git add internal/mailer/
git commit -m "feat: 邮件发送(mailer)"
```

---

### Task 5: 异步邮件任务(task)

**Files:**
- Modify: `internal/task/task.go`(追加任务类型与处理器)
- Modify: `cmd/worker/main.go`(注册邮件处理器)
- Test: `internal/task/task_test.go`(追加测试)

- [ ] **Step 1: 追加失败测试**

```go
package task

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/hibiken/asynq"
)

type fakeMailer struct{ got map[string]string }

func (f *fakeMailer) Send(to, subject, html string) error {
	f.got = map[string]string{"to": to, "subject": subject, "html": html}
	return nil
}

func TestSendMailPayloadRoundTrip(t *testing.T) {
	payload, err := json.Marshal(SendMailPayload{To: "a@b.com", Subject: "s", HTML: "<p>h</p>"})
	if err != nil {
		t.Fatal(err)
	}
	var p SendMailPayload
	if err := json.Unmarshal(payload, &p); err != nil {
		t.Fatal(err)
	}
	if p.To != "a@b.com" || p.Subject != "s" || p.HTML != "<p>h</p>" {
		t.Errorf("payload roundtrip 失败: %+v", p)
	}
}

func TestHandleSendMail(t *testing.T) {
	payload, _ := json.Marshal(SendMailPayload{To: "a@b.com", Subject: "hi", HTML: "<p>x</p>"})
	mailer := &fakeMailer{}
	handler := HandleSendMail(mailer)
	if err := handler(context.Background(), asynq.NewTask(TypeSendMail, payload)); err != nil {
		t.Fatalf("HandleSendMail() error = %v", err)
	}
	if mailer.got["to"] != "a@b.com" || mailer.got["subject"] != "hi" {
		t.Errorf("mailer 未收到正确参数: %v", mailer.got)
	}
}

func TestEnqueueSendMailRejectsEmpty(t *testing.T) {
	if err := EnqueueSendMail(nil, "", "", ""); err == nil {
		t.Error("空收件人应返回错误")
	}
	if !strings.Contains(EnqueueSendMail(nil, "a@b.com", "", "").Error(), "nil") {
		t.Error("nil client 应返回包含 nil 的错误")
	}
}
```

- [ ] **Step 2: 运行确认失败**

Run: `go test ./internal/task/ -run TestSendMail -v`

Expected: FAIL,`undefined: SendMailPayload`。

- [ ] **Step 3: 实现任务类型与处理器**

追加到 `internal/task/task.go`:

```go
package task

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/hibiken/asynq"

	"bbs/internal/mailer"
)

const TypeSendMail = "mail:send"

type SendMailPayload struct {
	To      string `json:"to"`
	Subject string `json:"subject"`
	HTML    string `json:"html"`
}

func EnqueueSendMail(client *asynq.Client, to, subject, html string) error {
	if client == nil {
		return errors.New("asynq client 为 nil")
	}
	if to == "" {
		return errors.New("收件人为空")
	}
	payload, err := json.Marshal(SendMailPayload{To: to, Subject: subject, HTML: html})
	if err != nil {
		return err
	}
	_, err = client.Enqueue(asynq.NewTask(TypeSendMail, payload))
	return err
}

func HandleSendMail(m mailer.Mailer) asynq.HandlerFunc {
	return func(ctx context.Context, t *asynq.Task) error {
		var p SendMailPayload
		if err := json.Unmarshal(t.Payload(), &p); err != nil {
			return err
		}
		return m.Send(p.To, p.Subject, p.HTML)
	}
}
```

注意:原文件已有 `package task` 声明,合并时去掉重复的包声明与已有 import。

- [ ] **Step 4: worker 注册处理器**

修改 `cmd/worker/main.go`,在 `NewMux()` 后追加注册:

```go
	mux.HandleFunc(task.TypeSendMail, task.HandleSendMail(mailer.New(cfg, logger)))
```

并给 imports 增加 `"bbs/internal/mailer"`。

- [ ] **Step 5: 运行确认通过**

Run: `go test ./internal/task/ -v && go build ./cmd/worker/`

Expected: 全部 PASS,worker 编译通过。

- [ ] **Step 6: 提交**

```bash
git add internal/task/ cmd/worker/
git commit -m "feat: 异步邮件任务"
```

---

### Task 6: 注册与邮箱验证

**Files:**
- Create: `internal/model/user.go`
- Create: `internal/model/refresh_token.go`
- Create: `internal/validation/validation.go`
- Create: `internal/auth/dto.go`
- Create: `internal/auth/repo.go`
- Create: `internal/auth/service.go`
- Create: `internal/auth/handler.go`
- Test: `internal/auth/register_test.go`(integration 标签)

- [ ] **Step 1: 配置新增字段**

在 `internal/config/config.go` 的 `Config` 中追加:

```go
	AccessTokenTTL  time.Duration `env:"ACCESS_TOKEN_TTL" envDefault:"15m"`
	RefreshTokenTTL time.Duration `env:"REFRESH_TOKEN_TTL" envDefault:"720h"`
	AppBaseURL      string        `env:"APP_BASE_URL" envDefault:"http://localhost:8080"`
```

并补 import `"time"`。运行 `go build ./...` 确认编译通过。

- [ ] **Step 2: 定义模型与校验工具**

`internal/model/user.go`:

```go
package model

import (
	"time"

	"gorm.io/gorm"
)

type User struct {
	ID              int64          `gorm:"primaryKey" json:"id"`
	Username        string         `gorm:"size:32;uniqueIndex;not null" json:"username"`
	Email           string         `gorm:"size:255;uniqueIndex;not null" json:"email"`
	PasswordHash    string         `gorm:"not null" json:"-"`
	Role            string         `gorm:"size:16;not null;default:user" json:"role"`
	Status          string         `gorm:"size:16;not null;default:normal" json:"status"`
	AvatarURL       string         `gorm:"not null;default:''" json:"avatar_url"`
	Bio             string         `gorm:"not null;default:''" json:"bio"`
	EmailVerifiedAt *time.Time     `json:"email_verified_at"`
	CreatedAt       time.Time      `json:"created_at"`
	UpdatedAt       time.Time      `json:"updated_at"`
	DeletedAt       gorm.DeletedAt `gorm:"index" json:"-"`
}
```

`internal/model/refresh_token.go`:

```go
package model

import "time"

type RefreshToken struct {
	ID        int64      `gorm:"primaryKey" json:"id"`
	UserID    int64      `gorm:"not null;index" json:"user_id"`
	TokenHash string     `gorm:"uniqueIndex;not null" json:"-"`
	ExpiresAt time.Time  `gorm:"not null" json:"expires_at"`
	RevokedAt *time.Time `json:"revoked_at"`
	UserAgent string     `gorm:"not null;default:''" json:"-"`
	IP        string     `gorm:"not null;default:''" json:"-"`
	CreatedAt time.Time  `json:"created_at"`
}
```

`internal/validation/validation.go`:

```go
package validation

import (
	"errors"
	"strings"

	"github.com/go-playground/validator/v10"
)

var validate = validator.New()

func Struct(s any) error {
	if err := validate.Struct(s); err != nil {
		var ve validator.ValidationErrors
		if errors.As(err, &ve) && len(ve) > 0 {
			fe := ve[0]
			return errors.New(fe.Field() + " 校验失败: " + fe.Tag())
		}
		return err
	}
	return nil
}

func IsUsernameValid(username string) bool {
	if len(username) < 3 || len(username) > 20 {
		return false
	}
	for _, r := range username {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '_') {
			return false
		}
	}
	return !strings.HasPrefix(username, "_") && !strings.HasSuffix(username, "_")
}
```

- [ ] **Step 3: 写失败测试(集成)**

`internal/auth/register_test.go`:

```go
//go:build integration

package auth

import (
	"context"
	"os"
	"testing"

	"bbs/internal/config"
	"bbs/internal/database"
	"bbs/internal/redisx"
	"bbs/internal/task"
)

func testService(t *testing.T) *Service {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	raddr := os.Getenv("TEST_REDIS_ADDR")
	if dsn == "" || raddr == "" {
		t.Skip("未设置 TEST_DATABASE_URL / TEST_REDIS_ADDR")
	}
	db, err := database.Open(dsn)
	if err != nil {
		t.Fatalf("Open db error = %v", err)
	}
	rdb := redisx.NewClient(raddr, "", 0)
	cfg := &config.Config{
		JWTSecret:       "test-secret",
		AppBaseURL:      "http://localhost:8080",
		AccessTokenTTL:  tokenTTL15m,
		RefreshTokenTTL: tokenTTL30d,
		EmailVerificationRequired: true,
	}
	return NewService(db, rdb, cfg, nil)
}

func TestRegisterAndVerifyEmail(t *testing.T) {
	svc := testService(t)
	ctx := context.Background()
	user, err := svc.Register(ctx, RegisterParams{
		Username: "alice",
		Email:    "alice@example.com",
		Password: "Password123",
	})
	if err != nil {
		t.Fatalf("Register() error = %v", err)
	}
	if user.ID == 0 || user.Role != "user" || user.Status != "normal" {
		t.Errorf("注册结果异常: %+v", user)
	}
	if _, err := svc.Register(ctx, RegisterParams{Username: "alice", Email: "x@example.com", Password: "Password123"}); err == nil {
		t.Error("重复用户名应报错")
	}
	if _, err := svc.Register(ctx, RegisterParams{Username: "bob", Email: "alice@example.com", Password: "Password123"}); err == nil {
		t.Error("重复邮箱应报错")
	}

	keys, err := svc.rdb.Keys(ctx, verifyEmailKey+"*").Result()
	if err != nil || len(keys) == 0 {
		t.Fatalf("未找到邮箱验证 token 键: keys=%v err=%v", keys, err)
	}
	token := keys[0][len(verifyEmailKey):]
	if err := svc.VerifyEmail(ctx, token); err != nil {
		t.Fatalf("VerifyEmail() error = %v", err)
	}
	u2, err := svc.repo.FindUserByUsername("alice")
	if err != nil {
		t.Fatalf("FindUserByUsername() error = %v", err)
	}
	if u2.EmailVerifiedAt == nil {
		t.Error("邮箱应标记为已验证")
	}
}
```

其中 `tokenTTL15m` / `tokenTTL30d` 常量、`RegisterParams`、`NewService` 尚未定义——先按以下步骤实现。

- [ ] **Step 4: 运行确认失败**

Run: `TEST_DATABASE_URL=postgres://bbs:bbs@localhost:5432/bbs?sslmode=disable TEST_REDIS_ADDR=localhost:6379 go test -tags=integration ./internal/auth/ -run TestRegister -v`

Expected: FAIL,`undefined: NewService`。

- [ ] **Step 5: 实现 DTO 与仓库**

`internal/auth/dto.go`:

```go
package auth

import "time"

type RegisterParams struct {
	Username    string
	Email       string
	Password    string
	CaptchaID   string
	CaptchaCode string
}

type UserDTO struct {
	ID              int64      `json:"id"`
	Username        string     `json:"username"`
	Email           string     `json:"email"`
	Role            string     `json:"role"`
	Status          string     `json:"status"`
	AvatarURL       string     `json:"avatar_url"`
	Bio             string     `json:"bio"`
	EmailVerifiedAt *time.Time `json:"email_verified_at"`
	CreatedAt       time.Time  `json:"created_at"`
}

func ToUserDTO(u *model.User) UserDTO {
	return UserDTO{
		ID: u.ID, Username: u.Username, Email: u.Email, Role: u.Role,
		Status: u.Status, AvatarURL: u.AvatarURL, Bio: u.Bio,
		EmailVerifiedAt: u.EmailVerifiedAt, CreatedAt: u.CreatedAt,
	}
}
```

`internal/auth/repo.go`:

```go
package auth

import (
	"errors"
	"time"

	"gorm.io/gorm"

	"bbs/internal/model"
)

var ErrNotFound = errors.New("记录不存在")

type Repo struct{ db *gorm.DB }

func NewRepo(db *gorm.DB) *Repo { return &Repo{db: db} }

func (r *Repo) CreateUser(u *model.User) error {
	return r.db.Create(u).Error
}

func (r *Repo) FindUserByUsername(username string) (*model.User, error) {
	var u model.User
	if err := r.db.Where("username = ?", username).First(&u).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return &u, nil
}

func (r *Repo) FindUserByEmail(email string) (*model.User, error) {
	var u model.User
	if err := r.db.Where("email = ?", email).First(&u).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return &u, nil
}

func (r *Repo) FindUserByID(id int64) (*model.User, error) {
	var u model.User
	if err := r.db.First(&u, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return &u, nil
}

func (r *Repo) SetEmailVerified(id int64, now time.Time) error {
	return r.db.Model(&model.User{}).Where("id = ?", id).Update("email_verified_at", now).Error
}

func (r *Repo) UpdatePassword(id int64, hash string) error {
	return r.db.Model(&model.User{}).Where("id = ?", id).Update("password_hash", hash).Error
}

func (r *Repo) CreateRefreshToken(t *model.RefreshToken) error {
	return r.db.Create(t).Error
}

func (r *Repo) FindRefreshTokenByHash(hash string) (*model.RefreshToken, error) {
	var t model.RefreshToken
	if err := r.db.Where("token_hash = ?", hash).First(&t).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return &t, nil
}

func (r *Repo) RevokeRefreshToken(id int64, now time.Time) error {
	return r.db.Model(&model.RefreshToken{}).Where("id = ?", id).Update("revoked_at", now).Error
}

func (r *Repo) RevokeAllUserRefreshTokens(userID int64, now time.Time) error {
	return r.db.Model(&model.RefreshToken{}).Where("user_id = ? AND revoked_at IS NULL", userID).Update("revoked_at", now).Error
}
```

- [ ] **Step 6: 实现 service(注册 + 邮箱验证)**

`internal/auth/service.go`:

```go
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

	"bbs/internal/config"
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
```

注意:`NewService` 的签名引用了 `*gorm.DB`,需要补 import `"gorm.io/gorm"`;`mailer` 包需要 import `"bbs/internal/mailer"`。

- [ ] **Step 6: 实现 handler 与注册路由**

`internal/auth/handler.go`:

```go
package auth

import (
	"context"
	"time"

	"github.com/gofiber/fiber/v3"

	"bbs/internal/response"
	"bbs/internal/validation"
)

type Handler struct {
	svc *Service
}

func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

type registerBody struct {
	Username    string `json:"username" validate:"required"`
	Email       string `json:"email" validate:"required,email"`
	Password    string `json:"password" validate:"required,min=8,max=72"`
	CaptchaID   string `json:"captcha_id"`
	CaptchaCode string `json:"captcha_code"`
}

func (h *Handler) Register(c fiber.Ctx) error {
	var body registerBody
	if err := c.Bind().Body(&body); err != nil {
		return response.WriteError(c, response.NewError("invalid_body", "请求体格式错误", 400))
	}
	if err := validation.Struct(&body); err != nil {
		return response.WriteError(c, response.NewError("validation_error", err.Error(), 400))
	}
	ctx, cancel := context.WithTimeout(c.Context(), 10*time.Second)
	defer cancel()
	user, err := h.svc.Register(ctx, RegisterParams{
		Username: body.Username, Email: body.Email, Password: body.Password,
		CaptchaID: body.CaptchaID, CaptchaCode: body.CaptchaCode,
	})
	if err != nil {
		return response.WriteError(c, err)
	}
	return response.Created(c, ToUserDTO(user))
}

type verifyEmailBody struct {
	Token string `json:"token" validate:"required"`
}

func (h *Handler) VerifyEmail(c fiber.Ctx) error {
	var body verifyEmailBody
	if err := c.Bind().Body(&body); err != nil {
		return response.WriteError(c, response.NewError("invalid_body", "请求体格式错误", 400))
	}
	if err := validation.Struct(&body); err != nil {
		return response.WriteError(c, response.NewError("validation_error", err.Error(), 400))
	}
	ctx, cancel := context.WithTimeout(c.Context(), 10*time.Second)
	defer cancel()
	if err := h.svc.VerifyEmail(ctx, body.Token); err != nil {
		return response.WriteError(c, err)
	}
	return response.OK(c, map[string]string{"message": "邮箱已验证"})
}
```

路由注册放在 Task 11 统一做。

- [ ] **Step 7: 运行确认通过**

Run: `TEST_DATABASE_URL=postgres://bbs:bbs@localhost:5432/bbs?sslmode=disable TEST_REDIS_ADDR=localhost:6379 go test -tags=integration ./internal/auth/ -run TestRegister -v`

Expected: PASS。再运行 `go build ./...` 确认编译通过。

- [ ] **Step 8: 提交**

```bash
git add internal/model/ internal/validation/ internal/auth/
git commit -m "feat: 注册与邮箱验证"
```

---

### Task 7: 登录/刷新/退出

**Files:**
- Modify: `internal/auth/service.go`
- Modify: `internal/auth/handler.go`
- Test: `internal/auth/login_test.go`(integration 标签)

- [ ] **Step 1: 写失败测试**

`internal/auth/login_test.go`:

```go
//go:build integration

package auth

import (
	"context"
	"testing"
)

func registerUser(t *testing.T, svc *Service, username, email string) int64 {
	t.Helper()
	user, err := svc.Register(context.Background(), RegisterParams{
		Username: username, Email: email, Password: "Password123",
	})
	if err != nil {
		t.Fatalf("Register() error = %v", err)
	}
	return user.ID
}

func TestLoginRefreshLogout(t *testing.T) {
	svc := testService(t)
	registerUser(t, svc, "bob", "bob@example.com")
	ctx := context.Background()

	access, refresh, err := svc.Login(ctx, LoginParams{UsernameOrEmail: "bob", Password: "Password123"})
	if err != nil {
		t.Fatalf("Login() error = %v", err)
	}
	if access == "" || refresh == "" {
		t.Fatal("access/refresh 不应为空")
	}

	if _, _, err := svc.Login(ctx, LoginParams{UsernameOrEmail: "bob", Password: "wrong"}); err == nil {
		t.Error("错误密码应登录失败")
	}

	access2, refresh2, err := svc.Refresh(ctx, refresh)
	if err != nil {
		t.Fatalf("Refresh() error = %v", err)
	}
	if access2 == "" || refresh2 == refresh {
		t.Error("刷新后应返回新令牌对")
	}
	if _, _, err := svc.Refresh(ctx, refresh); err == nil {
		t.Error("已轮换的旧 refresh 不应再可用")
	}

	if err := svc.Logout(ctx, refresh2); err != nil {
		t.Fatalf("Logout() error = %v", err)
	}
	if _, _, err := svc.Refresh(ctx, refresh2); err == nil {
		t.Error("退出后 refresh 不应再可用")
	}
}
```

- [ ] **Step 2: 运行确认失败**

Run: `TEST_DATABASE_URL=postgres://bbs:bbs@localhost:5432/bbs?sslmode=disable TEST_REDIS_ADDR=localhost:6379 go test -tags=integration ./internal/auth/ -run TestLogin -v`

Expected: FAIL,`undefined: LoginParams`。

- [ ] **Step 3: 实现登录/刷新/退出**

追加到 `internal/auth/dto.go`:

```go
type LoginParams struct {
	UsernameOrEmail string
	Password        string
	UserAgent       string
	IP              string
}
```

追加到 `internal/auth/service.go`(并在 dto 中补 `crypto/sha256` 相关工具):

```go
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
```

需要补 import:`"crypto/sha256"` 和 `"bbs/internal/model"`(若未导入)。

- [ ] **Step 4: 实现 handler**

追加到 `internal/auth/handler.go`:

```go
type loginBody struct {
	UsernameOrEmail string `json:"username_or_email" validate:"required"`
	Password        string `json:"password" validate:"required"`
	CaptchaID       string `json:"captcha_id"`
	CaptchaCode     string `json:"captcha_code"`
}

func (h *Handler) Login(c fiber.Ctx) error {
	var body loginBody
	if err := c.Bind().Body(&body); err != nil {
		return response.WriteError(c, response.NewError("invalid_body", "请求体格式错误", 400))
	}
	if err := validation.Struct(&body); err != nil {
		return response.WriteError(c, response.NewError("validation_error", err.Error(), 400))
	}
	ctx, cancel := context.WithTimeout(c.Context(), 10*time.Second)
	defer cancel()
	access, refresh, err := h.svc.Login(ctx, LoginParams{
		UsernameOrEmail: body.UsernameOrEmail,
		Password:        body.Password,
		UserAgent:       c.Get("User-Agent"),
		IP:              c.IP(),
	})
	if err != nil {
		return response.WriteError(c, err)
	}
	return response.OK(c, map[string]string{
		"access_token": access, "refresh_token": refresh, "token_type": "Bearer",
	})
}

type refreshBody struct {
	RefreshToken string `json:"refresh_token" validate:"required"`
}

func (h *Handler) Refresh(c fiber.Ctx) error {
	var body refreshBody
	if err := c.Bind().Body(&body); err != nil {
		return response.WriteError(c, response.NewError("invalid_body", "请求体格式错误", 400))
	}
	if err := validation.Struct(&body); err != nil {
		return response.WriteError(c, response.NewError("validation_error", err.Error(), 400))
	}
	ctx, cancel := context.WithTimeout(c.Context(), 10*time.Second)
	defer cancel()
	access, refresh, err := h.svc.Refresh(ctx, body.RefreshToken)
	if err != nil {
		return response.WriteError(c, err)
	}
	return response.OK(c, map[string]string{
		"access_token": access, "refresh_token": refresh, "token_type": "Bearer",
	})
}

func (h *Handler) Logout(c fiber.Ctx) error {
	var body refreshBody
	if err := c.Bind().Body(&body); err != nil {
		return response.WriteError(c, response.NewError("invalid_body", "请求体格式错误", 400))
	}
	ctx, cancel := context.WithTimeout(c.Context(), 10*time.Second)
	defer cancel()
	if err := h.svc.Logout(ctx, body.RefreshToken); err != nil {
		return response.WriteError(c, err)
	}
	return response.OK(c, map[string]string{"message": "已退出"})
}
```

- [ ] **Step 5: 运行确认通过**

Run: `TEST_DATABASE_URL=postgres://bbs:bbs@localhost:5432/bbs?sslmode=disable TEST_REDIS_ADDR=localhost:6379 go test -tags=integration ./internal/auth/ -run TestLogin -v`

Expected: PASS。

- [ ] **Step 6: 提交**

```bash
git add internal/auth/
git commit -m "feat: 登录/刷新/退出"
```

---

### Task 8: 找回/重置密码

**Files:**
- Modify: `internal/auth/service.go`
- Modify: `internal/auth/handler.go`
- Test: `internal/auth/password_reset_test.go`(integration 标签)

- [ ] **Step 1: 写失败测试**

`internal/auth/password_reset_test.go`:

```go
//go:build integration

package auth

import (
	"context"
	"testing"
)

func TestForgotAndResetPassword(t *testing.T) {
	svc := testService(t)
	registerUser(t, svc, "carol", "carol@example.com")
	ctx := context.Background()

	if err := svc.ForgotPassword(ctx, "carol@example.com"); err != nil {
		t.Fatalf("ForgotPassword() error = %v", err)
	}
	// 不存在的邮箱不报错(防止枚举)
	if err := svc.ForgotPassword(ctx, "nobody@example.com"); err != nil {
		t.Fatalf("ForgotPassword(unknown) error = %v", err)
	}

	// 直接从 Redis 取重置 token(测试内检查真实流程)
	keys, err := svc.rdb.Keys(ctx, resetPasswordKey+"*").Result()
	if err != nil || len(keys) == 0 {
		t.Fatalf("未找到重置 token 键: keys=%v err=%v", keys, err)
	}
	token := keys[0][len(resetPasswordKey):]

	if err := svc.ResetPassword(ctx, token, "NewPassword456"); err != nil {
		t.Fatalf("ResetPassword() error = %v", err)
	}
	if err := svc.ResetPassword(ctx, token, "NewPassword456"); err == nil {
		t.Error("已使用的 token 不应再可用")
	}
	// 新密码可登录
	if _, _, err := svc.Login(ctx, LoginParams{UsernameOrEmail: "carol", Password: "NewPassword456"}); err != nil {
		t.Fatalf("新密码登录失败: %v", err)
	}
}
```

- [ ] **Step 2: 运行确认失败**

Run: `TEST_DATABASE_URL=postgres://bbs:bbs@localhost:5432/bbs?sslmode=disable TEST_REDIS_ADDR=localhost:6379 go test -tags=integration ./internal/auth/ -run TestForgot -v`

Expected: FAIL,`undefined: ForgotPassword`。

- [ ] **Step 3: 实现 service 方法**

追加到 `internal/auth/service.go`:

```go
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
```

- [ ] **Step 4: 实现 handler**

追加到 `internal/auth/handler.go`:

```go
type forgotPasswordBody struct {
	Email string `json:"email" validate:"required,email"`
}

func (h *Handler) ForgotPassword(c fiber.Ctx) error {
	var body forgotPasswordBody
	if err := c.Bind().Body(&body); err != nil {
		return response.WriteError(c, response.NewError("invalid_body", "请求体格式错误", 400))
	}
	if err := validation.Struct(&body); err != nil {
		return response.WriteError(c, response.NewError("validation_error", err.Error(), 400))
	}
	ctx, cancel := context.WithTimeout(c.Context(), 10*time.Second)
	defer cancel()
	if err := h.svc.ForgotPassword(ctx, body.Email); err != nil {
		return response.WriteError(c, err)
	}
	return response.OK(c, map[string]string{"message": "如果该邮箱存在,已发送重置邮件"})
}

type resetPasswordBody struct {
	Token       string `json:"token" validate:"required"`
	NewPassword string `json:"new_password" validate:"required,min=8,max=72"`
}

func (h *Handler) ResetPassword(c fiber.Ctx) error {
	var body resetPasswordBody
	if err := c.Bind().Body(&body); err != nil {
		return response.WriteError(c, response.NewError("invalid_body", "请求体格式错误", 400))
	}
	if err := validation.Struct(&body); err != nil {
		return response.WriteError(c, response.NewError("validation_error", err.Error(), 400))
	}
	ctx, cancel := context.WithTimeout(c.Context(), 10*time.Second)
	defer cancel()
	if err := h.svc.ResetPassword(ctx, body.Token, body.NewPassword); err != nil {
		return response.WriteError(c, err)
	}
	return response.OK(c, map[string]string{"message": "密码已重置"})
}
```

- [ ] **Step 5: 运行确认通过**

Run: `TEST_DATABASE_URL=postgres://bbs:bbs@localhost:5432/bbs?sslmode=disable TEST_REDIS_ADDR=localhost:6379 go test -tags=integration ./internal/auth/ -run TestForgot -v`

Expected: PASS。

- [ ] **Step 6: 提交**

```bash
git add internal/auth/
git commit -m "feat: 找回/重置密码"
```

---

### Task 9: 图形验证码(captcha)

**Files:**
- Create: `internal/auth/captcha.go`
- Modify: `internal/auth/service.go`(注册/登录校验验证码)
- Test: `internal/auth/captcha_test.go`(integration 标签)

- [ ] **Step 1: 写失败测试**

`internal/auth/captcha_test.go`:

```go
//go:build integration

package auth

import (
	"bytes"
	"context"
	"strings"
	"testing"
)

func TestGenerateCaptchaImage(t *testing.T) {
	code, png, err := GenerateCaptchaImage()
	if err != nil {
		t.Fatalf("GenerateCaptchaImage() error = %v", err)
	}
	if len(code) != 4 {
		t.Errorf("code 长度 = %d, want 4", len(code))
	}
	if len(png) < 8 || !bytes.Equal(png[:8], []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'}) {
		t.Error("输出不是合法 PNG")
	}
}

func TestCaptchaStoreAndVerify(t *testing.T) {
	svc := testService(t)
	ctx := context.Background()
	id := "test-captcha-1"
	if err := StoreCaptcha(svc.rdb, id, "Ab3k"); err != nil {
		t.Fatalf("StoreCaptcha() error = %v", err)
	}
	if !VerifyCaptcha(svc.rdb, id, "ab3k") {
		t.Error("大小写不敏感验证应通过")
	}
	if VerifyCaptcha(svc.rdb, id, "ab3k") {
		t.Error("验证码应一次性使用")
	}
	if VerifyCaptcha(svc.rdb, "test-captcha-2", "ab3k") {
		t.Error("不存在的验证码应失败")
	}
	_ = strings.TrimSpace
}
```

- [ ] **Step 2: 运行确认失败**

Run: `TEST_DATABASE_URL=postgres://bbs:bbs@localhost:5432/bbs?sslmode=disable TEST_REDIS_ADDR=localhost:6379 go test -tags=integration ./internal/auth/ -run TestCaptcha -v`

Expected: FAIL,`undefined: GenerateCaptchaImage`。

- [ ] **Step 3: 实现验证码**

先加依赖:`go get golang.org/x/image`。

`internal/auth/captcha.go`:

```go
package auth

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"math/big"
	"strings"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/redis/go-redis/v9"
	"golang.org/x/image/font"
	"golang.org/x/image/font/basicfont"
	"golang.org/x/image/math/fixed"

	"bbs/internal/response"
)

const (
	captchaTTL        = 5 * time.Minute
	captchaKeyPrefix  = "auth:captcha:"
	captchaChars      = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"
)

func GenerateCaptchaImage() (string, []byte, error) {
	code := make([]byte, 4)
	max := big.NewInt(int64(len(captchaChars)))
	for i := range code {
		n, err := rand.Int(rand.Reader, max)
		if err != nil {
			return "", nil, err
		}
		code[i] = captchaChars[n.Int64()]
	}
	img := image.NewRGBA(image.Rect(0, 0, 120, 40))
	draw.Draw(img, img.Bounds(), &image.Uniform{C: color.RGBA{R: 245, G: 248, B: 252, A: 255}}, image.Point{}, draw.Src)
	d := &font.Drawer{
		Dst:  img,
		Src:  image.NewUniform(color.RGBA{R: 30, G: 41, B: 59, A: 255}),
		Face: basicfont.Face7x13,
	}
	for i, ch := range code {
		d.Dot = fixed.P(20+i*24, 22)
		d.DrawString(string(ch))
	}
	for i := 0; i < 60; i++ {
		x := i * 2
		y := (i * 7) % 40
		img.Set(x, y, color.RGBA{R: 148, G: 163, B: 184, A: 255})
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return "", nil, err
	}
	return string(code), buf.Bytes(), nil
}

func StoreCaptcha(rdb *redis.Client, id, code string) error {
	return rdb.Set(context.Background(), captchaKeyPrefix+id, strings.ToLower(code), captchaTTL).Err()
}

func VerifyCaptcha(rdb *redis.Client, id, code string) bool {
	key := captchaKeyPrefix + id
	val, err := rdb.Get(context.Background(), key).Result()
	if err != nil {
		return false
	}
	_ = rdb.Del(context.Background(), key).Err()
	return strings.EqualFold(val, strings.TrimSpace(code))
}

func CaptchaResponse(c fiber.Ctx, rdb *redis.Client) error {
	code, pngBytes, err := GenerateCaptchaImage()
	if err != nil {
		return response.WriteError(c, response.NewError("captcha_error", "验证码生成失败", 500))
	}
	id, err := randomToken()
	if err != nil {
		return response.WriteError(c, response.NewError("captcha_error", "验证码生成失败", 500))
	}
	if err := StoreCaptcha(rdb, id, code); err != nil {
		return response.WriteError(c, response.NewError("captcha_error", "验证码生成失败", 500))
	}
	return response.OK(c, map[string]string{
		"captcha_id": id,
		"image":      base64.StdEncoding.EncodeToString(pngBytes),
	})
}
```

注意:常量 `captchaKeyPrefix` 只在本文件(captcha.go)声明一次;实现时确认 `internal/auth/service.go` 中没有重复声明同名常量。

- [ ] **Step 4: 注册/登录接入验证码校验**

在 `internal/auth/service.go` 的 `Register` 与 `Login` 开头各追加(去掉重复的 captcha 常量声明):

```go
	if s.cfg.CaptchaEnabled {
		if !VerifyCaptcha(s.rdb, p.CaptchaID, p.CaptchaCode) {
			return nil, response.NewError("captcha_invalid", "验证码错误", 400)
		}
	}
```

对应函数签名与返回类型不同,按上下文改写(Register 返回 `*model.User, error`,Login 返回 `string, string, error`)。

- [ ] **Step 5: 运行确认通过**

Run: `TEST_DATABASE_URL=postgres://bbs:bbs@localhost:5432/bbs?sslmode=disable TEST_REDIS_ADDR=localhost:6379 go test -tags=integration ./internal/auth/ -run TestCaptcha -v`

Expected: PASS。再运行 `go build ./...` 确认编译通过。

- [ ] **Step 6: 提交**

```bash
git add go.mod go.sum internal/auth/
git commit -m "feat: 图形验证码(captcha)"
```

---

### Task 10: 用户资料与头像上传

**Files:**
- Create: `internal/user/service.go`
- Create: `internal/user/handler.go`
- Test: `internal/user/user_test.go`(integration 标签)

- [ ] **Step 1: 写失败测试**

`internal/user/user_test.go`:

```go
//go:build integration

package user

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/png"
	"mime/multipart"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/gofiber/fiber/v3"

	"bbs/internal/auth"
	"bbs/internal/config"
	"bbs/internal/database"
	"bbs/internal/middleware"
)

func pngBytes(t *testing.T) []byte {
	t.Helper()
	var buf bytes.Buffer
	img := image.NewRGBA(image.Rect(0, 0, 10, 10))
	drawColor := color.RGBA{R: 1, G: 2, B: 3, A: 255}
	for x := 0; x < 10; x++ {
		for y := 0; y < 10; y++ {
			img.Set(x, y, drawColor)
		}
	}
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestAvatarUploadAndProfile(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("未设置 TEST_DATABASE_URL")
	}
	uploadDir := t.TempDir()
	cfg := &config.Config{UploadDir: uploadDir}
	db, err := database.Open(dsn)
	if err != nil {
		t.Fatal(err)
	}
	svc := NewService(db, cfg)

	// 生成测试用户行
	uid, err := svc.CreateTestUser("dave")
	if err != nil {
		t.Fatal(err)
	}

	// 上传头像(multipart)
	var body bytes.Buffer
	w := multipart.NewWriter(&body)
	fw, _ := w.CreateFormFile("file", "avatar.png")
	_, _ = fw.Write(pngBytes(t))
	_ = w.Close()

	app := fiber.New()
	app.Use(middleware.AuthRequired("test-secret"))
	h := NewHandler(svc)
	app.Post("/avatar", h.UploadAvatar)
	token, _ := auth.GenerateAccessToken(uid, "user", "test-secret", time.Hour)
	req := httptest.NewRequest("POST", "/avatar", &body)
	req.Header.Set("Content-Type", w.FormDataContentType())
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != fiber.StatusOK {
		t.Fatalf("上传状态 = %d, want 200", resp.StatusCode)
	}

	// 头像文件确实落盘
	matches, _ := filepath.Glob(filepath.Join(uploadDir, "avatars", "*"))
	if len(matches) != 1 {
		t.Fatalf("头像文件数量 = %d, want 1", len(matches))
	}

	// 更新资料
	if err := svc.UpdateProfile(context.Background(), uid, "新签名"); err != nil {
		t.Fatalf("UpdateProfile() error = %v", err)
	}
	user, err := svc.GetProfile(context.Background(), uid)
	if err != nil {
		t.Fatal(err)
	}
	if user.Bio != "新签名" || user.AvatarURL == "" {
		t.Errorf("资料更新异常: bio=%q avatar=%q", user.Bio, user.AvatarURL)
	}
}
```

- [ ] **Step 2: 运行确认失败**

Run: `TEST_DATABASE_URL=postgres://bbs:bbs@localhost:5432/bbs?sslmode=disable go test -tags=integration ./internal/user/ -v`

Expected: FAIL,`undefined: NewService`。

- [ ] **Step 3: 实现 user service**

`internal/user/service.go`:

```go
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
	"bbs/internal/response"
)

type Service struct {
	db         *gorm.DB
	uploadDir  string
}

func NewService(db *gorm.DB, cfg *config.Config) *Service {
	return &Service{db: db, uploadDir: cfg.UploadDir}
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
	u := &model.User{Username: username, Email: username + "@example.com", PasswordHash: hash, Role: "user", Status: "normal"}
	if err := s.db.Create(u).Error; err != nil {
		return 0, err
	}
	return u.ID, nil
}
```

- [ ] **Step 4: 实现 handler**

`internal/user/handler.go`:

```go
package user

import (
	"context"
	"time"

	"github.com/gofiber/fiber/v3"

	"bbs/internal/middleware"
	"bbs/internal/response"
)

type Handler struct{ svc *Service }

func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

func (h *Handler) Me(c fiber.Ctx) error {
	ctx, cancel := context.WithTimeout(c.Context(), 10*time.Second)
	defer cancel()
	u, err := h.svc.GetProfile(ctx, middleware.UserID(c))
	if err != nil {
		return response.WriteError(c, err)
	}
	return response.OK(c, u)
}

type updateProfileBody struct {
	Bio string `json:"bio" validate:"max=500"`
}

func (h *Handler) UpdateProfile(c fiber.Ctx) error {
	var body updateProfileBody
	if err := c.Bind().Body(&body); err != nil {
		return response.WriteError(c, response.NewError("invalid_body", "请求体格式错误", 400))
	}
	ctx, cancel := context.WithTimeout(c.Context(), 10*time.Second)
	defer cancel()
	if err := h.svc.UpdateProfile(ctx, middleware.UserID(c), strings.TrimSpace(body.Bio)); err != nil {
		return response.WriteError(c, err)
	}
	u, err := h.svc.GetProfile(ctx, middleware.UserID(c))
	if err != nil {
		return response.WriteError(c, err)
	}
	return response.OK(c, u)
}

func (h *Handler) UploadAvatar(c fiber.Ctx) error {
	fileHeader, err := c.FormFile("file")
	if err != nil {
		return response.WriteError(c, response.NewError("avatar_missing", "缺少头像文件", 400))
	}
	file, err := fileHeader.Open()
	if err != nil {
		return response.WriteError(c, err)
	}
	defer file.Close()
	ctx, cancel := context.WithTimeout(c.Context(), 30*time.Second)
	defer cancel()
	url, err := h.svc.SaveAvatar(ctx, middleware.UserID(c), file, fileHeader)
	if err != nil {
		return response.WriteError(c, err)
	}
	return response.OK(c, map[string]string{"avatar_url": url})
}
```

注意:handler 需要 import `"strings"` 和 `"bbs/internal/validation"`(若使用)。

- [ ] **Step 5: 运行确认通过**

Run: `TEST_DATABASE_URL=postgres://bbs:bbs@localhost:5432/bbs?sslmode=disable go test -tags=integration ./internal/user/ -v`

Expected: PASS。

- [ ] **Step 6: 提交**

```bash
git add internal/user/
git commit -m "feat: 用户资料与头像上传"
```

---

### Task 11: 路由接入与端到端验证

**Files:**
- Modify: `internal/server/app.go`(或新增 `internal/server/routes.go`)
- Modify: `cmd/server/main.go`(创建 asynq client 并传入)
- Test: `internal/server/api_test.go`(integration 标签,端到端)

- [ ] **Step 1: 路由接入**

在 `internal/server/app.go` 中,`app.Use(...)` 之后、`/healthz` 之前追加:

```go
	authSvc := auth.NewService(deps.DB, deps.RDB, cfg, deps.Tasks)
	authHandler := auth.NewHandler(authSvc)
	userSvc := user.NewService(deps.DB, cfg)
	userHandler := user.NewHandler(userSvc)

	v1 := app.Group("/api/v1")
	v1.Get("/auth/captcha", func(c fiber.Ctx) error {
		return auth.CaptchaResponse(c, deps.RDB)
	})
	v1.Post("/auth/register", authHandler.Register)
	v1.Post("/auth/login", authHandler.Login)
	v1.Post("/auth/refresh", authHandler.Refresh)
	v1.Post("/auth/logout", authHandler.Logout)
	v1.Post("/auth/verify-email", authHandler.VerifyEmail)
	v1.Post("/auth/forgot-password", authHandler.ForgotPassword)
	v1.Post("/auth/reset-password", authHandler.ResetPassword)

	me := v1.Group("/users/me", middleware.AuthRequired(cfg.JWTSecret))
	me.Get("/", userHandler.Me)
	me.Put("/", userHandler.UpdateProfile)
	me.Post("/avatar", userHandler.UploadAvatar)

	app.Static("/uploads", cfg.UploadDir)
```

`Dependencies` 增加字段:

```go
type Dependencies struct {
	DB    *gorm.DB
	RDB   *redis.Client
	Tasks *asynq.Client
}
```

补 import:`"github.com/hibiken/asynq"`、`"bbs/internal/auth"`、`"bbs/internal/user"`。

- [ ] **Step 2: cmd/server 创建 asynq client**

`cmd/server/main.go` 中,`rdb` 创建之后追加:

```go
	taskClient := task.NewClient(cfg.RedisAddr, cfg.RedisPassword, cfg.RedisDB)
	defer taskClient.Close()
```

并给 imports 增加 `"bbs/internal/task"`,同时把 `server.Dependencies{DB: db, RDB: rdb}` 改为 `server.Dependencies{DB: db, RDB: rdb, Tasks: taskClient}`。

- [ ] **Step 3: 端到端集成测试**

`internal/server/api_test.go`:

```go
//go:build integration

package server

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/gofiber/fiber/v3"

	"bbs/internal/config"
	"bbs/internal/database"
	"bbs/internal/redisx"
	"bbs/internal/task"
)

func e2eApp(t *testing.T) *fiber.App {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	raddr := os.Getenv("TEST_REDIS_ADDR")
	if dsn == "" || raddr == "" {
		t.Skip("未设置 TEST_DATABASE_URL / TEST_REDIS_ADDR")
	}
	db, err := database.Open(dsn)
	if err != nil {
		t.Fatal(err)
	}
	rdb := redisx.NewClient(raddr, "", 0)
	cfg := &config.Config{
		AllowedOrigins:    "*",
		JWTSecret:         "e2e-secret",
		UploadDir:         t.TempDir(),
		AppBaseURL:        "http://localhost:8080",
		AccessTokenTTL:    15 * 60 * 1e9,
		RefreshTokenTTL:   30 * 24 * 3600 * 1e9,
		CaptchaEnabled:    false,
	}
	return New(cfg, Dependencies{
		DB: db, RDB: rdb, Tasks: task.NewClient(raddr, "", 0),
	}, slog.New(slog.NewTextHandler(io.Discard, nil)))
}

func postJSON(t *testing.T, app *fiber.App, path, token string, body any) (int, map[string]any) {
	t.Helper()
	b, _ := json.Marshal(body)
	req := httptest.NewRequest(http.MethodPost, path, bytes.NewReader(b))
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var m map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&m)
	return resp.StatusCode, m
}

func TestE2E(t *testing.T) {
	app := e2eApp(t)
	uname := fmt.Sprintf("e2e_%d", os.Getpid())

	code, m := postJSON(t, app, "/api/v1/auth/register", "", map[string]string{
		"username": uname, "email": uname + "@example.com", "password": "Password123",
	})
	if code != http.StatusCreated {
		t.Fatalf("注册状态 = %d, body = %v", code, m)
	}

	code, m = postJSON(t, app, "/api/v1/auth/login", "", map[string]string{
		"username_or_email": uname, "password": "Password123",
	})
	if code != http.StatusOK {
		t.Fatalf("登录状态 = %d, body = %v", code, m)
	}
	data, _ := m["data"].(map[string]any)
	access, _ := data["access_token"].(string)
	refresh, _ := data["refresh_token"].(string)
	if access == "" || refresh == "" {
		t.Fatalf("登录未返回令牌: %v", m)
	}

	code, m = postJSON(t, app, "/api/v1/auth/refresh", "", map[string]string{"refresh_token": refresh})
	if code != http.StatusOK {
		t.Fatalf("刷新状态 = %d, body = %v", code, m)
	}

	req := httptest.NewRequest(http.MethodGet, "/api/v1/users/me", nil)
	req.Header.Set("Authorization", "Bearer "+access)
	resp, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("me 状态 = %d", resp.StatusCode)
	}
	body, _ := io.ReadAll(resp.Body)
	if !strings.Contains(string(body), uname) {
		t.Errorf("me 响应缺少用户名: %s", body)
	}
}
```

- [ ] **Step 4: 运行确认通过**

Run: `TEST_DATABASE_URL=postgres://bbs:bbs@localhost:5432/bbs?sslmode=disable TEST_REDIS_ADDR=localhost:6379 go test -tags=integration ./internal/server/ ./internal/auth/ ./internal/user/ -v`

Expected: 全部 PASS。再运行 `make vet && make test-unit && make build`。

- [ ] **Step 5: 提交**

```bash
git add internal/config/ internal/server/ cmd/server/
git commit -m "feat: 路由接入与端到端验证"
```

---

## 完成标准

- `make vet`、`make test-unit`、`make test-integration`、`make build` 全部通过
- 覆盖:注册、邮箱验证、登录、刷新、退出、找回/重置密码、图形验证码、资料与头像上传
- worker 注册了邮件任务处理器;server 启动后 `/api/v1/auth/*` 与 `/api/v1/users/me*` 可用
