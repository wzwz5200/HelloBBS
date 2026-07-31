# BBS 第一期 · 计划 1:项目骨架与基础设施 Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 搭建 BBS 项目可运行的骨架:配置加载、统一响应/错误、中间件(请求ID/日志/恢复/CORS/指标)、PostgreSQL 与 Redis 连接、迁移工具、asynq worker 骨架、健康检查与优雅停机,并交付 Makefile 与 CI。

**Architecture:** 模块化单体。本计划只包含基础设施层,不实现任何业务接口;业务领域(auth/forum/notification 等)在后续计划中按领域分包依次加入。所有配置通过环境变量加载(12-factor),保证后续裸机 systemd 部署与 Docker 化使用同一套配置。

**Tech Stack:** Go 1.26、Fiber v3.4.0、GORM v1.31.2(pgx)、go-redis v9.21.0、asynq v0.26.0、golang-migrate v4.19.1、prometheus/client_golang v1.24.1、caarlos0/env v11.4.1、slog、testify。

---

**后续计划(本计划完成后按顺序编写并执行):**

- 计划 2:用户与认证(auth/user 领域、JWT、邮箱验证、找回密码、头像上传)
- 计划 3:论坛内容(forum 领域:版块/主题/回复/点赞/收藏/置顶/精华)
- 计划 4:互动(notification/message 领域:通知/私信/关注)
- 计划 5:搜索(pg_trgm + tsvector + search API)
- 计划 6:社区治理(admin 领域:举报/审核/封禁/敏感词/审计)
- 计划 7:交付物(Swagger、README、部署文档、systemd、nginx、.env.example)

**集成测试说明:** 集成测试(带 `//go:build integration`)需要本机或 CI 提供 PostgreSQL 与 Redis,不依赖 Docker;CI 由 GitHub Actions 的 services 提供,与本机部署方式无关。

---

### Task 1: 初始化 Go 模块与目录结构

**Files:**
- Create: `go.mod`、`go.sum`(由命令生成)
- Create: `cmd/server/`、`cmd/worker/`、`cmd/migrate/`、`internal/config/`、`internal/database/`、`internal/redisx/`、`internal/server/`、`internal/middleware/`、`internal/response/`、`internal/task/`、`migrations/`、`deploy/systemd/`、`deploy/nginx/`、`deploy/docker/`、`.github/workflows/`

- [ ] **Step 1: 初始化模块并创建目录**

```bash
cd /home/dev/Project/bbs
go mod init bbs
mkdir -p cmd/server cmd/worker cmd/migrate \
  internal/config internal/database internal/redisx internal/server \
  internal/middleware internal/response internal/task \
  migrations deploy/systemd deploy/nginx deploy/docker .github/workflows
```

Expected: `go.mod` 生成,内容开头为 `module bbs`。

- [ ] **Step 2: 拉取全部依赖并锁定版本**

```bash
go get github.com/gofiber/fiber/v3@v3.4.0
go get gorm.io/gorm@v1.31.2
go get gorm.io/driver/postgres@v1.6.1
go get github.com/redis/go-redis/v9@v9.21.0
go get github.com/hibiken/asynq@v0.26.0
go get github.com/golang-jwt/jwt/v5@v5.3.1
go get golang.org/x/crypto@v0.54.0
go get github.com/go-playground/validator/v10@v10.30.3
go get github.com/golang-migrate/migrate/v4@v4.19.1
go get github.com/prometheus/client_golang@v1.24.1
go get github.com/caarlos0/env/v11@v11.4.1
go get github.com/stretchr/testify@v1.11.1
go get github.com/valyala/fasthttp
go mod tidy
```

Expected: 命令成功结束,生成 `go.mod`(含 require 列表)与 `go.sum`。若个别版本解析失败,以 `go get` 实际解析到的最新兼容版本为准并记录在提交说明中。

- [ ] **Step 3: 验证编译并提交**

```bash
go build ./...
```

Expected: 无输出、退出码 0(当前还没有 Go 源文件,构建空包)。

```bash
git add go.mod go.sum
git commit -m "chore: 初始化 Go 模块与依赖"
```

---

### Task 2: 配置加载(config)

**Files:**
- Create: `internal/config/config.go`
- Test: `internal/config/config_test.go`

- [ ] **Step 1: 写失败测试**

```go
package config

import "testing"

func TestLoad(t *testing.T) {
	t.Setenv("APP_ENV", "production")
	t.Setenv("HTTP_ADDR", ":9000")
	t.Setenv("DATABASE_URL", "postgres://u:p@h:5432/db?sslmode=disable")
	t.Setenv("REDIS_ADDR", "redis.example:6379")
	t.Setenv("CORS_ALLOWED_ORIGINS", "https://a.com, https://b.com")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if cfg.Env != "production" {
		t.Errorf("Env = %q, want production", cfg.Env)
	}
	if cfg.HTTPAddr != ":9000" {
		t.Errorf("HTTPAddr = %q, want :9000", cfg.HTTPAddr)
	}
	if cfg.DatabaseURL != "postgres://u:p@h:5432/db?sslmode=disable" {
		t.Errorf("DatabaseURL = %q", cfg.DatabaseURL)
	}
	if cfg.RedisAddr != "redis.example:6379" {
		t.Errorf("RedisAddr = %q", cfg.RedisAddr)
	}
	if cfg.AllowedOrigins != "https://a.com, https://b.com" {
		t.Errorf("AllowedOrigins = %q", cfg.AllowedOrigins)
	}
	if cfg.EmailVerificationRequired {
		t.Error("EmailVerificationRequired 默认应为 false")
	}
	if cfg.RedisDB != 0 {
		t.Errorf("RedisDB = %d, want 0", cfg.RedisDB)
	}
}
```

