# BBS 第一期 · 计划 7:交付物 Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 交付生产可用的配套:README、.env.example、OpenAPI 文档与浏览入口、初始管理员创建工具、裸机部署文档(systemd + nginx)、Docker 化占位说明。

**Architecture:** 文档与配置文件为主;新增 `cmd/initadmin`(从环境变量创建初始管理员,幂等);OpenAPI YAML 用 `go:embed` 内嵌,`/api/docs/openapi.yaml` 提供访问。

**Tech Stack:** 无新依赖。

---

### Task 1: .env.example 与 README.md

**Files:**
- Create: `.env.example`
- Create: `README.md`

- [ ] **Step 1: 写 .env.example**

```bash
# 应用
APP_ENV=development
HTTP_ADDR=:8080
APP_BASE_URL=http://localhost:8080
CORS_ALLOWED_ORIGINS=*
JWT_SECRET=please-change-me
ACCESS_TOKEN_TTL=15m
REFRESH_TOKEN_TTL=720h

# 数据库与缓存
DATABASE_URL=postgres://bbs:bbs@localhost:5432/bbs?sslmode=disable
REDIS_ADDR=localhost:6379
REDIS_PASSWORD=
REDIS_DB=0

# 功能开关
EMAIL_VERIFICATION_REQUIRED=false
CAPTCHA_ENABLED=false

# SMTP(留空则跳过发信,仅记日志)
SMTP_HOST=
SMTP_PORT=587
SMTP_USER=
SMTP_PASSWORD=
SMTP_FROM=noreply@example.com

# 文件
UPLOAD_DIR=./uploads
```

- [ ] **Step 2: 写 README.md**

内容包含:项目简介、技术栈、目录结构、快速开始(依赖 PostgreSQL/Redis → 配置 .env → `make migrate-up` → `make dev` → `make build` 生产编译)、常用命令表(Makefile 目标)、API 文档入口(`/api/docs/openapi.yaml`)、初始化管理员(`make admin-user`)、部署指引(链接 `deploy/README.md`)、测试(`make test`/`make test-integration`)、第二期规划简述。

- [ ] **Step 3: 提交**

```bash
git add .env.example README.md
git commit -m "docs: README 与 .env.example"
```

---

### Task 2: 初始管理员创建工具(cmd/initadmin)

**Files:**
- Create: `cmd/initadmin/main.go`
- Modify: `Makefile`(追加 `admin-user` 目标)

- [ ] **Step 1: 实现工具**

`cmd/initadmin/main.go`:

```go
package main

import (
	"fmt"
	"os"

	"bbs/internal/auth"
	"bbs/internal/config"
	"bbs/internal/database"
	"bbs/internal/model"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintln(os.Stderr, "加载配置失败:", err)
		os.Exit(1)
	}
	username := os.Getenv("ADMIN_USERNAME")
	password := os.Getenv("ADMIN_PASSWORD")
	email := os.Getenv("ADMIN_EMAIL")
	if username == "" || password == "" || email == "" {
		fmt.Fprintln(os.Stderr, "请设置 ADMIN_USERNAME / ADMIN_PASSWORD / ADMIN_EMAIL")
		os.Exit(1)
	}
	db, err := database.Open(cfg.DatabaseURL)
	if err != nil {
		fmt.Fprintln(os.Stderr, "连接数据库失败:", err)
		os.Exit(1)
	}
	var count int64
	db.Model(&model.User{}).Where("username = ?", username).Count(&count)
	if count > 0 {
		fmt.Println("管理员已存在,跳过")
		return
	}
	hash, err := auth.HashPassword(password)
	if err != nil {
		fmt.Fprintln(os.Stderr, "密码哈希失败:", err)
		os.Exit(1)
	}
	u := &model.User{Username: username, Email: email, PasswordHash: hash, Role: "admin", Status: "normal"}
	if err := db.Create(u).Error; err != nil {
		fmt.Fprintln(os.Stderr, "创建管理员失败:", err)
		os.Exit(1)
	}
	fmt.Println("管理员创建成功:", username)
}
```

