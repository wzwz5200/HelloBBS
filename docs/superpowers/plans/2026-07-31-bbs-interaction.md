# BBS 第一期 · 计划 4:互动(通知/私信/关注)Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 实现互动功能:站内通知(被回复/被点赞/@提及,异步生成)、私信、关注用户,并在论坛内容流程中接入通知任务。

**Architecture:** 新增 `internal/notification`、`internal/message`、`internal/follow` 三个领域包;迁移 `000003` 建三张表。通知通过 asynq 异步生成(论坛服务只入队,worker 消费写库),未读数用 Redis 计数(缺失时回退 DB 全量统计)。论坛 `NewService` 改为可变参数接收 asynq client,保持既有调用兼容。

**Tech Stack:** 沿用现有栈。新增依赖:无。

---

### Task 1: 迁移 000003 与模型

**Files:**
- Create: `migrations/000003_interaction.up.sql`、`migrations/000003_interaction.down.sql`
- Create: `internal/model/notification.go`、`internal/model/message.go`、`internal/model/follow.go`
- Modify: `internal/database/migrate_test.go`(表数量 7 → 10)

- [ ] **Step 1: 写迁移 SQL**

`migrations/000003_interaction.up.sql`:

```sql
CREATE TABLE notifications (
    id BIGSERIAL PRIMARY KEY,
    recipient_id BIGINT NOT NULL REFERENCES users(id),
    actor_id BIGINT,
    type VARCHAR(16) NOT NULL,
    ref_type VARCHAR(16) NOT NULL,
    ref_id BIGINT NOT NULL,
    is_read BOOLEAN NOT NULL DEFAULT FALSE,
    read_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX idx_notifications_recipient ON notifications (recipient_id, is_read, created_at DESC);

CREATE TABLE messages (
    id BIGSERIAL PRIMARY KEY,
    sender_id BIGINT NOT NULL REFERENCES users(id),
    recipient_id BIGINT NOT NULL REFERENCES users(id),
    content TEXT NOT NULL,
    is_read BOOLEAN NOT NULL DEFAULT FALSE,
    read_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX idx_messages_recipient ON messages (recipient_id, created_at DESC);
CREATE INDEX idx_messages_sender ON messages (sender_id, created_at DESC);

CREATE TABLE follows (
    id BIGSERIAL PRIMARY KEY,
    follower_id BIGINT NOT NULL REFERENCES users(id),
    followee_id BIGINT NOT NULL REFERENCES users(id),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (follower_id, followee_id)
);
CREATE INDEX idx_follows_followee ON follows (followee_id);
```

`migrations/000003_interaction.down.sql`:

```sql
DROP TABLE IF EXISTS follows;
DROP TABLE IF EXISTS messages;
DROP TABLE IF EXISTS notifications;
```

- [ ] **Step 2: 更新迁移测试**

`migrate_test.go` 中表名列表追加 `'notifications', 'messages', 'follows'`,数量断言 `7` 改为 `10`。

- [ ] **Step 3: 定义模型**

`internal/model/notification.go`:

```go
package model

import "time"

type Notification struct {
	ID          int64      `gorm:"primaryKey" json:"id"`
	RecipientID int64      `gorm:"not null;index" json:"recipient_id"`
	ActorID     *int64     `json:"actor_id"`
	Type        string     `gorm:"size:16;not null" json:"type"`
	RefType     string     `gorm:"size:16;not null" json:"ref_type"`
	RefID       int64      `gorm:"not null" json:"ref_id"`
	IsRead      bool       `gorm:"not null;default:false" json:"is_read"`
	ReadAt      *time.Time `json:"read_at"`
	CreatedAt   time.Time  `json:"created_at"`
}
```

`internal/model/message.go`:

```go
package model

import "time"

type Message struct {
	ID          int64      `gorm:"primaryKey" json:"id"`
	SenderID    int64      `gorm:"not null;index" json:"sender_id"`
	RecipientID int64      `gorm:"not null;index" json:"recipient_id"`
	Content     string     `gorm:"not null" json:"content"`
	IsRead      bool       `gorm:"not null;default:false" json:"is_read"`
	ReadAt      *time.Time `json:"read_at"`
	CreatedAt   time.Time  `json:"created_at"`
}
```

`internal/model/follow.go`:

```go
package model

import "time"

type Follow struct {
	ID         int64     `gorm:"primaryKey" json:"id"`
	FollowerID int64     `gorm:"not null;index" json:"follower_id"`
	FolloweeID int64     `gorm:"not null;index" json:"followee_id"`
	CreatedAt  time.Time `json:"created_at"`
}

func (Follow) TableName() string { return "follows" }
```

- [ ] **Step 4: 运行确认通过并提交**

Run: `go build ./... && TEST_DATABASE_URL=postgres://bbs:bbs@localhost:5432/bbs?sslmode=disable go test -tags=integration ./internal/database/ -run TestMigrateUp -v`

Expected: PASS。

```bash
git add migrations/ internal/model/ internal/database/
git commit -m "feat: 互动迁移 000003 与模型"
```

---

### Task 2: 通知任务类型与处理器(task)

**Files:**
- Modify: `internal/task/task.go`
- Modify: `internal/task/task_test.go`

- [ ] **Step 1: 追加失败测试**