- [ ] **Step 2: 运行确认失败**

Run: `go test ./internal/config/ -run TestLoad -v`

Expected: FAIL,`undefined: Load`。

- [ ] **Step 3: 实现配置加载**

```go
package config

import "github.com/caarlos0/env/v11"

type Config struct {
	Env                       string `env:"APP_ENV" envDefault:"development"`
	HTTPAddr                  string `env:"HTTP_ADDR" envDefault:":8080"`
	DatabaseURL               string `env:"DATABASE_URL" envDefault:"postgres://bbs:bbs@localhost:5432/bbs?sslmode=disable"`
	RedisAddr                 string `env:"REDIS_ADDR" envDefault:"localhost:6379"`
	RedisPassword             string `env:"REDIS_PASSWORD" envDefault:""`
	RedisDB                   int    `env:"REDIS_DB" envDefault:"0"`
	JWTSecret                 string `env:"JWT_SECRET" envDefault:""`
	EmailVerificationRequired bool   `env:"EMAIL_VERIFICATION_REQUIRED" envDefault:"false"`
	CaptchaEnabled            bool   `env:"CAPTCHA_ENABLED" envDefault:"false"`
	SMTPHost                  string `env:"SMTP_HOST" envDefault:""`
	SMTPPort                  int    `env:"SMTP_PORT" envDefault:"587"`
	SMTPUser                  string `env:"SMTP_USER" envDefault:""`
	SMTPPassword              string `env:"SMTP_PASSWORD" envDefault:""`
	SMTPFrom                  string `env:"SMTP_FROM" envDefault:""`
	UploadDir                 string `env:"UPLOAD_DIR" envDefault:"./uploads"`
	AllowedOrigins            string `env:"CORS_ALLOWED_ORIGINS" envDefault:"*"`
}

func Load() (*Config, error) {
	cfg := &Config{}
	if err := env.Parse(cfg); err != nil {
		return nil, err
	}
	return cfg, nil
}
```

- [ ] **Step 4: 运行确认通过**

Run: `go test ./internal/config/ -v`

Expected: PASS。

- [ ] **Step 5: 提交**

```bash
git add internal/config/
git commit -m "feat: 配置加载(config)"
```

---

### Task 3: 统一响应与错误(response)

**Files:**
- Create: `internal/response/response.go`
- Test: `internal/response/response_test.go`

- [ ] **Step 1: 写失败测试**

```go
package response

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gofiber/fiber/v3"
	"github.com/gofiber/fiber/v3/middleware/requestid"
)

func newApp() *fiber.App {
	app := fiber.New()
	app.Use(requestid.New())
	app.Get("/ok", func(c fiber.Ctx) error {
		return OK(c, map[string]string{"a": "b"})
	})
	app.Get("/apperr", func(c fiber.Ctx) error {
		return WriteError(c, NewError("auth_invalid", "凭证无效", fiber.StatusUnauthorized))
	})
	app.Get("/unknownerr", func(c fiber.Ctx) error {
		return WriteError(c, errors.New("boom"))
	})
	return app
}

func doRequest(t *testing.T, app *fiber.App, path string) (Envelope, int) {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, path, nil)
	resp, err := app.Test(req)
	if err != nil {
		t.Fatalf("app.Test(%s) error = %v", path, err)
	}
	defer resp.Body.Close()
	var env Envelope
	if err := json.NewDecoder(resp.Body).Decode(&env); err != nil {
		t.Fatalf("解码响应失败: %v", err)
	}
	return env, resp.StatusCode
}

func TestOK(t *testing.T) {
	env, status := doRequest(t, newApp(), "/ok")
	if status != http.StatusOK {
		t.Errorf("status = %d, want 200", status)
	}
	if env.Code != "ok" || env.Message != "ok" {
		t.Errorf("code/message = %q/%q, want ok/ok", env.Code, env.Message)
	}
	data, ok := env.Data.(map[string]any)
	if !ok || data["a"] != "b" {
		t.Errorf("Data = %v, want map[a:b]", env.Data)
	}
	if env.RequestID == "" {
		t.Error("RequestID 应为非空")
	}
}

func TestAppError(t *testing.T) {
	env, status := doRequest(t, newApp(), "/apperr")
	if status != http.StatusUnauthorized {
		t.Errorf("status = %d, want 401", status)
	}
	if env.Code != "auth_invalid" || env.Message != "凭证无效" {
		t.Errorf("code/message = %q/%q, want auth_invalid/凭证无效", env.Code, env.Message)
	}
}

func TestUnknownError(t *testing.T) {
	env, status := doRequest(t, newApp(), "/unknownerr")
	if status != http.StatusInternalServerError {
		t.Errorf("status = %d, want 500", status)
	}
	if env.Code != "internal_error" {
		t.Errorf("code = %q, want internal_error", env.Code)
	}
}
```