`Makefile` 追加:

```makefile
admin-user:
	go run ./cmd/initadmin
```

- [ ] **Step 2: 验证并提交**

Run: `go build ./... && make admin-user`

Expected: 编译通过;未设置 ADMIN_* 时输出提示并退出码 1。

```bash
git add cmd/initadmin/ Makefile
git commit -m "feat: 初始管理员创建工具"
```

---

### Task 3: OpenAPI 文档

**Files:**
- Create: `internal/server/docs/openapi.yaml`(OpenAPI 3.0,唯一来源)
- Create: `internal/server/docs.go`(embed 与路由)
- Modify: `internal/server/app.go`
- Test: `internal/server/docs_test.go`(单元)

- [ ] **Step 1: 写 OpenAPI 基础文档**

`internal/server/docs/openapi.yaml` 内容覆盖:统一响应结构、认证相关(注册/登录/刷新/退出/验证邮箱/找回/重置密码)、用户(me/头像)、论坛(版块/帖子/回复/点赞/收藏/搜索)、互动(通知/私信/关注)、治理(举报/审核/敏感词/封禁)。至少包含以下端点与 200/400/401/403/404 响应示例。以 `openapi: 3.0.3` 开头,`info.title: BBS API`。

核心端点清单:

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| POST | /api/v1/auth/register | 注册 |
| POST | /api/v1/auth/login | 登录 |
| POST | /api/v1/auth/refresh | 刷新令牌 |
| POST | /api/v1/auth/logout | 退出 |
| GET | /api/v1/boards | 版块列表 |
| GET | /api/v1/threads | 帖子列表 |
| POST | /api/v1/threads | 发帖 |
| GET | /api/v1/threads/{id} | 帖子详情 |
| POST | /api/v1/threads/{id}/posts | 回复 |
| GET | /api/v1/threads/{id}/posts | 回复列表 |
| POST | /api/v1/threads/{id}/like | 点赞 |
| GET | /api/v1/search | 搜索 |
| GET | /api/v1/users/me/notifications | 通知列表 |
| GET | /api/v1/users/me/messages | 私信会话 |
| POST | /api/v1/reports | 举报 |
| GET | /api/v1/admin/reports | 举报列表 |
| POST | /api/v1/admin/users/{id}/ban | 封禁 |

每个端点给出 `responses` 与 `requestBody` 的 JSON 示例。

- [ ] **Step 2: 内嵌并提供访问**

`internal/server/docs.go`:

```go
package server

import (
	"embed"

	"github.com/gofiber/fiber/v3"
)

//go:embed all:docs
var docsFS embed.FS

func registerDocs(app *fiber.App) {
	app.Get("/api/docs/openapi.yaml", func(c fiber.Ctx) error {
		data, err := docsFS.ReadFile("docs/openapi.yaml")
		if err != nil {
			return fiber.NewError(fiber.StatusNotFound, "文档不存在")
		}
		c.Set("Content-Type", "application/yaml")
		return c.Send(data)
	})
}
```

注意:embed 路径相对于 `docs.go` 所在包目录,文件统一放在 `internal/server/docs/openapi.yaml`(唯一来源,勿在根目录再放副本)。

- [ ] **Step 3: 注册路由**

`internal/server/app.go` 的 `New` 中 `app.Get("/uploads/*", ...)` 之后追加:

```go
	registerDocs(app)
```

- [ ] **Step 4: 写测试**

`internal/server/docs_test.go`:

```go
package server

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestDocsEndpoint(t *testing.T) {
	app := newTestApp()
	req := httptest.NewRequest(http.MethodGet, "/api/docs/openapi.yaml", nil)
	resp, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("状态 = %d, want 200", resp.StatusCode)
	}
	buf := make([]byte, 32)
	n, _ := resp.Body.Read(buf)
	if n < 7 || string(buf[:7]) != "openapi" {
		t.Errorf("响应不是 OpenAPI 文档: %q", buf[:n])
	}
}
```