```go
func TestCreateNotificationPayloadRoundTrip(t *testing.T) {
	p := CreateNotificationPayload{RecipientID: 1, ActorID: 2, Type: "reply", RefType: "thread", RefID: 9}
	b, _ := json.Marshal(p)
	var p2 CreateNotificationPayload
	if err := json.Unmarshal(b, &p2); err != nil {
		t.Fatal(err)
	}
	if p2.RecipientID != 1 || p2.Type != "reply" || p2.RefID != 9 {
		t.Errorf("roundtrip 失败: %+v", p2)
	}
}
```

- [ ] **Step 2: 运行确认失败**

Run: `go test ./internal/task/ -run TestCreateNotification -v`

Expected: FAIL,`undefined: CreateNotificationPayload`。

- [ ] **Step 3: 实现任务类型**

追加到 `internal/task/task.go`:

```go
const TypeCreateNotification = "notification:create"

type CreateNotificationPayload struct {
	RecipientID int64  `json:"recipient_id"`
	ActorID     int64  `json:"actor_id"`
	Type        string `json:"type"`
	RefType     string `json:"ref_type"`
	RefID       int64  `json:"ref_id"`
}

func EnqueueCreateNotification(client *asynq.Client, p CreateNotificationPayload) error {
	if client == nil {
		return errors.New("asynq client 为 nil")
	}
	payload, err := json.Marshal(p)
	if err != nil {
		return err
	}
	_, err = client.Enqueue(asynq.NewTask(TypeCreateNotification, payload))
	return err
}
```

- [ ] **Step 4: 运行确认通过并提交**

Run: `go test ./internal/task/ -v`

Expected: 全部 PASS。

```bash
git add internal/task/
git commit -m "feat: 通知任务类型"
```

---

### Task 3: 通知模块(notification)

**Files:**
- Create: `internal/notification/repo.go`、`service.go`、`handler.go`
- Test: `internal/notification/notification_test.go`(integration 标签)

- [ ] **Step 1: 写失败测试**

`internal/notification/notification_test.go`:

```go
//go:build integration

package notification

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"bbs/internal/auth"
	"bbs/internal/database"
	"bbs/internal/model"
	"gorm.io/gorm"
)

func createUser(t *testing.T, db *gorm.DB, username string) int64 {
	t.Helper()
	hash, _ := auth.HashPassword("Password123")
	u := &model.User{Username: username, Email: username + "@example.com", PasswordHash: hash, Role: "user", Status: "normal"}
	if err := db.Create(u).Error; err != nil {
		t.Fatalf("创建用户失败: %v", err)
	}
	return u.ID
}

func TestNotificationCRUD(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("未设置 TEST_DATABASE_URL")
	}
	gdb, err := database.Open(dsn)
	if err != nil {
		t.Fatal(err)
	}
	svc := NewService(NewRepo(gdb))
	ctx := context.Background()
	uid := createUser(t, gdb, fmt.Sprintf("ntf_%d", time.Now().UnixNano()%100000000))

	if err := svc.Create(ctx, uid, 0, "reply", "thread", 10); err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	items, total, err := svc.List(ctx, uid, 1, 20)
	if err != nil {
		t.Fatal(err)
	}
	if total < 1 || len(items) != 1 || items[0].Type != "reply" {
		t.Errorf("通知列表异常: total=%d items=%+v", total, items)
	}
	n, err := svc.UnreadCount(ctx, uid)
	if err != nil {
		t.Fatal(err)
	}
	if n < 1 {
		t.Errorf("未读数 = %d, want >= 1", n)
	}
	if err := svc.MarkAllRead(ctx, uid); err != nil {
		t.Fatal(err)
	}
	n, _ = svc.UnreadCount(ctx, uid)
	if n != 0 {
		t.Errorf("全部已读后未读数 = %d, want 0", n)
	}
}
```

- [ ] **Step 2: 运行确认失败**

Run: `TEST_DATABASE_URL=postgres://bbs:bbs@localhost:5432/bbs?sslmode=disable go test -tags=integration ./internal/notification/ -v`

Expected: FAIL,`undefined: NewService`。

- [ ] **Step 3: 实现 repo 与 service**

`internal/notification/repo.go`:

```go
package notification

import (
	"time"

	"gorm.io/gorm"

	"bbs/internal/model"
)

type Repo struct{ db *gorm.DB }

func NewRepo(db *gorm.DB) *Repo { return &Repo{db: db} }

func (r *Repo) Create(n *model.Notification) error { return r.db.Create(n).Error }

func (r *Repo) List(userID int64, page, pageSize int) ([]model.Notification, int64, error) {
	q := r.db.Model(&model.Notification{}).Where("recipient_id = ?", userID)
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var items []model.Notification
	if err := q.Order("created_at DESC, id DESC").
		Offset((page - 1) * pageSize).Limit(pageSize).Find(&items).Error; err != nil {
		return nil, 0, err
	}
	return items, total, nil
}

func (r *Repo) CountUnread(userID int64) (int64, error) {
	var n int64
	if err := r.db.Model(&model.Notification{}).
		Where("recipient_id = ? AND is_read = ?", userID, false).Count(&n).Error; err != nil {
		return 0, err
	}
	return n, nil
}

func (r *Repo) MarkRead(id, userID int64) error {
	now := time.Now()
	return r.db.Model(&model.Notification{}).
		Where("id = ? AND recipient_id = ?", id, userID).
		Updates(map[string]any{"is_read": true, "read_at": now}).Error
}

func (r *Repo) MarkAllRead(userID int64) error {
	now := time.Now()
	return r.db.Model(&model.Notification{}).
		Where("recipient_id = ? AND is_read = ?", userID, false).
		Updates(map[string]any{"is_read": true, "read_at": now}).Error
}
```