- [ ] **Step 2: 运行确认失败**

Run: `go test ./internal/response/ -v`

Expected: FAIL,`undefined: OK` 等。

- [ ] **Step 3: 实现响应与错误**

```go
package response

import (
	"errors"

	"github.com/gofiber/fiber/v3"
)

type Envelope struct {
	Code      string `json:"code"`
	Message   string `json:"message"`
	Data      any    `json:"data"`
	RequestID string `json:"request_id"`
}

type Error struct {
	Code    string
	Message string
	Status  int
}

func NewError(code, message string, status int) *Error {
	return &Error{Code: code, Message: message, Status: status}
}

func (e *Error) Error() string { return e.Message }

func OK(c fiber.Ctx, data any) error {
	return write(c, fiber.StatusOK, "ok", data)
}

func Created(c fiber.Ctx, data any) error {
	return write(c, fiber.StatusCreated, "ok", data)
}

func WriteError(c fiber.Ctx, err error) error {
	var appErr *Error
	if errors.As(err, &appErr) {
		return write(c, appErr.Status, appErr.Code, appErr.Message, nil)
	}
	return write(c, fiber.StatusInternalServerError, "internal_error", "服务器内部错误", nil)
}

func write(c fiber.Ctx, status int, code, message string, data any) error {
	return c.Status(status).Res().JSON(Envelope{
		Code:      code,
		Message:   message,
		Data:      data,
		RequestID: c.RequestID(),
	})
}
```

- [ ] **Step 4: 运行确认通过**

Run: `go test ./internal/response/ -v`

Expected: 三个测试全部 PASS。

- [ ] **Step 5: 提交**

```bash
git add internal/response/
git commit -m "feat: 统一响应与错误(response)"
```

---

### Task 4: 请求日志与恢复中间件(middleware)

**Files:**
- Create: `internal/middleware/request_log.go`
- Create: `internal/middleware/recover.go`
- Test: `internal/middleware/middleware_test.go`

- [ ] **Step 1: 写失败测试**

```go
package middleware

import (
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gofiber/fiber/v3"
	"github.com/gofiber/fiber/v3/middleware/requestid"

	"bbs/internal/response"
)

func newApp(t *testing.T) (*fiber.App, *bytes.Buffer) {
	t.Helper()
	var buf bytes.Buffer
	log := slog.New(slog.NewJSONHandler(&buf, nil))

	app := fiber.New()
	app.Use(requestid.New())
	app.Use(Recover(log))
	app.Use(RequestLogger(log))
	app.Get("/normal", func(c fiber.Ctx) error {
		return response.OK(c, map[string]string{"x": "1"})
	})
	app.Get("/panic", func(c fiber.Ctx) error {
		panic("boom")
	})
	return app, &buf
}

func TestNormalRequestLogged(t *testing.T) {
	app, buf := newApp(t)
	req := httptest.NewRequest(http.MethodGet, "/normal", nil)
	resp, err := app.Test(req)
	if err != nil {
		t.Fatalf("app.Test error = %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}
	out := buf.String()
	if !strings.Contains(out, "http_request") {
		t.Errorf("日志缺少 http_request: %s", out)
	}
	if !strings.Contains(out, "/normal") {
		t.Errorf("日志缺少路径: %s", out)
	}
}

func TestPanicRecovered(t *testing.T) {
	app, buf := newApp(t)
	req := httptest.NewRequest(http.MethodGet, "/panic", nil)
	resp, err := app.Test(req)
	if err != nil {
		t.Fatalf("app.Test error = %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", resp.StatusCode)
	}
	var env response.Envelope
	if err := json.NewDecoder(resp.Body).Decode(&env); err != nil {
		t.Fatalf("解码失败: %v", err)
	}
	if env.Code != "internal_error" {
		t.Errorf("code = %q, want internal_error", env.Code)
	}
	if env.RequestID == "" {
		t.Error("RequestID 应为非空")
	}
	if !strings.Contains(buf.String(), "panic_recovered") {
		t.Error("日志缺少 panic_recovered")
	}
}

var _ = io.Discard
```

- [ ] **Step 2: 运行确认失败**

Run: `go test ./internal/middleware/ -v`

Expected: FAIL,`undefined: Recover`。

- [ ] **Step 3: 实现请求日志中间件**

```go
package middleware

import (
	"log/slog"
	"time"

	"github.com/gofiber/fiber/v3"
)

func RequestLogger(log *slog.Logger) fiber.Handler {
	return func(c fiber.Ctx) error {
		start := time.Now()
		err := c.Next()
		log.Info("http_request",
			"request_id", c.RequestID(),
			"method", c.Method(),
			"path", c.Path(),
			"status", c.Response().StatusCode(),
			"duration_ms", time.Since(start).Milliseconds(),
			"ip", c.IP(),
		)
		return err
	}
}
```

- [ ] **Step 4: 实现恢复中间件**