- [ ] **Step 5: 验证并提交**

Run: `go test ./internal/server/ -run TestDocsEndpoint -v && go build ./...`

Expected: PASS。

```bash
git add internal/server/
git commit -m "feat: OpenAPI 文档与访问入口"
```

---

### Task 4: 裸机部署文档与配置

**Files:**
- Create: `deploy/systemd/bbs-server.service`
- Create: `deploy/systemd/bbs-worker.service`
- Create: `deploy/nginx/bbs.conf`
- Create: `deploy/README.md`
- Create: `deploy/docker/README.md`

- [ ] **Step 1: systemd 服务单元**

`deploy/systemd/bbs-server.service`:

```ini
[Unit]
Description=BBS API Server
After=network.target postgresql.service redis-server.service

[Service]
User=www-data
WorkingDirectory=/opt/bbs
ExecStart=/opt/bbs/bin/server
EnvironmentFile=/etc/bbs/bbs.env
Restart=always
RestartSec=3
LimitNOFILE=65536

[Install]
WantedBy=multi-user.target
```

`deploy/systemd/bbs-worker.service`:

```ini
[Unit]
Description=BBS Async Worker
After=network.target redis-server.service

[Service]
User=www-data
WorkingDirectory=/opt/bbs
ExecStart=/opt/bbs/bin/worker
EnvironmentFile=/etc/bbs/bbs.env
Restart=always
RestartSec=3

[Install]
WantedBy=multi-user.target
```

- [ ] **Step 2: nginx 反向代理**

`deploy/nginx/bbs.conf`:

```nginx
server {
    listen 80;
    server_name forum.example.com;

    client_max_body_size 10m;

    location / {
        proxy_pass http://127.0.0.1:8080;
        proxy_set_header Host $host;
        proxy_set_header X-Real-IP $remote_addr;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto $scheme;
    }

    location /uploads/ {
        alias /opt/bbs/uploads/;
        expires 7d;
    }
}
```

- [ ] **Step 3: 部署文档**

`deploy/README.md` 内容:环境要求(PostgreSQL 15+/Redis 7+/Go 1.24+)、编译(`make build`)、目录规划(`/opt/bbs/bin`、`/opt/bbs/uploads`、`/etc/bbs/bbs.env`)、数据库初始化(`make migrate-up`)、创建管理员(`ADMIN_USERNAME=... make admin-user`)、systemd 安装步骤、nginx 配置、启停命令、备份建议(PostgreSQL `pg_dump` 每日定时 + 上传目录备份)、日志查看(`journalctl -u bbs-server`)、常见问题。

`deploy/docker/README.md` 内容:说明当前为裸机部署,架构保持 12-factor;后续 Docker 化步骤(多阶段 Dockerfile、docker-compose 编排 api/worker/postgres/redis、健康检查依赖 `/healthz` `/readyz`、环境变量不变)。

- [ ] **Step 4: 提交**

```bash
git add deploy/
git commit -m "docs: 裸机部署文档与 systemd/nginx 配置"
```

---

### Task 5: 最终全量验证

- [ ] **Step 1: 运行完整验证**

Run: `gofmt -l internal/ cmd/ pkg/; make vet; make test-unit; make test-integration; make build`

Expected: gofmt 无输出;vet、单元、集成、构建全部通过。

- [ ] **Step 2: 检查工作区**

Run: `git status --short`

Expected: 干净(仅 bin/ 等被忽略文件)。

- [ ] **Step 3: 最终提交(如有格式修正)**

```bash
git add -A
git commit -m "chore: 最终格式修正"
```

---

## 完成标准

- README 与 .env.example 齐全;`make admin-user` 可创建初始管理员
- `/api/docs/openapi.yaml` 返回 OpenAPI 3.0 文档
- deploy 目录包含 systemd 双服务单元、nginx 配置、部署文档与 Docker 化占位说明
- 全部验证命令通过,工作区干净