`internal/notification/service.go`:

```go
package notification

import (
	"context"
	"time"

	"github.com/redis/go-redis/v9"

	"bbs/internal/model"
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

func (s *Service) MarkAllRead(ctx context.Context, userID int64) error {
	if err := s.repo.MarkAllRead(userID); err != nil {
		return err
	}
	if s.rdb != nil {
		_ = s.rdb.Set(ctx, unreadKey+itoa(userID), 0, 30*24*time.Hour).Err()
	}
	return nil
}
```

注意:`service.go` 需要 import `"fmt"`。

`internal/notification/handler.go`:

```go
package notification

import (
	"context"
	"time"

	"github.com/gofiber/fiber/v3"

	"bbs/internal/middleware"
	"bbs/internal/response"
)

type Handler struct{ svc *Service }

func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

func (h *Handler) List(c fiber.Ctx) error {
	page, pageSize := parsePagination(c)
	ctx, cancel := context.WithTimeout(c.Context(), 10*time.Second)
	defer cancel()
	items, total, err := h.svc.List(ctx, middleware.UserID(c), page, pageSize)
	if err != nil {
		return response.WriteError(c, err)
	}
	return response.OK(c, map[string]any{
		"items": items, "total": total, "page": page, "page_size": pageSize,
	})
}

func (h *Handler) UnreadCount(c fiber.Ctx) error {
	ctx, cancel := context.WithTimeout(c.Context(), 10*time.Second)
	defer cancel()
	n, err := h.svc.UnreadCount(ctx, middleware.UserID(c))
	if err != nil {
		return response.WriteError(c, err)
	}
	return response.OK(c, map[string]int64{"unread": n})
}

func (h *Handler) MarkAllRead(c fiber.Ctx) error {
	ctx, cancel := context.WithTimeout(c.Context(), 10*time.Second)
	defer cancel()
	if err := h.svc.MarkAllRead(ctx, middleware.UserID(c)); err != nil {
		return response.WriteError(c, err)
	}
	return response.OK(c, map[string]string{"message": "已全部标记为已读"})
}

func parsePagination(c fiber.Ctx) (int, int) {
	page := fiber.Query[int](c, "page", 1)
	if page < 1 {
		page = 1
	}
	pageSize := fiber.Query[int](c, "page_size", 20)
	if pageSize < 1 {
		pageSize = 20
	}
	if pageSize > 50 {
		pageSize = 50
	}
	return page, pageSize
}
```

- [ ] **Step 4: 运行确认通过并提交**

Run: `TEST_DATABASE_URL=postgres://bbs:bbs@localhost:5432/bbs?sslmode=disable TEST_REDIS_ADDR=localhost:6379 go test -tags=integration ./internal/notification/ -v`

Expected: PASS。

```bash
git add internal/notification/
git commit -m "feat: 通知模块"
```

---

### Task 4: 私信模块(message)

**Files:**
- Create: `internal/message/repo.go`、`service.go`、`handler.go`
- Test: `internal/message/message_test.go`(integration 标签)

- [ ] **Step 1: 写失败测试**

`internal/message/message_test.go`:

```go
//go:build integration

package message

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"bbs/internal/auth"
	"bbs/internal/database"
	"bbs/internal/model"
	"gorm.io/gorm"
)

func createUser(t *testing.T, db *gorm.DB, username string) int64 {
	t.Helper()
	hash, _ := auth.HashPassword("Password123")
	u := &model.User{Username: username, Email: username + "@example.com", PasswordHash: hash, Role: "user", Status: "normal"}
	if err := db.Create(u).Error; err != nil {
		t.Fatalf("创建用户失败: %v", err)
	}
	return u.ID
}

func TestSendAndList(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("未设置 TEST_DATABASE_URL")
	}
	gdb, err := database.Open(dsn)
	if err != nil {
		t.Fatal(err)
	}
	svc := NewService(NewRepo(gdb))
	ctx := context.Background()
	u1 := createUser(t, gdb, fmt.Sprintf("msg_%d_a", time.Now().UnixNano()%100000000))
	u2 := createUser(t, gdb, fmt.Sprintf("msg_%d_b", time.Now().UnixNano()%100000000))

	if err := svc.Send(ctx, u1, u2, "你好"); err != nil {
		t.Fatalf("Send() error = %v", err)
	}
	if err := svc.Send(ctx, u2, u1, "回复你"); err != nil {
		t.Fatal(err)
	}
	items, total, err := svc.Conversation(ctx, u1, u2, 1, 20)
	if err != nil {
		t.Fatal(err)
	}
	if total != 2 || len(items) != 2 {
		t.Errorf("会话消息 total=%d len=%d, want 2/2", total, len(items))
	}
	n, err := svc.UnreadCount(ctx, u1)
	if err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Errorf("user1 未读 = %d, want 1", n)
	}
	if err := svc.MarkRead(ctx, items[0].ID, u1); err != nil {
		t.Fatal(err)
	}
	convs, err := svc.Conversations(ctx, u1, 1, 20)
	if err != nil {
		t.Fatal(err)
	}
	if len(convs) != 1 || convs[0].OtherID != u2 {
		t.Errorf("会话列表异常: %+v", convs)
	}
}
```