```go
package middleware

import (
	"log/slog"
	"runtime/debug"

	"github.com/gofiber/fiber/v3"

	"bbs/internal/response"
)

func Recover(log *slog.Logger) fiber.Handler {
	return func(c fiber.Ctx) error {
		defer func() {
			if r := recover(); r != nil {
				log.Error("panic_recovered",
					"error", r,
					"stack", string(debug.Stack()),
					"request_id", c.RequestID(),
				)
				_ = response.WriteError(c, response.NewError("internal_error", "服务器内部错误", fiber.StatusInternalServerError))
			}
		}()
		return c.Next()
	}
}
```

- [ ] **Step 5: 运行确认通过**

Run: `go test ./internal/middleware/ -v`

Expected: 两个测试全部 PASS。

- [ ] **Step 6: 提交**

```bash
git add internal/middleware/
git commit -m "feat: 请求日志与恢复中间件"
```

---

### Task 5: 指标中间件与 Prometheus(middleware/metrics)

**Files:**
- Create: `internal/middleware/metrics.go`
- Test: `internal/middleware/metrics_test.go`

- [ ] **Step 1: 写失败测试**

```go
package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gofiber/fiber/v3"
	"github.com/prometheus/client_golang/prometheus/testutil"
)

func TestMetricsRecordsRequest(t *testing.T) {
	app := fiber.New()
	app.Use(Metrics())
	app.Get("/hello", func(c fiber.Ctx) error {
		return c.SendString("ok")
	})

	req := httptest.NewRequest(http.MethodGet, "/hello", nil)
	resp, err := app.Test(req)
	if err != nil {
		t.Fatalf("app.Test error = %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}

	got := testutil.ToFloat64(httpRequestsTotal.WithLabelValues("GET", "/hello", "200"))
	if got != 1 {
		t.Errorf("http_requests_total = %v, want 1", got)
	}
	dur := testutil.ToFloat64(httpRequestDuration.WithLabelValues("GET", "/hello"))
	if dur <= 0 {
		t.Errorf("http_request_duration_seconds = %v, want > 0", dur)
	}
}
```

- [ ] **Step 2: 运行确认失败**

Run: `go test ./internal/middleware/ -run TestMetricsRecordsRequest -v`

Expected: FAIL,`undefined: Metrics` / `undefined: httpRequestsTotal`。

- [ ] **Step 3: 实现指标中间件**

```go
package middleware

import (
	"strconv"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
)

var (
	httpRequestsTotal = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Name: "http_requests_total",
			Help: "HTTP 请求总数",
		},
		[]string{"method", "path", "status"},
	)
	httpRequestDuration = promauto.NewHistogramVec(
		prometheus.HistogramOpts{
			Name:    "http_request_duration_seconds",
			Help:    "HTTP 请求耗时(秒)",
			Buckets: prometheus.DefBuckets,
		},
		[]string{"method", "path"},
	)
)

func Metrics() fiber.Handler {
	return func(c fiber.Ctx) error {
		start := time.Now()
		err := c.Next()
		path := "unknown"
		if route := c.Route(); route != nil {
			path = route.Path
		}
		status := strconv.Itoa(c.Response().StatusCode())
		httpRequestsTotal.WithLabelValues(c.Method(), path, status).Inc()
		httpRequestDuration.WithLabelValues(c.Method(), path).Observe(time.Since(start).Seconds())
		return err
	}
}
```

- [ ] **Step 4: 运行确认通过**

Run: `go test ./internal/middleware/ -v`

Expected: 全部 PASS(含 Task 4 的两个测试)。

- [ ] **Step 5: 提交**

```bash
git add internal/middleware/metrics.go internal/middleware/metrics_test.go
git commit -m "feat: Prometheus 指标中间件"
```

---

### Task 6: PostgreSQL 连接(database)

**Files:**
- Create: `internal/database/database.go`
- Test: `internal/database/database_test.go`(integration 标签)

- [ ] **Step 1: 写失败测试**

```go
//go:build integration

package database

import (
	"os"
	"testing"
)

func TestOpenAndPing(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("未设置 TEST_DATABASE_URL")
	}
	db, err := Open(dsn)
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	if err := Ping(db); err != nil {
		t.Fatalf("Ping() error = %v", err)
	}
}
```

- [ ] **Step 2: 运行确认失败**

Run: `TEST_DATABASE_URL=postgres://bbs:bbs@localhost:5432/bbs?sslmode=disable go test -tags=integration ./internal/database/ -v`

Expected: FAIL,`undefined: Open`(需要本机已启动 PostgreSQL;若未启动,报连接错误也视为"未实现"的等价失败)。

- [ ] **Step 3: 实现数据库连接**

```go
package database

import (
	"time"

	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func Open(dsn string) (*gorm.DB, error) {
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Warn),
	})
	if err != nil {
		return nil, err
	}
	sqlDB, err := db.DB()
	if err != nil {
		return nil, err
	}
	sqlDB.SetMaxOpenConns(50)
	sqlDB.SetMaxIdleConns(10)
	sqlDB.SetConnMaxLifetime(30 * time.Minute)
	return db, nil
}

func Ping(db *gorm.DB) error {
	sqlDB, err := db.DB()
	if err != nil {
		return err
	}
	return sqlDB.Ping()
}
```

- [ ] **Step 4: 运行确认通过**

Run: `TEST_DATABASE_URL=postgres://bbs:bbs@localhost:5432/bbs?sslmode=disable go test -tags=integration ./internal/database/ -v`

Expected: PASS。

- [ ] **Step 5: 提交**

```bash
git add internal/database/database.go internal/database/database_test.go
git commit -m "feat: PostgreSQL 连接(GORM/pgx)"
```

---

### Task 7: Redis 连接(redisx)

**Files:**
- Create: `internal/redisx/redisx.go`
- Test: `internal/redisx/redisx_test.go`(integration 标签)

- [ ] **Step 1: 写失败测试**

```go
//go:build integration

package redisx

import (
	"context"
	"os"
	"testing"
	"time"
)

func TestSetGet(t *testing.T) {
	addr := os.Getenv("TEST_REDIS_ADDR")
	if addr == "" {
		t.Skip("未设置 TEST_REDIS_ADDR")
	}
	client := NewClient(addr, "", 0)
	defer client.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if err := Ping(ctx, client); err != nil {
		t.Fatalf("Ping() error = %v", err)
	}
	key := "bbs:test:ping"
	if err := client.Set(ctx, key, "pong", time.Minute).Err(); err != nil {
		t.Fatalf("Set() error = %v", err)
	}
	got, err := client.Get(ctx, key).Result()
	if err != nil {
		t.Fatalf("Get() error = %v", err)
	}
	if got != "pong" {
		t.Errorf("Get() = %q, want pong", got)
	}
}
```

- [ ] **Step 2: 运行确认失败**

Run: `TEST_REDIS_ADDR=localhost:6379 go test -tags=integration ./internal/redisx/ -v`

Expected: FAIL,`undefined: NewClient`。

- [ ] **Step 3: 实现 Redis 连接**

```go
package redisx

import (
	"context"
	"time"

	"github.com/redis/go-redis/v9"
)

func NewClient(addr, password string, db int) *redis.Client {
	return redis.NewClient(&redis.Options{
		Addr:     addr,
		Password: password,
		DB:       db,
	})
}

func Ping(ctx context.Context, client *redis.Client) error {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	return client.Ping(ctx).Err()
}
```

- [ ] **Step 4: 运行确认通过**

Run: `TEST_REDIS_ADDR=localhost:6379 go test -tags=integration ./internal/redisx/ -v`

Expected: PASS。

- [ ] **Step 5: 提交**

```bash
git add internal/redisx/
git commit -m "feat: Redis 连接(redisx)"
```

---

### Task 8: 迁移工具与基础表(migrate)

**Files:**
- Create: `migrations/embed.go`
- Create: `migrations/000001_init.up.sql`
- Create: `migrations/000001_init.down.sql`
- Create: `internal/database/migrate.go`
- Create: `cmd/migrate/main.go`
- Test: `internal/database/migrate_test.go`(integration 标签)

- [ ] **Step 1: 写失败测试**

```go
//go:build integration

package database

import (
	"os"
	"testing"
)

func TestMigrateUp(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("未设置 TEST_DATABASE_URL")
	}
	if err := Migrate(dsn, true); err != nil {
		t.Fatalf("Migrate(up) error = %v", err)
	}
	db, err := Open(dsn)
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	var n int64
	if err := db.Raw(
		"SELECT count(*) FROM information_schema.tables WHERE table_name IN ('users', 'refresh_tokens')",
	).Scan(&n).Error; err != nil {
		t.Fatalf("查询表失败: %v", err)
	}
	if n != 2 {
		t.Errorf("users/refresh_tokens 表数量 = %d, want 2", n)
	}
}
```

- [ ] **Step 2: 运行确认失败**

Run: `TEST_DATABASE_URL=postgres://bbs:bbs@localhost:5432/bbs?sslmode=disable go test -tags=integration ./internal/database/ -run TestMigrateUp -v`

Expected: FAIL,`undefined: Migrate`。

- [ ] **Step 3: 实现迁移 SQL 与内嵌**

```go
// Package migrations 内嵌 SQL 迁移文件。
package migrations

import "embed"

//go:embed *.sql
var FS embed.FS
```

```sql
CREATE TABLE users (
    id BIGSERIAL PRIMARY KEY,
    username VARCHAR(32) NOT NULL UNIQUE,
    email VARCHAR(255) NOT NULL UNIQUE,
    password_hash TEXT NOT NULL,
    role VARCHAR(16) NOT NULL DEFAULT 'user',
    status VARCHAR(16) NOT NULL DEFAULT 'normal',
    avatar_url TEXT NOT NULL DEFAULT '',
    bio TEXT NOT NULL DEFAULT '',
    email_verified_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    deleted_at TIMESTAMPTZ
);
CREATE INDEX idx_users_deleted_at ON users (deleted_at);

CREATE TABLE refresh_tokens (
    id BIGSERIAL PRIMARY KEY,
    user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    token_hash TEXT NOT NULL UNIQUE,
    expires_at TIMESTAMPTZ NOT NULL,
    revoked_at TIMESTAMPTZ,
    user_agent TEXT NOT NULL DEFAULT '',
    ip TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX idx_refresh_tokens_user_id ON refresh_tokens (user_id);
```

```sql
DROP TABLE IF EXISTS refresh_tokens;
DROP TABLE IF EXISTS users;
```