- [ ] **Step 2: 运行确认失败**

Run: `TEST_DATABASE_URL=postgres://bbs:bbs@localhost:5432/bbs?sslmode=disable go test -tags=integration ./internal/message/ -v`

Expected: FAIL,`undefined: NewService`。

- [ ] **Step 3: 实现 repo 与 service**

`internal/message/repo.go`:

```go
package message

import (
	"time"

	"gorm.io/gorm"

	"bbs/internal/model"
)

type Repo struct{ db *gorm.DB }

func NewRepo(db *gorm.DB) *Repo { return &Repo{db: db} }

func (r *Repo) Create(m *model.Message) error { return r.db.Create(m).Error }

func (r *Repo) Conversation(userID, otherID int64, page, pageSize int) ([]model.Message, int64, error) {
	q := r.db.Model(&model.Message{}).
		Where("(sender_id = ? AND recipient_id = ?) OR (sender_id = ? AND recipient_id = ?)",
			userID, otherID, otherID, userID)
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var items []model.Message
	if err := q.Order("created_at DESC, id DESC").
		Offset((page - 1) * pageSize).Limit(pageSize).Find(&items).Error; err != nil {
		return nil, 0, err
	}
	return items, total, nil
}

func (r *Repo) CountUnread(userID int64) (int64, error) {
	var n int64
	if err := r.db.Model(&model.Message{}).
		Where("recipient_id = ? AND is_read = ?", userID, false).Count(&n).Error; err != nil {
		return 0, err
	}
	return n, nil
}

func (r *Repo) MarkRead(id, userID int64) error {
	now := time.Now()
	return r.db.Model(&model.Message{}).
		Where("id = ? AND recipient_id = ?", id, userID).
		Updates(map[string]any{"is_read": true, "read_at": now}).Error
}

func (r *Repo) Recent(userID int64, limit int) ([]model.Message, error) {
	var items []model.Message
	if err := r.db.Model(&model.Message{}).
		Where("sender_id = ? OR recipient_id = ?", userID, userID).
		Order("created_at DESC, id DESC").Limit(limit).Find(&items).Error; err != nil {
		return nil, err
	}
	return items, nil
}
```

`internal/message/service.go`:

```go
package message

import (
	"context"
	"sort"
	"strings"

	"bbs/internal/model"
)

type Service struct{ repo *Repo }

func NewService(repo *Repo) *Service { return &Service{repo: repo} }

func (s *Service) Send(ctx context.Context, senderID, recipientID int64, content string) (*model.Message, error) {
	content = strings.TrimSpace(content)
	if len([]rune(content)) < 1 || len([]rune(content)) > 5000 {
		return nil, NewMsgError("content_invalid", "私信内容需为 1-5000 字")
	}
	if senderID == recipientID {
		return nil, NewMsgError("self_message", "不能给自己发私信")
	}
	m := &model.Message{SenderID: senderID, RecipientID: recipientID, Content: content}
	if err := s.repo.Create(m); err != nil {
		return nil, err
	}
	return m, nil
}

func (s *Service) Conversation(ctx context.Context, userID, otherID int64, page, pageSize int) ([]model.Message, int64, error) {
	if page < 1 {
		page = 1
	}
	if pageSize < 1 || pageSize > 50 {
		pageSize = 20
	}
	return s.repo.Conversation(userID, otherID, page, pageSize)
}

func (s *Service) UnreadCount(ctx context.Context, userID int64) (int64, error) {
	return s.repo.CountUnread(userID)
}

func (s *Service) MarkRead(ctx context.Context, id, userID int64) error {
	return s.repo.MarkRead(id, userID)
}

type ConversationDTO struct {
	OtherID    int64  `json:"other_id"`
	LastContent string `json:"last_content"`
	LastAt     string `json:"last_at"`
	Unread     int    `json:"unread"`
}

func (s *Service) Conversations(ctx context.Context, userID int64, page, pageSize int) ([]ConversationDTO, error) {
	_ = page
	_ = pageSize
	items, err := s.repo.Recent(userID, 200)
	if err != nil {
		return nil, err
	}
	byOther := map[int64][]model.Message{}
	for _, m := range items {
		other := m.SenderID
		if other == userID {
			other = m.RecipientID
		}
		byOther[other] = append(byOther[other], m)
	}
	out := make([]ConversationDTO, 0, len(byOther))
	for other, msgs := range byOther {
		last := msgs[0]
		unread := 0
		for _, m := range msgs {
			if m.RecipientID == userID && !m.IsRead {
				unread++
			}
		}
		out = append(out, ConversationDTO{
			OtherID: other, LastContent: last.Content,
			LastAt: last.CreatedAt.Format("2006-01-02T15:04:05Z07:00"), Unread: unread,
		})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].LastAt > out[j].LastAt })
	return out, nil
}
```

`internal/message/errors.go`:

```go
package message

import "bbs/internal/response"

func NewMsgError(code, msg string) error {
	return response.NewError(code, msg, 400)
}
```

`internal/message/handler.go`:

```go
package message

import (
	"context"
	"time"

	"github.com/gofiber/fiber/v3"

	"bbs/internal/middleware"
	"bbs/internal/response"
)

type Handler struct{ svc *Service }

func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

type sendBody struct {
	RecipientID int64  `json:"recipient_id" validate:"required,gt=0"`
	Content     string `json:"content" validate:"required"`
}

func (h *Handler) Send(c fiber.Ctx) error {
	var body sendBody
	if err := c.Bind().Body(&body); err != nil {
		return response.WriteError(c, response.NewError("invalid_body", "请求体格式错误", 400))
	}
	ctx, cancel := context.WithTimeout(c.Context(), 10*time.Second)
	defer cancel()
	m, err := h.svc.Send(ctx, middleware.UserID(c), body.RecipientID, body.Content)
	if err != nil {
		return response.WriteError(c, err)
	}
	return response.Created(c, m)
}

func (h *Handler) Conversation(c fiber.Ctx) error {
	other := fiber.Params[int64](c, "id")
	page := fiber.Query[int](c, "page", 1)
	pageSize := fiber.Query[int](c, "page_size", 20)
	if pageSize > 50 {
		pageSize = 50
	}
	ctx, cancel := context.WithTimeout(c.Context(), 10*time.Second)
	defer cancel()
	items, total, err := h.svc.Conversation(ctx, middleware.UserID(c), other, page, pageSize)
	if err != nil {
		return response.WriteError(c, err)
	}
	return response.OK(c, map[string]any{"items": items, "total": total, "page": page, "page_size": pageSize})
}

func (h *Handler) UnreadCount(c fiber.Ctx) error {
	ctx, cancel := context.WithTimeout(c.Context(), 10*time.Second)
	defer cancel()
	n, err := h.svc.UnreadCount(ctx, middleware.UserID(c))
	if err != nil {
		return response.WriteError(c, err)
	}
	return response.OK(c, map[string]int64{"unread": n})
}

func (h *Handler) MarkRead(c fiber.Ctx) error {
	id := fiber.Params[int64](c, "id")
	ctx, cancel := context.WithTimeout(c.Context(), 10*time.Second)
	defer cancel()
	if err := h.svc.MarkRead(ctx, id, middleware.UserID(c)); err != nil {
		return response.WriteError(c, err)
	}
	return response.OK(c, map[string]string{"message": "已读"})
}

func (h *Handler) Conversations(c fiber.Ctx) error {
	page := fiber.Query[int](c, "page", 1)
	pageSize := fiber.Query[int](c, "page_size", 20)
	ctx, cancel := context.WithTimeout(c.Context(), 10*time.Second)
	defer cancel()
	convs, err := h.svc.Conversations(ctx, middleware.UserID(c), page, pageSize)
	if err != nil {
		return response.WriteError(c, err)
	}
	return response.OK(c, convs)
}
```

- [ ] **Step 4: 运行确认通过并提交**

Run: `TEST_DATABASE_URL=postgres://bbs:bbs@localhost:5432/bbs?sslmode=disable go test -tags=integration ./internal/message/ -v && go build ./...`

Expected: PASS。

```bash
git add internal/message/
git commit -m "feat: 私信模块"
```

---

### Task 5: 关注模块(follow)

**Files:**
- Create: `internal/follow/repo.go`、`service.go`、`handler.go`
- Test: `internal/follow/follow_test.go`(integration 标签)

- [ ] **Step 1: 写失败测试**

`internal/follow/follow_test.go`:

```go
//go:build integration

package follow

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"bbs/internal/auth"
	"bbs/internal/database"
	"bbs/internal/model"
	"gorm.io/gorm"
)

func createUser(t *testing.T, db *gorm.DB, username string) int64 {
	t.Helper()
	hash, _ := auth.HashPassword("Password123")
	u := &model.User{Username: username, Email: username + "@example.com", PasswordHash: hash, Role: "user", Status: "normal"}
	if err := db.Create(u).Error; err != nil {
		t.Fatalf("创建用户失败: %v", err)
	}
	return u.ID
}

func TestFollowToggleAndLists(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("未设置 TEST_DATABASE_URL")
	}
	gdb, err := database.Open(dsn)
	if err != nil {
		t.Fatal(err)
	}
	svc := NewService(NewRepo(gdb))
	ctx := context.Background()
	u1 := createUser(t, gdb, fmt.Sprintf("flw_%d_a", time.Now().UnixNano()%100000000))
	u2 := createUser(t, gdb, fmt.Sprintf("flw_%d_b", time.Now().UnixNano()%100000000))

	following, err := svc.Toggle(ctx, u1, u2)
	if err != nil {
		t.Fatal(err)
	}
	if !following {
		t.Error("首次关注应为 true")
	}
	following, err = svc.Toggle(ctx, u1, u2)
	if err != nil {
		t.Fatal(err)
	}
	if following {
		t.Error("再次切换应取消关注")
	}
	_, err = svc.Toggle(ctx, u1, u2)
	if err != nil {
		t.Fatal(err)
	}
	items, total, err := svc.Followers(ctx, u2, 1, 20)
	if err != nil {
		t.Fatal(err)
	}
	if total != 1 || len(items) != 1 || items[0] != u1 {
		t.Errorf("粉丝列表异常: %+v total=%d", items, total)
	}
	items, total, err = svc.Following(ctx, u1, 1, 20)
	if err != nil {
		t.Fatal(err)
	}
	if total != 1 || len(items) != 1 || items[0] != u2 {
		t.Errorf("关注列表异常: %+v total=%d", items, total)
	}
}
```

- [ ] **Step 2: 运行确认失败**

Run: `TEST_DATABASE_URL=postgres://bbs:bbs@localhost:5432/bbs?sslmode=disable go test -tags=integration ./internal/follow/ -v`