- [ ] **Step 4: 实现迁移执行函数**

```go
package database

import (
	"errors"
	"fmt"

	"github.com/golang-migrate/migrate/v4"
	_ "github.com/golang-migrate/migrate/v4/database/postgres"
	"github.com/golang-migrate/migrate/v4/source/iofs"

	"bbs/migrations"
)

func Migrate(dbURL string, up bool) error {
	src, err := iofs.New(migrations.FS, ".")
	if err != nil {
		return fmt.Errorf("加载迁移文件: %w", err)
	}
	m, err := migrate.NewWithSourceInstance("iofs", src, dbURL)
	if err != nil {
		return fmt.Errorf("初始化迁移: %w", err)
	}
	defer m.Close()

	if up {
		err = m.Up()
		if errors.Is(err, migrate.ErrNoChange) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("迁移升级失败: %w", err)
		}
		return nil
	}

	err = m.Down()
	if errors.Is(err, migrate.ErrNoChange) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("迁移回滚失败: %w", err)
	}
	return nil
}
```

- [ ] **Step 5: 实现 migrate 命令**

```go
package main

import (
	"flag"
	"fmt"
	"os"

	"bbs/internal/config"
	"bbs/internal/database"
)

func main() {
	down := flag.Bool("down", false, "回滚一个迁移版本")
	flag.Parse()

	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintln(os.Stderr, "加载配置失败:", err)
		os.Exit(1)
	}
	if err := database.Migrate(cfg.DatabaseURL, !*down); err != nil {
		fmt.Fprintln(os.Stderr, "迁移失败:", err)
		os.Exit(1)
	}
	if *down {
		fmt.Println("已回滚一个版本")
	} else {
		fmt.Println("迁移完成")
	}
}
```

- [ ] **Step 6: 运行确认通过**

Run: `TEST_DATABASE_URL=postgres://bbs:bbs@localhost:5432/bbs?sslmode=disable go test -tags=integration ./internal/database/ -run TestMigrateUp -v`

Expected: PASS。再运行 `go run ./cmd/migrate`(使用 `DATABASE_URL` 环境变量)验证命令行输出 `迁移完成`。

- [ ] **Step 7: 提交**

```bash
git add migrations/ internal/database/migrate.go internal/database/migrate_test.go cmd/migrate/
git commit -m "feat: 迁移工具与用户基础表"
```

---

### Task 9: asynq worker 骨架(task)

**Files:**
- Create: `internal/task/task.go`
- Create: `cmd/worker/main.go`
- Test: `internal/task/task_test.go`

- [ ] **Step 1: 写失败测试**

```go
package task

import "testing"

func TestNewMux(t *testing.T) {
	mux := NewMux()
	if mux == nil {
		t.Fatal("NewMux() = nil")
	}
}

func TestNewServer(t *testing.T) {
	server := NewServer("localhost:6379", "", 0)
	if server == nil {
		t.Fatal("NewServer() = nil")
	}
}
```

- [ ] **Step 2: 运行确认失败**

Run: `go test ./internal/task/ -v`

Expected: FAIL,`undefined: NewMux`。

- [ ] **Step 3: 实现任务包**

```go
package task

import (
	"time"

	"github.com/hibiken/asynq"
)

func NewServer(redisAddr, redisPassword string, redisDB int) *asynq.Server {
	return asynq.NewServer(
		asynq.RedisClientOpt{Addr: redisAddr, Password: redisPassword, DB: redisDB},
		asynq.Config{
			Concurrency:     10,
			ShutdownTimeout: 30 * time.Second,
		},
	)
}

func NewClient(redisAddr, redisPassword string, redisDB int) *asynq.Client {
	return asynq.NewClient(asynq.RedisClientOpt{Addr: redisAddr, Password: redisPassword, DB: redisDB})
}

func NewMux() *asynq.ServeMux {
	return asynq.NewServeMux()
}
```

- [ ] **Step 4: 实现 worker 入口**

```go
package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"bbs/internal/config"
	"bbs/internal/task"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	slog.SetDefault(logger)

	cfg, err := config.Load()
	if err != nil {
		logger.Error("加载配置失败", "error", err)
		os.Exit(1)
	}

	server := task.NewServer(cfg.RedisAddr, cfg.RedisPassword, cfg.RedisDB)
	mux := task.NewMux()

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	go func() {
		<-ctx.Done()
		logger.Info("收到退出信号,worker 开始停机")
		server.Shutdown()
	}()

	logger.Info("worker 启动", "redis", cfg.RedisAddr)
	if err := server.Run(mux); err != nil {
		logger.Error("worker 运行失败", "error", err)
		os.Exit(1)
	}
}
```

- [ ] **Step 5: 运行确认通过**

Run: `go test ./internal/task/ -v`

Expected: PASS。再运行 `go build ./cmd/worker/` 确认编译通过。

- [ ] **Step 6: 提交**

```bash
git add internal/task/ cmd/worker/
git commit -m "feat: asynq worker 骨架"
```

---

### Task 10: 服务组装、健康检查与优雅停机(server)

**Files:**
- Create: `internal/server/app.go`
- Create: `cmd/server/main.go`
- Test: `internal/server/app_test.go`
- Test: `internal/server/readyz_test.go`(integration 标签)