Expected: FAIL,`undefined: NewService`。

- [ ] **Step 3: 实现 repo、service、handler**

`internal/follow/repo.go`:

```go
package follow

import (
	"gorm.io/gorm"

	"bbs/internal/model"
)

type Repo struct{ db *gorm.DB }

func NewRepo(db *gorm.DB) *Repo { return &Repo{db: db} }

func (r *Repo) Exists(followerID, followeeID int64) (bool, error) {
	var n int64
	if err := r.db.Model(&model.Follow{}).
		Where("follower_id = ? AND followee_id = ?", followerID, followeeID).Count(&n).Error; err != nil {
		return false, err
	}
	return n > 0, nil
}

func (r *Repo) Create(f *model.Follow) error { return r.db.Create(f).Error }

func (r *Repo) Delete(followerID, followeeID int64) error {
	return r.db.Where("follower_id = ? AND followee_id = ?", followerID, followeeID).
		Delete(&model.Follow{}).Error
}

func (r *Repo) FollowerIDs(userID int64, page, pageSize int) ([]int64, int64, error) {
	return r.userIDs("followee_id = ?", userID, page, pageSize)
}

func (r *Repo) FollowingIDs(userID int64, page, pageSize int) ([]int64, int64, error) {
	return r.userIDs("follower_id = ?", userID, page, pageSize)
}

func (r *Repo) userIDs(where string, userID int64, page, pageSize int) ([]int64, int64, error) {
	q := r.db.Model(&model.Follow{}).Where(where, userID)
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var rows []model.Follow
	if err := q.Order("created_at DESC").Offset((page - 1) * pageSize).Limit(pageSize).Find(&rows).Error; err != nil {
		return nil, 0, err
	}
	ids := make([]int64, 0, len(rows))
	for _, f := range rows {
		if where == "followee_id = ?" {
			ids = append(ids, f.FollowerID)
		} else {
			ids = append(ids, f.FolloweeID)
		}
	}
	return ids, total, nil
}
```

`internal/follow/service.go`:

```go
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
```

`internal/follow/errors.go`:

```go
package follow

import "errors"

var ErrSelfFollow = errors.New("不能关注自己")
```

`internal/follow/handler.go`:

```go
package follow

import (
	"context"
	"time"

	"github.com/gofiber/fiber/v3"

	"bbs/internal/middleware"
	"bbs/internal/response"
)

type Handler struct{ svc *Service }

func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

func (h *Handler) Toggle(c fiber.Ctx) error {
	id := fiber.Params[int64](c, "id")
	ctx, cancel := context.WithTimeout(c.Context(), 10*time.Second)
	defer cancel()
	following, err := h.svc.Toggle(ctx, middleware.UserID(c), id)
	if err != nil {
		return response.WriteError(c, response.NewError("self_follow", "不能关注自己", 400))
	}
	return response.OK(c, map[string]bool{"following": following})
}

func (h *Handler) Followers(c fiber.Ctx) error {
	id := fiber.Params[int64](c, "id")
	page := fiber.Query[int](c, "page", 1)
	pageSize := fiber.Query[int](c, "page_size", 20)
	if pageSize > 50 {
		pageSize = 50
	}
	ctx, cancel := context.WithTimeout(c.Context(), 10*time.Second)
	defer cancel()
	items, total, err := h.svc.Followers(ctx, id, page, pageSize)
	if err != nil {
		return response.WriteError(c, err)
	}
	return response.OK(c, map[string]any{"items": items, "total": total, "page": page, "page_size": pageSize})
}

func (h *Handler) Following(c fiber.Ctx) error {
	id := fiber.Params[int64](c, "id")
	page := fiber.Query[int](c, "page", 1)
	pageSize := fiber.Query[int](c, "page_size", 20)
	if pageSize > 50 {
		pageSize = 50
	}
	ctx, cancel := context.WithTimeout(c.Context(), 10*time.Second)
	defer cancel()
	items, total, err := h.svc.Following(ctx, id, page, pageSize)
	if err != nil {
		return response.WriteError(c, err)
	}
	return response.OK(c, map[string]any{"items": items, "total": total, "page": page, "page_size": pageSize})
}
```

- [ ] **Step 4: 运行确认通过并提交**

Run: `TEST_DATABASE_URL=postgres://bbs:bbs@localhost:5432/bbs?sslmode=disable go test -tags=integration ./internal/follow/ -v`

Expected: PASS。

```bash
git add internal/follow/
git commit -m "feat: 关注模块"
```

---

### Task 6: 论坛联动(回复/点赞/@提及通知)

**Files:**
- Modify: `internal/forum/service.go`
- Test: `internal/forum/notify_test.go`(integration 标签)

- [ ] **Step 1: 改造 NewService 支持任务客户端**

`internal/forum/service.go` 中:

```go
type Service struct {
	repo *Repo
	task *asynq.Client
}

func NewService(repo *Repo, taskClient ...*asynq.Client) *Service {
	s := &Service{repo: repo}
	if len(taskClient) > 0 {
		s.task = taskClient[0]
	}
	return s
}
```

补 import `"github.com/hibiken/asynq"`、`"bbs/internal/task"`、`"regexp"`。

- [ ] **Step 2: 写失败测试**

`internal/forum/notify_test.go`:

```go
//go:build integration

package forum

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/hibiken/asynq"

	"bbs/internal/database"
	"bbs/internal/task"
)

func TestReplyEnqueuesNotification(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	raddr := os.Getenv("TEST_REDIS_ADDR")
	if dsn == "" || raddr == "" {
		t.Skip("未设置 TEST_DATABASE_URL / TEST_REDIS_ADDR")
	}
	gdb, err := database.Open(dsn)
	if err != nil {
		t.Fatal(err)
	}
	client := asynq.NewClient(asynq.RedisClientOpt{Addr: raddr})
	defer client.Close()
	svc := NewService(NewRepo(gdb), client)
	ctx := context.Background()
	uname := fmt.Sprintf("ntf_%d", time.Now().UnixNano()%100000000)
	author := createUser(t, gdb, uname, "user")
	replier := createUser(t, gdb, uname+"_r", "user")

	thread, err := svc.CreateThread(ctx, CreateThreadParams{
		BoardSlug: "general", AuthorID: author, Title: "通知测试", Content: "正文",
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreatePost(ctx, thread.ID, replier, 0, "@"+uname+" 你好"); err != nil {
		t.Fatal(err)
	}

	inspector := asynq.NewInspector(asynq.RedisClientOpt{Addr: raddr})
	keys, err := inspector.ListPendingTasks("default")
	if err != nil {
		t.Fatalf("查询队列失败: %v", err)
	}
	hasReply := false
	hasMention := false
	for _, k := range keys {
		if k.Type == task.TypeCreateNotification {
			if string(k.Payload) == "" {
				continue
			}
			var p task.CreateNotificationPayload
			_ = json.Unmarshal(k.Payload, &p)
			if p.Type == "reply" {
				hasReply = true
			}
			if p.Type == "mention" {
				hasMention = true
			}
		}
	}
	if !hasReply {
		t.Error("回复后应有 reply 通知任务")
	}
	if !hasMention {
		t.Error("@提及后应有 mention 通知任务")
	}
	_ = inspector.DeleteAllPendingTasks("default")
}
```

该测试需要 import `"encoding/json"`。

- [ ] **Step 3: 实现通知联动**

在 `internal/forum/service.go` 追加:

```go
var mentionRegexp = regexp.MustCompile(`@([a-zA-Z0-9_]{3,20})`)

func (s *Service) enqueueNotification(recipientID, actorID int64, typ, refType string, refID int64) {
	if s.task == nil || recipientID == actorID {
		return
	}
	_ = task.EnqueueCreateNotification(s.task, task.CreateNotificationPayload{
		RecipientID: recipientID, ActorID: actorID,
		Type: typ, RefType: refType, RefID: refID,
	})
}
```

在 `CreatePost` 末尾(更新回复元数据之后)追加:

```go
	s.enqueueNotification(thread.AuthorID, authorID, "reply", "thread", threadID)
	for _, name := range s.mentionUsers(content, threadID, authorID) {
		if user, err := s.repo.FindUserByUsername(name); err == nil && user.ID != thread.AuthorID {
			s.enqueueNotification(user.ID, authorID, "mention", "post", p.ID)
		}
	}
```

并实现 `mentionUsers` 与仓库 `FindUserByUsername`:

```go
func (s *Service) mentionUsers(content string, threadID, actorID int64) []string {
	seen := map[string]bool{}
	var out []string
	for _, m := range mentionRegexp.FindAllStringSubmatch(content, -1) {
		name := m[1]
		if name != "" && !seen[name] {
			seen[name] = true
			out = append(out, name)
		}
		if len(out) >= 10 {
			break
		}
	}
	return out
}
```

仓库 `internal/forum/repo.go` 追加:

```go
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
```

在 `ToggleLike` 中,点赞成功(返回 `!exists == true`)后追加通知:

```go
	if !exists {
		if targetType == "thread" {
			if t, err := s.repo.FindThreadByID(targetID); err == nil {
				s.enqueueNotification(t.AuthorID, userID, "like", "thread", targetID)
			}
		} else {
			if p, err := s.repo.FindPostByID(targetID); err == nil {
				s.enqueueNotification(p.AuthorID, userID, "like", "post", targetID)
			}
		}
	}
```

- [ ] **Step 4: 运行确认通过并提交**

Run: `TEST_DATABASE_URL=postgres://bbs:bbs@localhost:5432/bbs?sslmode=disable TEST_REDIS_ADDR=localhost:6379 go test -tags=integration ./internal/forum/ -run TestReplyEnqueuesNotification -v && go build ./...`

Expected: PASS。

```bash
git add internal/forum/
git commit -m "feat: 论坛联动通知(回复/点赞/@提及)"
```

---

### Task 7: 路由接入与端到端验证

**Files:**
- Modify: `internal/server/app.go`
- Modify: `cmd/worker/main.go`(注册通知任务处理器)
- Test: `internal/server/interaction_api_test.go`(integration 标签)

- [ ] **Step 1: worker 注册通知处理器**

`cmd/worker/main.go` 中 `mux.HandleFunc(...)` 处追加:

```go
	db, err := database.Open(cfg.DatabaseURL)
	if err != nil {
		logger.Error("连接数据库失败", "error", err)
		os.Exit(1)
	}
	rdb := redisx.NewClient(cfg.RedisAddr, cfg.RedisPassword, cfg.RedisDB)
	mux.HandleFunc(task.TypeCreateNotification, task.HandleCreateNotification(db, rdb))
```

补 import `"bbs/internal/database"`、`"bbs/internal/redisx"`。

`internal/task/task.go` 追加处理器:

```go
func HandleCreateNotification(db *gorm.DB, rdb *redis.Client) asynq.HandlerFunc {
	return func(ctx context.Context, t *asynq.Task) error {
		var p CreateNotificationPayload
		if err := json.Unmarshal(t.Payload(), &p); err != nil {
			return err
		}
		svc := notification.NewService(notification.NewRepo(db), rdb)
		return svc.Create(ctx, p.RecipientID, p.ActorID, p.Type, p.RefType, p.RefID)
	}
}
```

补 import `"gorm.io/gorm"`、`"github.com/redis/go-redis/v9"`、`"bbs/internal/notification"`。

- [ ] **Step 2: server 路由接入**

`internal/server/app.go` 中,forum 路由之后追加:

```go
	notifySvc := notification.NewService(notification.NewRepo(deps.DB), deps.RDB)
	notifyHandler := notification.NewHandler(notifySvc)
	messageSvc := message.NewService(message.NewRepo(deps.DB))
	messageHandler := message.NewHandler(messageSvc)
	followSvc := follow.NewService(follow.NewRepo(deps.DB))
	followHandler := follow.NewHandler(followSvc)

	authMe := v1.Group("/users/me", middleware.AuthRequired(cfg.JWTSecret))
	authMe.Get("/notifications", notifyHandler.List)
	authMe.Get("/notifications/unread-count", notifyHandler.UnreadCount)
	authMe.Post("/notifications/read-all", notifyHandler.MarkAllRead)
	authMe.Get("/messages", messageHandler.Conversations)
	authMe.Get("/messages/unread-count", messageHandler.UnreadCount)
	authMe.Post("/messages", messageHandler.Send)
	authMe.Get("/messages/with/:id", messageHandler.Conversation)
	authMe.Get("/messages/:id/read", messageHandler.MarkRead)

	v1.Post("/users/:id/follow", middleware.AuthRequired(cfg.JWTSecret), followHandler.Toggle)
	v1.Get("/users/:id/followers", followHandler.Followers)
	v1.Get("/users/:id/following", followHandler.Following)
```

注意:`/users/me` 已存在(用户资料组),本组追加子路由即可;`/messages/with/:id` 在 `/messages/:id/read` 之前注册,避免参数路由吞掉 `with`。补 import `"bbs/internal/notification"`、`"bbs/internal/message"`、`"bbs/internal/follow"`。

- [ ] **Step 3: 端到端测试**

`internal/server/interaction_api_test.go`:

```go
//go:build integration

package server

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestInteractionE2E(t *testing.T) {
	app := e2eApp(t)
	uidA, tokenA := createRoleUser(t, "user")
	uidB, tokenB := createRoleUser(t, "user")

	// A 关注 B
	req := httptest.NewRequest(http.MethodPost, "/api/v1/users/"+itoa(uidB)+"/follow", nil)
	req.Header.Set("Authorization", "Bearer "+tokenA)
	resp, _ := app.Test(req)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("关注状态 = %d", resp.StatusCode)
	}
	resp.Body.Close()

	// B 给 A 发私信
	req = httptest.NewRequest(http.MethodPost, "/api/v1/users/me/messages", bodyReader(`{"recipient_id":`+itoa(uidA)+`,"content":"你好"}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+tokenB)
	resp, _ = app.Test(req)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("发私信状态 = %d", resp.StatusCode)
	}
	resp.Body.Close()

	// A 未读私信数
	req = httptest.NewRequest(http.MethodGet, "/api/v1/users/me/messages/unread-count", nil)
	req.Header.Set("Authorization", "Bearer "+tokenA)
	resp, _ = app.Test(req)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("未读数状态 = %d", resp.StatusCode)
	}
	resp.Body.Close()

	// A 的通知列表(空或非空均可,接口可用即可)
	req = httptest.NewRequest(http.MethodGet, "/api/v1/users/me/notifications", nil)
	req.Header.Set("Authorization", "Bearer "+tokenA)
	resp, _ = app.Test(req)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("通知列表状态 = %d", resp.StatusCode)
	}
	resp.Body.Close()

	// A 的粉丝列表应含 B?不,是 A 关注了 B → B 的粉丝含 A
	req = httptest.NewRequest(http.MethodGet, "/api/v1/users/"+itoa(uidB)+"/followers", nil)
	resp, _ = app.Test(req)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("粉丝列表状态 = %d", resp.StatusCode)
	}
	resp.Body.Close()
}

func itoa(v int64) string { return fmt.Sprintf("%d", v) }
```

补 import `"fmt"`。

- [ ] **Step 4: 运行确认通过并提交**

Run: `TEST_DATABASE_URL=postgres://bbs:bbs@localhost:5432/bbs?sslmode=disable TEST_REDIS_ADDR=localhost:6379 go test -tags=integration ./internal/notification/ ./internal/message/ ./internal/follow/ ./internal/forum/ ./internal/server/ -v && make vet && make test-unit && make build`

Expected: 全部 PASS。

```bash
git add internal/ cmd/
git commit -m "feat: 互动路由接入与端到端验证"
```

---

## 完成标准

- `make vet`、`make test-unit`、`make test-integration`、`make build` 全部通过
- 覆盖:通知(回复/点赞/@提及,异步)、未读数、标记已读、私信收发与会话、关注/粉丝/关注列表
- worker 可消费通知任务并写库