- [ ] **Step 1: 写失败测试(单元)**

```go
package server

import (
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"bbs/internal/config"
	"bbs/internal/response"
)

func newTestApp() *fiber.App {
	return New(
		&config.Config{AllowedOrigins: "*"},
		Dependencies{},
		slog.New(slog.NewTextHandler(io.Discard, nil)),
	)
}

func doGet(t *testing.T, app *fiber.App, path string) (*http.Response, response.Envelope) {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, path, nil)
	resp, err := app.Test(req)
	if err != nil {
		t.Fatalf("app.Test(%s) error = %v", path, err)
	}
	var env response.Envelope
	_ = json.NewDecoder(resp.Body).Decode(&env)
	resp.Body.Close()
	return resp, env
}

func TestHealthz(t *testing.T) {
	resp, env := doGet(t, newTestApp(), "/healthz")
	if resp.StatusCode != http.StatusOK {
		t.Errorf("status = %d, want 200", resp.StatusCode)
	}
	if env.Code != "ok" {
		t.Errorf("code = %q, want ok", env.Code)
	}
	if env.RequestID == "" {
		t.Error("RequestID 应为非空")
	}
}

func TestNotFound(t *testing.T) {
	resp, env := doGet(t, newTestApp(), "/no-such-route")
	if resp.StatusCode != http.StatusNotFound {
		t.Errorf("status = %d, want 404", resp.StatusCode)
	}
	if env.Code != "not_found" {
		t.Errorf("code = %q, want not_found", env.Code)
	}
}

func TestMetricsEndpoint(t *testing.T) {
	app := newTestApp()
	if _, env := doGet(t, app, "/healthz"); env.Code != "ok" {
		t.Fatalf("healthz code = %q", env.Code)
	}
	req := httptest.NewRequest(http.MethodGet, "/metrics", nil)
	resp, err := app.Test(req)
	if err != nil {
		t.Fatalf("metrics error = %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("metrics status = %d, want 200", resp.StatusCode)
	}
	body, _ := io.ReadAll(resp.Body)
	if !bytes.Contains(body, []byte("http_requests_total")) {
		t.Error("metrics 响应缺少 http_requests_total")
	}
}
```

- [ ] **Step 2: 运行确认失败**

Run: `go test ./internal/server/ -v`

Expected: FAIL,`undefined: New`。

- [ ] **Step 3: 实现服务组装**

```go
package server

import (
	"context"
	"log/slog"
	"strings"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/gofiber/fiber/v3/middleware/cors"
	"github.com/gofiber/fiber/v3/middleware/requestid"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"github.com/redis/go-redis/v9"
	"github.com/valyala/fasthttp/fasthttpadaptor"
	"gorm.io/gorm"

	"bbs/internal/config"
	"bbs/internal/database"
	"bbs/internal/middleware"
	"bbs/internal/redisx"
	"bbs/internal/response"
)

type Dependencies struct {
	DB  *gorm.DB
	RDB *redis.Client
}

var metricsHandler = fasthttpadaptor.NewFastHTTPHandler(promhttp.Handler())

func New(cfg *config.Config, deps Dependencies, log *slog.Logger) *fiber.App {
	app := fiber.New(fiber.Config{AppName: "bbs-api"})

	app.Use(requestid.New())
	app.Use(middleware.Recover(log))
	app.Use(middleware.RequestLogger(log))
	app.Use(cors.New(cors.Config{AllowOrigins: splitOrigins(cfg.AllowedOrigins)}))
	app.Use(middleware.Metrics())

	app.Get("/healthz", func(c fiber.Ctx) error {
		return response.OK(c, map[string]string{"status": "ok"})
	})

	app.Get("/readyz", func(c fiber.Ctx) error {
		if deps.DB == nil {
			return response.WriteError(c, response.NewError("db_unavailable", "数据库未配置", fiber.StatusServiceUnavailable))
		}
		if err := database.Ping(deps.DB); err != nil {
			return response.WriteError(c, response.NewError("db_unavailable", "数据库不可用", fiber.StatusServiceUnavailable))
		}
		if deps.RDB == nil {
			return response.WriteError(c, response.NewError("redis_unavailable", "Redis 未配置", fiber.StatusServiceUnavailable))
		}
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		if err := redisx.Ping(ctx, deps.RDB); err != nil {
			return response.WriteError(c, response.NewError("redis_unavailable", "Redis 不可用", fiber.StatusServiceUnavailable))
		}
		return response.OK(c, map[string]string{"status": "ready"})
	})

	app.Get("/metrics", func(c fiber.Ctx) error {
		metricsHandler(c.RequestCtx())
		return nil
	})

	app.Use(func(c fiber.Ctx) error {
		return response.WriteError(c, response.NewError("not_found", "接口不存在", fiber.StatusNotFound))
	})

	return app
}

func splitOrigins(s string) []string {
	if s == "" {
		return []string{"*"}
	}
	parts := strings.Split(s, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}
```

- [ ] **Step 4: 实现 server 入口(含优雅停机)**

```go
package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"bbs/internal/config"
	"bbs/internal/database"
	"bbs/internal/redisx"
	"bbs/internal/server"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	slog.SetDefault(logger)

	cfg, err := config.Load()
	if err != nil {
		logger.Error("加载配置失败", "error", err)
		os.Exit(1)
	}

	db, err := database.Open(cfg.DatabaseURL)
	if err != nil {
		logger.Error("连接数据库失败", "error", err)
		os.Exit(1)
	}
	rdb := redisx.NewClient(cfg.RedisAddr, cfg.RedisPassword, cfg.RedisDB)
	defer rdb.Close()

	app := server.New(cfg, server.Dependencies{DB: db, RDB: rdb}, logger)

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	go func() {
		<-ctx.Done()
		logger.Info("收到退出信号,优雅停机")
		if err := app.ShutdownWithTimeout(10 * time.Second); err != nil {
			logger.Error("停机出错", "error", err)
		}
	}()

	logger.Info("API 服务启动", "addr", cfg.HTTPAddr, "env", cfg.Env)
	if err := app.Listen(cfg.HTTPAddr); err != nil {
		logger.Error("服务退出", "error", err)
		os.Exit(1)
	}
}
```

- [ ] **Step 5: 写集成测试(readyz)**

```go
//go:build integration

package server

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"bbs/internal/config"
	"bbs/internal/database"
	"bbs/internal/redisx"
)

func TestReadyz(t *testing.T) {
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
	defer rdb.Close()

	app := New(
		&config.Config{AllowedOrigins: "*"},
		Dependencies{DB: db, RDB: rdb},
		slog.New(slog.NewTextHandler(io.Discard, nil)),
	)
	req := httptest.NewRequest(http.MethodGet, "/readyz", nil)
	resp, err := app.Test(req)
	if err != nil {
		t.Fatalf("readyz error = %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("readyz status = %d, want 200", resp.StatusCode)
	}
}
```

- [ ] **Step 6: 运行确认通过**

Run: `go test ./internal/server/ -v`(单元)

Expected: 3 个测试 PASS。

Run: `TEST_DATABASE_URL=postgres://bbs:bbs@localhost:5432/bbs?sslmode=disable TEST_REDIS_ADDR=localhost:6379 go test -tags=integration ./internal/server/ -v`

Expected: TestReadyz PASS。

- [ ] **Step 7: 提交**

```bash
git add internal/server/ cmd/server/
git commit -m "feat: 服务组装、健康检查与优雅停机"
```

---

### Task 11: Makefile 与 CI 工作流

**Files:**
- Create: `Makefile`
- Create: `.github/workflows/ci.yml`

- [ ] **Step 1: 写 Makefile**

```makefile
.PHONY: build test test-unit test-integration vet migrate-up migrate-down dev

build:
	go build -o bin/server ./cmd/server
	go build -o bin/worker ./cmd/worker
	go build -o bin/migrate ./cmd/migrate

test: test-unit test-integration

test-unit:
	go test ./...

test-integration:
	TEST_DATABASE_URL=postgres://bbs:bbs@localhost:5432/bbs?sslmode=disable \
	TEST_REDIS_ADDR=localhost:6379 \
	go test -tags=integration ./...

vet:
	go vet ./...

migrate-up:
	go run ./cmd/migrate

migrate-down:
	go run ./cmd/migrate -down

dev:
	go run ./cmd/server
```

- [ ] **Step 2: 写 CI 工作流**

```yaml
name: CI

on:
  push:
    branches: [main]
  pull_request:

jobs:
  test:
    runs-on: ubuntu-latest
    services:
      postgres:
        image: postgres:17
        env:
          POSTGRES_USER: bbs
          POSTGRES_PASSWORD: bbs
          POSTGRES_DB: bbs_test
        ports: ["5432:5432"]
        options: >-
          --health-cmd "pg_isready -U bbs"
          --health-interval 5s
          --health-timeout 5s
          --health-retries 10
      redis:
        image: redis:7
        ports: ["6379:6379"]
        options: >-
          --health-cmd "redis-cli ping"
          --health-interval 5s
          --health-timeout 5s
          --health-retries 10
    steps:
      - uses: actions/checkout@v4
      - uses: actions/setup-go@v5
        with:
          go-version: "1.26"
      - run: go vet ./...
      - run: go test ./...
      - run: go test -tags=integration ./...
        env:
          TEST_DATABASE_URL: postgres://bbs:bbs@localhost:5432/bbs_test?sslmode=disable
          TEST_REDIS_ADDR: localhost:6379
      - run: go build ./...
```

- [ ] **Step 3: 验证命令**

Run: `make vet && make test-unit && make build`

Expected: 全部成功退出,`bin/` 下生成三个可执行文件。

- [ ] **Step 4: 提交**

```bash
git add Makefile .github/workflows/ci.yml
git commit -m "ci: Makefile 与 GitHub Actions 工作流"
```

---

## 完成标准

- `make test-unit`、`make vet`、`make build` 全部通过
- `make test-integration` 在本机 PostgreSQL/Redis 就绪时通过(CI 中始终执行)
- `go run ./cmd/migrate` 可执行迁移,`server` 提供 `/healthz`、`/readyz`、`/metrics`,`worker` 可启动并优雅停机
- 所有提交在 main 分支,历史清晰、每个任务一个提交
