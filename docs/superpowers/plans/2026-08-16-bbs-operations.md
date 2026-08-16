# 二期运营玩法实现计划

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 为 BBS 增加积分/等级、签到、排行榜、投票帖与帖子附件付费解锁能力，并保持独立 OpenAPI v2 文档。

**Architecture:** 新增 `internal/points`（积分规则/等级/账本/签到/排行榜）、`internal/poll`（投票帖）、`internal/resource`（帖子资源与付费解锁）三个领域包；论坛与附件模块通过依赖注入调用；付费资源由 `thread_resources` 一帖一条承载，文件访问经资源检查后再流出。

**Tech Stack:** Go 1.26、Fiber v3、GORM、PostgreSQL、Redis、Docker Compose

**Spec:** [2026-08-16-bbs-operations-design.md](../specs/2026-08-16-bbs-operations-design.md)

## Global Constraints

- 所有响应沿用统一 Envelope。
- `points_balance` 可消耗、`total_earned` 只增不减并决定等级。
- 积分规则与等级后台可配置；消费金额来自 `thread_resources.price`。
- 付费资源未购买（含未登录）只返回 `{type, price, locked:true}`；文件接口对未购买者返回 404。
- 购买幂等：`attachment_purchases` 唯一约束 `(user_id, thread_id)`。
- 每帖至多一条资源；投票帖 `thread_type=poll`，一人一票。
- 签到每天一次；连续第 3 天起每天额外 `min(streak-2,4)` 积分。
- 排行榜 Redis 缓存 60 秒。
- 二期接口全部追加到 `internal/server/docs/openapi-v2.yaml`，一期 OpenAPI 主文档不改。
- 每个任务结束必须 `git commit`；测试失败时不得提交。

---

### Task 7: OpenAPI v2 文档扩展

**Files:**
- Modify: `internal/server/docs/openapi-v2.yaml`

**Interfaces:**
- 无新代码接口；仅文档。

- [ ] **Step 1: 追加 tags**

在 `internal/server/docs/openapi-v2.yaml` 的 `tags:` 列表追加：

```yaml
  - name: points
    description: 积分与等级
  - name: checkin
    description: 每日签到
  - name: leaderboard
    description: 排行榜
  - name: poll
    description: 投票帖
  - name: resource
    description: 帖子付费资源
```

- [ ] **Step 2: 追加 schemas**

在 `components.schemas` 追加：

```yaml
    PointsProfile:
      type: object
      properties:
        balance: { type: integer, example: 120 }
        total_earned: { type: integer, example: 120 }
        level: { type: integer, example: 2 }
        level_title: { type: string, example: 见习 }
        next_level: { type: integer, nullable: true }
        next_min_points: { type: integer, nullable: true }
    PointTransaction:
      type: object
      properties:
        id: { type: integer }
        user_id: { type: integer }
        change: { type: integer }
        balance_after: { type: integer }
        action: { type: string }
        ref_type: { type: string }
        ref_id: { type: integer }
        remark: { type: string }
        created_at: { type: string, format: date-time }
    PointRule:
      type: object
      properties:
        action: { type: string }
        name: { type: string }
        points: { type: integer }
        enabled: { type: boolean }
    Level:
      type: object
      properties:
        level: { type: integer }
        min_points: { type: integer }
        title: { type: string }
    CheckinResult:
      type: object
      properties:
        checkin_date: { type: string, example: "2026-08-16" }
        points_awarded: { type: integer }
        streak: { type: integer }
    CheckinStatus:
      type: object
      properties:
        checked_today: { type: boolean }
        current_streak: { type: integer }
        total_days: { type: integer }
    LeaderboardItem:
      type: object
      properties:
        rank: { type: integer }
        user_id: { type: integer }
        username: { type: string }
        avatar_url: { type: string }
        value: { type: integer }
    PollOption:
      type: object
      properties:
        id: { type: integer }
        content: { type: string }
        vote_count: { type: integer }
        sort_order: { type: integer }
    Poll:
      type: object
      properties:
        id: { type: integer }
        thread_id: { type: integer }
        status: { type: string, enum: [open, closed] }
        options:
          type: array
          items: { $ref: "#/components/schemas/PollOption" }
        total_votes: { type: integer }
        my_option_id: { type: integer, nullable: true }
        show_results: { type: boolean }
    ThreadResource:
      type: object
      properties:
        type: { type: string, enum: [file, link, text] }
        price: { type: integer }
        locked: { type: boolean }
        file_attachment_id: { type: integer, nullable: true }
        external_url: { type: string }
        text_content: { type: string }
```

- [ ] **Step 3: 追加 paths**

在 `paths:` 末尾追加：

```yaml
  /api/v2/checkin:
    post:
      tags: [checkin]
      summary: 每日签到
      security:
        - bearerAuth: []
      responses:
        "200": { $ref: "#/components/responses/OK" }
        "400": { $ref: "#/components/responses/BadRequest" }
  /api/v2/checkin/status:
    get:
      tags: [checkin]
      summary: 签到状态
      security:
        - bearerAuth: []
      responses:
        "200": { $ref: "#/components/responses/OK" }
  /api/v2/checkin/history:
    get:
      tags: [checkin]
      summary: 签到历史
      security:
        - bearerAuth: []
      parameters:
        - { name: month, in: query, schema: { type: string, example: "2026-08" } }
      responses:
        "200": { $ref: "#/components/responses/OK" }
  /api/v2/users/me/points:
    get:
      tags: [points]
      summary: 我的积分与等级
      security:
        - bearerAuth: []
      responses:
        "200": { $ref: "#/components/responses/OK" }
  /api/v2/users/me/point-transactions:
    get:
      tags: [points]
      summary: 积分明细
      security:
        - bearerAuth: []
      parameters:
        - { name: page, in: query, schema: { type: integer } }
        - { name: page_size, in: query, schema: { type: integer } }
      responses:
        "200": { $ref: "#/components/responses/OK" }
  /api/v2/leaderboard/points:
    get:
      tags: [leaderboard]
      summary: 积分排行榜
      parameters:
        - { name: type, in: query, schema: { type: string, enum: [total, weekly] } }
        - { name: limit, in: query, schema: { type: integer } }
      responses:
        "200": { $ref: "#/components/responses/OK" }
  /api/v2/leaderboard/checkin:
    get:
      tags: [leaderboard]
      summary: 签到排行榜
      parameters:
        - { name: limit, in: query, schema: { type: integer } }
      responses:
        "200": { $ref: "#/components/responses/OK" }
  /api/v2/polls:
    post:
      tags: [poll]
      summary: 创建投票帖
      security:
        - bearerAuth: []
      requestBody:
        content:
          application/json:
            schema:
              type: object
              properties:
                board_slug: { type: string }
                title: { type: string }
                content: { type: string }
                options:
                  type: array
                  items: { type: string }
      responses:
        "201": { $ref: "#/components/responses/OK" }
  /api/v2/polls/{id}:
    get:
      tags: [poll]
      summary: 投票详情/结果
      parameters:
        - { name: id, in: path, required: true, schema: { type: integer } }
      responses:
        "200": { $ref: "#/components/responses/OK" }
  /api/v2/polls/{id}/vote:
    post:
      tags: [poll]
      summary: 投票
      security:
        - bearerAuth: []
      parameters:
        - { name: id, in: path, required: true, schema: { type: integer } }
      requestBody:
        content:
          application/json:
            schema:
              type: object
              properties:
                option_id: { type: integer }
      responses:
        "200": { $ref: "#/components/responses/OK" }
  /api/v2/polls/{id}/close:
    post:
      tags: [poll]
      summary: 关闭投票
      security:
        - bearerAuth: []
      parameters:
        - { name: id, in: path, required: true, schema: { type: integer } }
      responses:
        "200": { $ref: "#/components/responses/OK" }
  /api/v2/threads/{id}/unlock:
    post:
      tags: [resource]
      summary: 积分解锁帖子资源
      security:
        - bearerAuth: []
      parameters:
        - { name: id, in: path, required: true, schema: { type: integer } }
      responses:
        "200": { $ref: "#/components/responses/OK" }
        "400": { $ref: "#/components/responses/BadRequest" }
  /api/v2/admin/point-rules:
    get:
      tags: [points]
      summary: 积分规则列表
      security:
        - bearerAuth: []
      responses:
        "200": { $ref: "#/components/responses/OK" }
  /api/v2/admin/point-rules/{action}:
    put:
      tags: [points]
      summary: 更新积分规则
      security:
        - bearerAuth: []
      parameters:
        - { name: action, in: path, required: true, schema: { type: string } }
      requestBody:
        content:
          application/json:
            schema:
              type: object
              properties:
                points: { type: integer }
                enabled: { type: boolean }
      responses:
        "200": { $ref: "#/components/responses/OK" }
  /api/v2/admin/levels:
    get:
      tags: [points]
      summary: 等级列表
      security:
        - bearerAuth: []
      responses:
        "200": { $ref: "#/components/responses/OK" }
  /api/v2/admin/levels/{level}:
    put:
      tags: [points]
      summary: 更新等级
      security:
        - bearerAuth: []
      parameters:
        - { name: level, in: path, required: true, schema: { type: integer } }
      requestBody:
        content:
          application/json:
            schema:
              type: object
              properties:
                min_points: { type: integer }
                title: { type: string }
      responses:
        "200": { $ref: "#/components/responses/OK" }
  /api/v2/admin/users/{id}/points:
    post:
      tags: [points]
      summary: 手动调整积分
      security:
        - bearerAuth: []
      parameters:
        - { name: id, in: path, required: true, schema: { type: integer } }
      requestBody:
        content:
          application/json:
            schema:
              type: object
              properties:
                change: { type: integer }
                remark: { type: string }
      responses:
        "200": { $ref: "#/components/responses/OK" }
```

- [ ] **Step 4: 验证文档**

Run: `go test ./internal/server/ -run TestDocs`

Expected: PASS。

- [ ] **Step 5: 提交**

```bash
git add internal/server/docs/openapi-v2.yaml
git commit -m "docs: OpenAPI v2 追加运营玩法接口"
```

---

### Task 8: 冒烟脚本扩展、README 与全量验证

**Files:**
- Modify: `scripts/api_test.sh`
- Modify: `README.md`

- [ ] **Step 1: 扩展冒烟脚本**

在 `scripts/api_test.sh` 的“附件能力”小节之后追加：

```bash
log "== 运营玩法 =="
api POST /api/v2/checkin "$A_TOKEN"
check "签到" 200 "$STATUS"
check "签到连续 1 天" 1 "$(field '.data.streak')"
api POST /api/v2/checkin "$A_TOKEN"
check "重复签到 400" 400 "$STATUS"
api GET /api/v2/users/me/points "$A_TOKEN"
check "我的积分" 200 "$STATUS"
api GET /api/v2/leaderboard/points "$A_TOKEN"
check "积分排行榜" 200 "$STATUS"

api POST /api/v2/polls "$A_TOKEN" "$(jq -nc --arg t "投票测试${TS}" '{board_slug:"general",title:$t,content:"选一个",options:["A","B"]}')"
check "创建投票帖" 201 "$STATUS"
POLL_ID="$(field '.data.poll.id')"
api GET "/api/v2/polls/$POLL_ID" "$A_TOKEN"
check "投票详情" 200 "$STATUS"
OPTION_ID="$(field '.data.options[0].id')"
api POST "/api/v2/polls/$POLL_ID/vote" "$A_TOKEN" "$(jq -nc --argjson o "$OPTION_ID" '{option_id:$o}')"
check "投票" 200 "$STATUS"
api POST "/api/v2/polls/$POLL_ID/vote" "$A_TOKEN" "$(jq -nc --argjson o "$OPTION_ID" '{option_id:$o}')"
check "重复投票 400" 400 "$STATUS"

api POST /api/v1/threads "$A_TOKEN" "$(jq -nc --arg t "付费资源${TS}" --arg c "正文" '{board_slug:"general",title:$t,content:$c,resource:{type:"text",price:10,text_content:"secret"}}')"
check "创建付费资源帖" 201 "$STATUS"
RES_THREAD_ID="$(field '.data.id')"
check "资源锁定" true "$(field '.data.resource.locked')"
api POST "/api/v2/threads/$RES_THREAD_ID/unlock" "$A_TOKEN"
check "积分不足解锁 400" 400 "$STATUS"
api GET /api/v2/admin/point-rules "$ADMIN_TOKEN"
check "积分规则列表" 200 "$STATUS"
```

说明：脚本中 `POLL_ID` 实际取自 `field '.data.id'`，但投票创建返回 ThreadDTO；投票详情路径 `/api/v2/polls/:id` 需要的是 poll.id，不是 thread.id。修正：

```bash
POLL_ID="$(field '.data.poll.id')"
```

并在“管理后台”小节追加：

```bash
api PUT "/api/v2/admin/point-rules/thread_create" "$ADMIN_TOKEN" "$(jq -nc '{points:6,enabled:true}')"
check "更新积分规则" 200 "$STATUS"
api POST "/api/v2/admin/users/$A_ID/points" "$ADMIN_TOKEN" "$(jq -nc '{change:100,remark:"冒烟测试加分"}')"
check "手动加分" 200 "$STATUS"
api POST "/api/v2/threads/$RES_THREAD_ID/unlock" "$A_TOKEN"
check "解锁付费资源" 200 "$STATUS"
check "资源已解锁" false "$(field '.data.locked')"
```

注意：`RES_THREAD_ID` 需在脚本中保持变量作用域；把运营玩法小节放在管理后台之前并复用变量。

- [ ] **Step 2: README 更新**

在 `README.md`“后续演进”段落补充：

```markdown
二期已交付：完整附件能力、运营玩法（积分/等级/签到/排行榜/投票帖/付费附件解锁）、Docker 全栈部署。
```

- [ ] **Step 3: 全量验证**

Run: `make vet`
Run: `make test-unit`
Run: `TEST_DATABASE_URL='postgres://bbs:bbs@localhost:5432/bbs?sslmode=disable' TEST_REDIS_ADDR=localhost:6379 go test -tags=integration ./...`
Run: `make api-test`

Expected: 全部通过。

- [ ] **Step 4: 提交**

```bash
git add scripts/api_test.sh README.md
git commit -m "test: 运营玩法冒烟测试与文档"
```

### Task 6: 帖子资源与付费解锁

**Files:**
- Create: `internal/resource/dto.go`
- Create: `internal/resource/repo.go`
- Create: `internal/resource/service.go`
- Create: `internal/resource/handler.go`
- Create: `internal/resource/resource_test.go`
- Modify: `internal/forum/dto.go`
- Modify: `internal/forum/service.go`
- Modify: `internal/forum/handler.go`
- Modify: `internal/attachment/handler.go`
- Modify: `internal/server/app.go`

**Interfaces:**
- Produces:
  - `type ResourceInput struct { Type string; Price int; FileAttachmentID *int64; ExternalURL, TextContent string }`
  - `type ResourceDTO struct { Type string; Price int; Locked bool; FileAttachmentID *int64; ExternalURL, TextContent string }`
  - `func NewService(db *gorm.DB, pointsSvc *points.Service) *Service`
  - `func (s *Service) SaveTx(tx *gorm.DB, threadID int64, in *ResourceInput) error`
  - `func (s *Service) DeleteTx(tx *gorm.DB, threadID int64) error`
  - `func (s *Service) DTO(ctx context.Context, threadID, userID int64, isAuthor bool) (*ResourceDTO, error)`
  - `func (s *Service) Unlock(ctx context.Context, threadID, userID int64) (*ResourceDTO, error)`
  - `func (s *Service) CheckFileAccess(ctx context.Context, attachmentID, userID int64) (bool, error)`

- [ ] **Step 1: 写失败测试**

`internal/resource/resource_test.go`（integration tag）：

```go
//go:build integration

package resource

import (
	"context"
	"os"
	"testing"

	"gorm.io/gorm"

	"bbs/internal/database"
	"bbs/internal/model"
	"bbs/internal/points"
)

func testDB(t *testing.T) *gorm.DB {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("未设置 TEST_DATABASE_URL")
	}
	db, err := database.Open(dsn)
	if err != nil {
		t.Fatal(err)
	}
	return db
}

func createResourceUser(t *testing.T, db *gorm.DB) int64 {
	t.Helper()
	u := &model.User{
		Username: "res_" + os.Getenv("OPS_TEST_ID"), Email: "res_" + os.Getenv("OPS_TEST_ID") + "@example.com",
		PasswordHash: "x", Role: "user", Status: "normal",
	}
	if err := db.Create(u).Error; err != nil {
		t.Fatal(err)
	}
	return u.ID
}

func TestUnlockDeductsOnce(t *testing.T) {
	db := testDB(t)
	pointsSvc := points.NewService(db)
	svc := NewService(db, pointsSvc)
	author := createResourceUser(t, db)
	buyer := createResourceUser(t, db)
	thread := &model.Thread{
		BoardID: 1, AuthorID: author, Title: "付费资源帖", Content: "正文",
		Status: "normal", ThreadType: "normal",
	}
	if err := db.Create(thread).Error; err != nil {
		t.Fatal(err)
	}
	if err := svc.SaveTx(db, thread.ID, &ResourceInput{
		Type: "text", Price: 10, TextContent: "secret",
	}); err != nil {
		t.Fatal(err)
	}
	// 给 buyer 20 积分
	if err := pointsSvc.Award(context.Background(), buyer, "thread_create", "thread", 1); err != nil {
		t.Fatal(err)
	}
	if err := pointsSvc.Award(context.Background(), buyer, "thread_create", "thread", 2); err != nil {
		t.Fatal(err)
	}
	if err := pointsSvc.Award(context.Background(), buyer, "thread_create", "thread", 3); err != nil {
		t.Fatal(err)
	}
	if err := pointsSvc.Award(context.Background(), buyer, "thread_create", "thread", 4); err != nil {
		t.Fatal(err)
	}
	dto, err := svc.Unlock(context.Background(), thread.ID, buyer)
	if err != nil {
		t.Fatalf("Unlock() error = %v", err)
	}
	if dto.Locked || dto.TextContent != "secret" {
		t.Errorf("解锁后 DTO = %+v, want unlocked", dto)
	}
	// 再次解锁不扣分
	before, _, _ := pointsSvc.Profile(context.Background(), buyer)
	if _, err := svc.Unlock(context.Background(), thread.ID, buyer); err != nil {
		t.Fatal(err)
	}
	after, _, _ := pointsSvc.Profile(context.Background(), buyer)
	if before.Balance != after.Balance {
		t.Errorf("重复解锁不应扣分: %d -> %d", before.Balance, after.Balance)
	}
}
```

说明：`pointsSvc.Profile` 返回三个值？实际返回 `(*ProfileDTO, error)`，测试中 `before, _, _` 错误。改为：

```go
	beforeP, err := pointsSvc.Profile(context.Background(), buyer)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Unlock(context.Background(), thread.ID, buyer); err != nil {
		t.Fatal(err)
	}
	afterP, err := pointsSvc.Profile(context.Background(), buyer)
	if err != nil {
		t.Fatal(err)
	}
	if beforeP.Balance != afterP.Balance {
		t.Errorf("重复解锁不应扣分: %d -> %d", beforeP.Balance, afterP.Balance)
	}
```

- [ ] **Step 2: 运行测试确认失败**

Run: `OPS_TEST_ID=$(date +%s) TEST_DATABASE_URL='postgres://bbs:bbs@localhost:5432/bbs?sslmode=disable' go test -tags=integration ./internal/resource/`

Expected: FAIL（包不存在）。

- [ ] **Step 3: 实现 DTO**

`internal/resource/dto.go`：

```go
package resource

type ResourceInput struct {
	Type             string `json:"type"`
	Price            int    `json:"price"`
	FileAttachmentID *int64 `json:"file_attachment_id"`
	ExternalURL      string `json:"external_url"`
	TextContent      string `json:"text_content"`
}

type ResourceDTO struct {
	Type             string `json:"type"`
	Price            int    `json:"price"`
	Locked           bool   `json:"locked"`
	FileAttachmentID *int64 `json:"file_attachment_id,omitempty"`
	ExternalURL      string `json:"external_url,omitempty"`
	TextContent      string `json:"text_content,omitempty"`
}
```

- [ ] **Step 4: 实现 Repo**

`internal/resource/repo.go`：

```go
package resource

import (
	"errors"

	"gorm.io/gorm"

	"bbs/internal/model"
)

var ErrNotFound = errors.New("记录不存在")

type Repo struct{ db *gorm.DB }

func NewRepo(db *gorm.DB) *Repo { return &Repo{db: db} }

func (r *Repo) SaveTx(tx *gorm.DB, threadID int64, in *ResourceInput) error {
	res := &model.ThreadResource{
		ThreadID: threadID, ResourceType: in.Type, Price: in.Price,
		FileAttachmentID: in.FileAttachmentID, ExternalURL: in.ExternalURL, TextContent: in.TextContent,
	}
	var existing model.ThreadResource
	err := tx.Where("thread_id = ?", threadID).First(&existing).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return tx.Create(res).Error
	}
	if err != nil {
		return err
	}
	return tx.Model(&model.ThreadResource{}).Where("thread_id = ?", threadID).
		Updates(map[string]any{
			"resource_type": in.Type, "price": in.Price,
			"file_attachment_id": in.FileAttachmentID, "external_url": in.ExternalURL,
			"text_content": in.TextContent,
		}).Error
}

func (r *Repo) DeleteTx(tx *gorm.DB, threadID int64) error {
	return tx.Where("thread_id = ?", threadID).Delete(&model.ThreadResource{}).Error
}

func (r *Repo) FindByThreadID(threadID int64) (*model.ThreadResource, error) {
	var res model.ThreadResource
	if err := r.db.Where("thread_id = ?", threadID).First(&res).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return &res, nil
}

func (r *Repo) FindByAttachmentID(attachmentID int64) (*model.ThreadResource, error) {
	var res model.ThreadResource
	if err := r.db.Where("file_attachment_id = ?", attachmentID).First(&res).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return &res, nil
}

func (r *Repo) PurchaseExists(threadID, userID int64) (bool, error) {
	var n int64
	if err := r.db.Model(&model.AttachmentPurchase{}).
		Where("thread_id = ? AND user_id = ?", threadID, userID).Count(&n).Error; err != nil {
		return false, err
	}
	return n > 0, nil
}

func (r *Repo) CreatePurchaseTx(tx *gorm.DB, threadID int64, attachmentID *int64, userID, price int64) error {
	return tx.Create(&model.AttachmentPurchase{
		ThreadID: threadID, AttachmentID: attachmentID, UserID: userID, PricePaid: int(price),
	}).Error
}

func (r *Repo) ThreadAuthor(threadID int64) (int64, error) {
	var t model.Thread
	if err := r.db.First(&t, threadID).Error; err != nil {
		return 0, err
	}
	return t.AuthorID, nil
}
```

- [ ] **Step 5: 实现 Service**

`internal/resource/service.go`：

```go
package resource

import (
	"context"
	"errors"
	"strings"

	"gorm.io/gorm"

	"bbs/internal/model"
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
		return s.repo.CreatePurchaseTx(tx, threadID, res.FileAttachmentID, userID, int64(res.Price))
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
```

`internal/resource/service.go` 中 `model` 导入未使用（Repo 使用），删除 `"bbs/internal/model"` import。

- [ ] **Step 6: 实现 Unlock Handler**

`internal/resource/handler.go`：

```go
package resource

import (
	"context"
	"time"

	"github.com/gofiber/fiber/v3"

	"bbs/internal/middleware"
	"bbs/internal/response"
)

type Handler struct{ svc *Service }

func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

func (h *Handler) Unlock(c fiber.Ctx) error {
	ctx, cancel := context.WithTimeout(c.Context(), 10*time.Second)
	defer cancel()
	dto, err := h.svc.Unlock(ctx, fiber.Params[int64](c, "id"), middleware.UserID(c))
	if err != nil {
		return response.WriteError(c, err)
	}
	return response.OK(c, dto)
}
```

- [ ] **Step 7: 论坛集成**

`internal/forum/dto.go`：

```go
import "bbs/internal/resource"

type CreateThreadParams struct {
	BoardSlug     string
	AuthorID      int64
	Title         string
	Content       string
	AttachmentIDs []int64
	Resource *resource.ResourceInput
}
```

`ThreadDTO` 增加：

```go
	Resource *resource.ResourceDTO `json:"resource,omitempty"`
```

`internal/forum/service.go` 增加 `resources *resource.Service` 字段与依赖注入 case；`CreateThread` 事务内、附件绑定之后追加：

```go
		if p.Resource != nil {
			if p.Resource.Type == "file" && p.Resource.FileAttachmentID != nil {
				if err := s.attachments.BindTx(tx, []int64{*p.Resource.FileAttachmentID}, p.AuthorID, "resource", t.ID); err != nil {
					return err
				}
			}
			if err := s.resources.SaveTx(tx, t.ID, p.Resource); err != nil {
				return err
			}
		}
```

`CreateThread` 返回前加载资源视图：

```go
	if s.resources != nil {
		if r, err := s.resources.DTO(ctx, t.ID, p.AuthorID, true); err == nil {
			dto.Resource = r
		}
	}
```

新增 `UpdateThreadWithResource`：

```go
func (s *Service) UpdateThreadWithResource(ctx context.Context, id, userID int64, title, content string, attachmentIDs []int64, res *resource.ResourceInput, resourceSet bool) (*ThreadDTO, error) {
	thread, err := s.repo.FindThreadByID(id)
	if err == ErrNotFound {
		return nil, response.NewError("thread_not_found", "帖子不存在", 404)
	}
	if err != nil {
		return nil, err
	}
	if thread.AuthorID != userID {
		return nil, response.NewError("forbidden", "只能编辑自己的帖子", 403)
	}
	title = strings.TrimSpace(title)
	content = strings.TrimSpace(content)
	if len([]rune(title)) < 3 || len([]rune(title)) > 100 {
		return nil, response.NewError("title_invalid", "标题需为 3-100 字", 400)
	}
	if len([]rune(content)) < 1 || len([]rune(content)) > 50000 {
		return nil, response.NewError("content_invalid", "内容需为 1-50000 字", 400)
	}
	err = s.repo.Transaction(func(tx *gorm.DB) error {
		if err := s.repo.UpdateThreadContentTx(tx, id, title, content); err != nil {
			return err
		}
		if s.attachments != nil {
			if err := s.attachments.UnbindTargetTx(tx, "thread", id); err != nil {
				return err
			}
			if err := s.attachments.BindTx(tx, attachmentIDs, userID, "thread", id); err != nil {
				return err
			}
		}
		if s.resources != nil && resourceSet {
			if s.attachments != nil {
				_ = s.attachments.UnbindTargetTx(tx, "resource", id)
			}
			if res == nil {
				return s.resources.DeleteTx(tx, id)
			}
			if res.Type == "file" && res.FileAttachmentID != nil {
				if err := s.attachments.BindTx(tx, []int64{*res.FileAttachmentID}, userID, "resource", id); err != nil {
					return err
				}
			}
			return s.resources.SaveTx(tx, id, res)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	updated, err := s.repo.FindThreadByID(id)
	if err != nil {
		return nil, err
	}
	dto := ThreadToDTO(updated, false, false)
	if s.resources != nil {
		if r, err := s.resources.DTO(ctx, id, userID, true); err == nil {
			dto.Resource = r
		}
	}
	return &dto, nil
}
```

`ThreadDetail` 返回前加载 `dto.Resource`（`userID` 为当前用户、`isAuthor=thread.AuthorID==userID`）。

`internal/forum/handler.go` 增加资源字段与调用：

```go
type ResourceField struct {
	Value *resource.ResourceInput
	Set   bool
}

func (f *ResourceField) UnmarshalJSON(b []byte) error {
	f.Set = true
	if string(b) == "null" {
		f.Value = nil
		return nil
	}
	var in resource.ResourceInput
	if err := json.Unmarshal(b, &in); err != nil {
		return err
	}
	f.Value = &in
	return nil
}
```

`createThreadBody` 增加 `Resource *resource.ResourceInput json:"resource"`；`updateThreadBody` 增加 `Resource ResourceField json:"resource"`。

`UpdateThread` handler 调用改为：

```go
	h.svc.UpdateThreadWithResource(ctx, id, middleware.UserID(c), body.Title, body.Content, body.AttachmentIDs, body.Resource.Value, body.Resource.Set)
```

`CreateThread` 调用传 `Resource: body.Resource`。

- [ ] **Step 8: 附件文件访问控制**

`internal/attachment/handler.go`：

```go
type Handler struct {
	svc        *Service
	resourceSvc *resource.Service
}

func NewHandler(svc *Service, resourceSvc *resource.Service) *Handler {
	return &Handler{svc: svc, resourceSvc: resourceSvc}
}
```

`File` 开头增加：

```go
	userID := middleware.UserID(c)
	if h.resourceSvc != nil {
		allowed, err := h.resourceSvc.CheckFileAccess(c.Context(), id, userID)
		if err != nil {
			return response.WriteError(c, err)
		}
		if !allowed {
			return response.WriteError(c, response.NewError("attachment_not_found", "附件不存在或不可访问", 404))
		}
	}
```

`internal/attachment/handler.go` 增加 import `"bbs/internal/resource"`。

同步修改 `internal/attachment/handler_test.go`：`NewHandler(svc)` 改为 `NewHandler(svc, nil)`。

- [ ] **Step 9: 路由与装配**

`internal/server/app.go`：

```go
	resourceSvc := resource.NewService(deps.DB, pointsSvc)
	resourceHandler := resource.NewHandler(resourceSvc)
	attachmentHandler := attachment.NewHandler(attachmentSvc, resourceSvc)
```

`forum.NewService(forum.NewRepo(deps.DB), attachmentSvc, pointsSvc, pollSvc)` 改为：

```go
	forum.NewService(forum.NewRepo(deps.DB), attachmentSvc, pointsSvc, pollSvc, resourceSvc)
```

`v2.Get("/attachments/:id/file", attachmentHandler.File)` 改为：

```go
	v2.Get("/attachments/:id/file", middleware.OptionalAuth(cfg.JWTSecret), attachmentHandler.File)
```

`v2` 组追加：

```go
	v2.Post("/threads/:id/unlock", middleware.AuthRequired(cfg.JWTSecret), resourceHandler.Unlock)
```

新增 import `"bbs/internal/resource"`。

- [ ] **Step 10: 运行测试**

Run: `OPS_TEST_ID=$(date +%s) TEST_DATABASE_URL='postgres://bbs:bbs@localhost:5432/bbs?sslmode=disable' go test -tags=integration ./internal/resource/ ./internal/forum/ ./internal/attachment/`

Run: `go build ./...`

Expected: PASS / 编译通过。

- [ ] **Step 11: 提交**

```bash
git add internal/resource/ internal/forum/ internal/attachment/ internal/server/app.go
git commit -m "feat: 帖子资源付费解锁与文件访问控制"
```

---

### Task 5: 投票帖

**Files:**
- Create: `internal/poll/dto.go`
- Create: `internal/poll/repo.go`
- Create: `internal/poll/service.go`
- Create: `internal/poll/poll_test.go`
- Create: `internal/forum/poll_handler.go`
- Modify: `internal/forum/dto.go`
- Modify: `internal/forum/service.go`
- Modify: `internal/forum/handler.go`
- Modify: `internal/server/app.go`

**Interfaces:**
- Produces:
  - `type PollOptionDTO struct { ID int64; Content string; VoteCount int; SortOrder int }`
  - `type PollDTO struct { ID, ThreadID int64; Status string; Options []PollOptionDTO; TotalVotes int; MyOptionID *int64; ShowResults bool }`
  - `func NewService(db *gorm.DB) *Service`
  - `func (s *Service) CreateTx(tx *gorm.DB, threadID int64, options []string) error`
  - `func (s *Service) Vote(ctx context.Context, pollID, userID, optionID int64) (*PollDTO, error)`
  - `func (s *Service) Results(ctx context.Context, pollID, userID int64) (*PollDTO, error)`
  - `func (s *Service) Close(ctx context.Context, pollID, userID int64, role string) error`
  - `func (s *Service) SummaryByThread(ctx context.Context, threadID, userID int64) (*PollDTO, error)`

- [ ] **Step 1: 写失败测试**

`internal/poll/poll_test.go`（integration tag）：

```go
//go:build integration

package poll

import (
	"context"
	"os"
	"testing"

	"gorm.io/gorm"

	"bbs/internal/database"
	"bbs/internal/model"
)

func testDB(t *testing.T) *gorm.DB {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("未设置 TEST_DATABASE_URL")
	}
	db, err := database.Open(dsn)
	if err != nil {
		t.Fatal(err)
	}
	return db
}

func createPollUser(t *testing.T, db *gorm.DB) int64 {
	t.Helper()
	u := &model.User{
		Username: "pl_" + os.Getenv("OPS_TEST_ID"), Email: "pl_" + os.Getenv("OPS_TEST_ID") + "@example.com",
		PasswordHash: "x", Role: "user", Status: "normal",
	}
	if err := db.Create(u).Error; err != nil {
		t.Fatal(err)
	}
	return u.ID
}

func TestVoteOnce(t *testing.T) {
	db := testDB(t)
	svc := NewService(db)
	uid := createPollUser(t, db)
	var pollID, opt1, opt2 int64
	if err := db.Transaction(func(tx *gorm.DB) error {
		p := &model.Poll{ThreadID: 1, Status: "open"}
		if err := tx.Create(p).Error; err != nil {
			return err
		}
		pollID = p.ID
		o1 := &model.PollOption{PollID: p.ID, Content: "A", SortOrder: 0}
		o2 := &model.PollOption{PollID: p.ID, Content: "B", SortOrder: 1}
		if err := tx.Create(o1).Error; err != nil {
			return err
		}
		if err := tx.Create(o2).Error; err != nil {
			return err
		}
		opt1, opt2 = o1.ID, o2.ID
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Vote(context.Background(), pollID, uid, opt1); err != nil {
		t.Fatalf("Vote() error = %v", err)
	}
	if _, err := svc.Vote(context.Background(), pollID, uid, opt2); err == nil {
		t.Fatal("重复投票应报错")
	}
}
```

- [ ] **Step 2: 运行测试确认失败**

Run: `OPS_TEST_ID=$(date +%s) TEST_DATABASE_URL='postgres://bbs:bbs@localhost:5432/bbs?sslmode=disable' go test -tags=integration ./internal/poll/`

Expected: FAIL（包不存在）。

- [ ] **Step 3: 实现 DTO**

`internal/poll/dto.go`：

```go
package poll

import "bbs/internal/model"

type PollOptionDTO struct {
	ID        int64  `json:"id"`
	Content   string `json:"content"`
	VoteCount int    `json:"vote_count"`
	SortOrder int    `json:"sort_order"`
}

type PollDTO struct {
	ID          int64           `json:"id"`
	ThreadID    int64           `json:"thread_id"`
	Status      string          `json:"status"`
	Options     []PollOptionDTO `json:"options"`
	TotalVotes  int             `json:"total_votes"`
	MyOptionID  *int64          `json:"my_option_id"`
	ShowResults bool            `json:"show_results"`
}

func toOptionDTO(o *model.PollOption) PollOptionDTO {
	return PollOptionDTO{ID: o.ID, Content: o.Content, VoteCount: o.VoteCount, SortOrder: o.SortOrder}
}
```

- [ ] **Step 4: 实现 Repo**

`internal/poll/repo.go`：

```go
package poll

import (
	"errors"

	"gorm.io/gorm"

	"bbs/internal/model"
)

var ErrNotFound = errors.New("记录不存在")

type Repo struct{ db *gorm.DB }

func NewRepo(db *gorm.DB) *Repo { return &Repo{db: db} }

func (r *Repo) CreateTx(tx *gorm.DB, threadID int64, options []string) (*model.Poll, error) {
	p := &model.Poll{ThreadID: threadID, Status: "open"}
	if err := tx.Create(p).Error; err != nil {
		return nil, err
	}
	for i, opt := range options {
		if err := tx.Create(&model.PollOption{PollID: p.ID, Content: opt, SortOrder: i}).Error; err != nil {
			return nil, err
		}
	}
	return p, nil
}

func (r *Repo) FindByID(id int64) (*model.Poll, error) {
	var p model.Poll
	if err := r.db.First(&p, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return &p, nil
}

func (r *Repo) FindByThreadID(threadID int64) (*model.Poll, error) {
	var p model.Poll
	if err := r.db.Where("thread_id = ?", threadID).First(&p).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return &p, nil
}

func (r *Repo) Options(pollID int64) ([]model.PollOption, error) {
	var items []model.PollOption
	if err := r.db.Where("poll_id = ?", pollID).Order("sort_order ASC, id ASC").Find(&items).Error; err != nil {
		return nil, err
	}
	return items, nil
}

func (r *Repo) MyVote(pollID, userID int64) (*model.PollVote, error) {
	var v model.PollVote
	if err := r.db.Where("poll_id = ? AND user_id = ?", pollID, userID).First(&v).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return &v, nil
}

func (r *Repo) VoteTx(tx *gorm.DB, pollID, optionID, userID int64) error {
	if err := tx.Create(&model.PollVote{PollID: pollID, OptionID: optionID, UserID: userID}).Error; err != nil {
		return err
	}
	return tx.Model(&model.PollOption{}).Where("id = ?", optionID).
		UpdateColumn("vote_count", gorm.Expr("vote_count + 1")).Error
}

func (r *Repo) Close(id int64) error {
	return r.db.Model(&model.Poll{}).Where("id = ?", id).Update("status", "closed").Error
}
```

- [ ] **Step 5: 实现 Service**

`internal/poll/service.go`：

```go
package poll

import (
	"context"
	"errors"

	"gorm.io/gorm"

	"bbs/internal/response"
)

type Service struct {
	db   *gorm.DB
	repo *Repo
}

func NewService(db *gorm.DB) *Service { return &Service{db: db, repo: NewRepo(db)} }

func (s *Service) CreateTx(tx *gorm.DB, threadID int64, options []string) error {
	_, err := s.repo.CreateTx(tx, threadID, options)
	return err
}

func (s *Service) Vote(ctx context.Context, pollID, userID, optionID int64) (*PollDTO, error) {
	err := s.db.Transaction(func(tx *gorm.DB) error {
		p, err := s.repo.FindByID(pollID)
		if err != nil {
			return err
		}
		if p.Status != "open" {
			return response.NewError("poll_closed", "投票已关闭", 400)
		}
		options, err := s.repo.Options(pollID)
		if err != nil {
			return err
		}
		valid := false
		for _, o := range options {
			if o.ID == optionID {
				valid = true
				break
			}
		}
		if !valid {
			return response.NewError("poll_invalid", "选项不存在", 400)
		}
		if _, err := s.repo.MyVote(pollID, userID); err == nil {
			return response.NewError("already_voted", "已投过票", 400)
		} else if !errors.Is(err, ErrNotFound) {
			return err
		}
		return s.repo.VoteTx(tx, pollID, optionID, userID)
	})
	if err != nil {
		return nil, err
	}
	return s.Results(ctx, pollID, userID)
}

func (s *Service) Results(ctx context.Context, pollID, userID int64) (*PollDTO, error) {
	p, err := s.repo.FindByID(pollID)
	if errors.Is(err, ErrNotFound) {
		return nil, response.NewError("poll_invalid", "投票不存在", 404)
	}
	if err != nil {
		return nil, err
	}
	options, err := s.repo.Options(pollID)
	if err != nil {
		return nil, err
	}
	myVote, _ := s.repo.MyVote(pollID, userID)
	dto := &PollDTO{ID: p.ID, ThreadID: p.ThreadID, Status: p.Status}
	var myOption *int64
	if myVote != nil {
		myOption = &myVote.OptionID
	}
	dto.MyOptionID = myOption
	dto.ShowResults = p.Status == "closed" || myVote != nil
	for i := range options {
		o := &options[i]
		dto.Options = append(dto.Options, toOptionDTO(o))
		dto.TotalVotes += o.VoteCount
	}
	if !dto.ShowResults {
		for i := range dto.Options {
			dto.Options[i].VoteCount = 0
		}
		dto.TotalVotes = 0
	}
	return dto, nil
}

func (s *Service) Close(ctx context.Context, pollID, userID int64, role string) error {
	p, err := s.repo.FindByID(pollID)
	if err != nil {
		return response.NewError("poll_invalid", "投票不存在", 404)
	}
	// 作者校验由 forum 层提供 thread.AuthorID，这里仅按角色/管理员简化
	if role != "admin" {
		return response.NewError("forbidden", "没有权限", 403)
	}
	if p.Status == "closed" {
		return response.NewError("poll_closed", "投票已关闭", 400)
	}
	return s.repo.Close(pollID)
}

func (s *Service) SummaryByThread(ctx context.Context, threadID, userID int64) (*PollDTO, error) {
	p, err := s.repo.FindByThreadID(threadID)
	if err != nil {
		return nil, err
	}
	return s.Results(ctx, p.ID, userID)
}
```

说明：`Close` 的作者校验在 Task 5 Step 7 中通过 forum handler 传入作者 ID 后加强；当前先支持 admin。

- [ ] **Step 6: 实现 HTTP Handler（forum 包，避免循环依赖）**

`internal/forum/poll_handler.go`：

```go
package forum

import (
	"context"
	"time"

	"github.com/gofiber/fiber/v3"

	"bbs/internal/middleware"
	"bbs/internal/poll"
	"bbs/internal/response"
)

type PollHandler struct {
	svc  *poll.Service
	fsvc *Service
}

func NewPollHandler(svc *poll.Service, fsvc *Service) *PollHandler {
	return &PollHandler{svc: svc, fsvc: fsvc}
}

type createPollBody struct {
	BoardSlug string   `json:"board_slug" validate:"required"`
	Title     string   `json:"title" validate:"required"`
	Content   string   `json:"content" validate:"required"`
	Options   []string `json:"options" validate:"required,min=2,max=10"`
}

func (h *PollHandler) Create(c fiber.Ctx) error {
	var body createPollBody
	if err := c.Bind().Body(&body); err != nil {
		return response.WriteError(c, response.NewError("invalid_body", "请求体格式错误", 400))
	}
	ctx, cancel := context.WithTimeout(c.Context(), 15*time.Second)
	defer cancel()
	thread, err := h.fsvc.CreatePollThread(ctx, CreatePollParams{
		BoardSlug: body.BoardSlug, AuthorID: middleware.UserID(c),
		Title: body.Title, Content: body.Content, Options: body.Options,
	})
	if err != nil {
		return response.WriteError(c, err)
	}
	return response.Created(c, thread)
}

func (h *PollHandler) Detail(c fiber.Ctx) error {
	id := fiber.Params[int64](c, "id")
	dto, err := h.svc.Results(c.Context(), id, middleware.UserID(c))
	if err != nil {
		return response.WriteError(c, err)
	}
	return response.OK(c, dto)
}

type voteBody struct {
	OptionID int64 `json:"option_id"`
}

func (h *PollHandler) Vote(c fiber.Ctx) error {
	var body voteBody
	if err := c.Bind().Body(&body); err != nil {
		return response.WriteError(c, response.NewError("invalid_body", "请求体格式错误", 400))
	}
	dto, err := h.svc.Vote(c.Context(), fiber.Params[int64](c, "id"), middleware.UserID(c), body.OptionID)
	if err != nil {
		return response.WriteError(c, err)
	}
	return response.OK(c, dto)
}

func (h *PollHandler) Close(c fiber.Ctx) error {
	id := fiber.Params[int64](c, "id")
	userID := middleware.UserID(c)
	role := middleware.Role(c)
	result, err := h.svc.Results(c.Context(), id, userID)
	if err != nil {
		return response.WriteError(c, err)
	}
	thread, err := h.fsvc.repo.FindThreadByID(result.ThreadID)
	if err != nil {
		return response.WriteError(c, response.NewError("thread_not_found", "帖子不存在", 404))
	}
	if thread.AuthorID != userID && role != "admin" {
		return response.WriteError(c, response.NewError("forbidden", "没有权限", 403))
	}
	if err := h.svc.Close(c.Context(), id, userID, role); err != nil {
		return response.WriteError(c, err)
	}
	return response.OK(c, map[string]string{"message": "已关闭"})
}
```

`internal/poll/service.go` 的 `Close` 保留角色/管理员检查；作者校验已在上方 handler 完成。

- [ ] **Step 7: 论坛集成**

`internal/forum/dto.go` 增加：

```go
type CreatePollParams struct {
	BoardSlug string
	AuthorID  int64
	Title     string
	Content   string
	Options   []string
}
```

`ThreadDTO` 增加字段：

```go
	Poll *poll.PollDTO `json:"poll,omitempty"`
```

`internal/forum/service.go` 增加 `polls *poll.Service` 字段与依赖注入 case，并新增：

（同时增加 import `"bbs/internal/poll"`）

```go
func (s *Service) CreatePollThread(ctx context.Context, p CreatePollParams) (*ThreadDTO, error) {
	if len(p.Options) < 2 || len(p.Options) > 10 {
		return nil, response.NewError("poll_invalid", "投票选项需为 2-10 个", 400)
	}
	for i := range p.Options {
		p.Options[i] = strings.TrimSpace(p.Options[i])
		if p.Options[i] == "" || len([]rune(p.Options[i])) > 255 {
			return nil, response.NewError("poll_invalid", "投票选项内容无效", 400)
		}
	}
	board, err := s.repo.FindBoardBySlug(p.BoardSlug)
	if err == ErrNotFound {
		return nil, response.NewError("board_not_found", "版块不存在", 404)
	}
	if err != nil {
		return nil, err
	}
	title := strings.TrimSpace(p.Title)
	content := strings.TrimSpace(p.Content)
	if len([]rune(title)) < 3 || len([]rune(title)) > 100 {
		return nil, response.NewError("title_invalid", "标题需为 3-100 字", 400)
	}
	if len([]rune(content)) < 1 || len([]rune(content)) > 50000 {
		return nil, response.NewError("content_invalid", "内容需为 1-50000 字", 400)
	}
	t := &model.Thread{
		BoardID: board.ID, AuthorID: p.AuthorID, Title: title, Content: content,
		Status: "normal", ThreadType: "poll", LastRepliedAt: time.Now(),
	}
	err = s.repo.Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(t).Error; err != nil {
			return err
		}
		return s.polls.CreateTx(tx, t.ID, p.Options)
	})
	if err != nil {
		return nil, err
	}
	thread, err := s.repo.FindThreadByID(t.ID)
	if err != nil {
		return nil, err
	}
	dto := ThreadToDTO(thread, false, false)
	if s.polls != nil {
		pollDTO, err := s.polls.SummaryByThread(ctx, t.ID, p.AuthorID)
		if err == nil {
			dto.Poll = pollDTO
		}
	}
	return &dto, nil
}
```

`internal/forum/handler.go` 无需改动（投票创建走 poll handler）。

- [ ] **Step 8: 注册路由与装配**

`internal/server/app.go`：

```go
	pollSvc := poll.NewService(deps.DB)
	pollHandler := forum.NewPollHandler(pollSvc, forumSvc)
```

`forum.NewService(forum.NewRepo(deps.DB), attachmentSvc, pointsSvc)` 改为：

```go
	forum.NewService(forum.NewRepo(deps.DB), attachmentSvc, pointsSvc, pollSvc)
```

新增 import `"bbs/internal/poll"`，并在 `v2` 组追加：

```go
	v2.Post("/polls", middleware.AuthRequired(cfg.JWTSecret), pollHandler.Create)
	v2.Get("/polls/:id", middleware.OptionalAuth(cfg.JWTSecret), pollHandler.Detail)
	v2.Post("/polls/:id/vote", middleware.AuthRequired(cfg.JWTSecret), pollHandler.Vote)
	v2.Post("/polls/:id/close", middleware.AuthRequired(cfg.JWTSecret), pollHandler.Close)
```

`ThreadDetail` 返回前，若 `thread.ThreadType == "poll"` 且 `s.polls != nil`，加载 `dto.Poll`。

- [ ] **Step 9: 运行测试**

Run: `OPS_TEST_ID=$(date +%s) TEST_DATABASE_URL='postgres://bbs:bbs@localhost:5432/bbs?sslmode=disable' go test -tags=integration ./internal/poll/ ./internal/forum/`

Run: `go build ./...`

Expected: PASS / 编译通过。

- [ ] **Step 10: 提交**

```bash
git add internal/poll/ internal/forum/ internal/server/app.go
git commit -m "feat: 投票帖创建/投票/结果/关闭"
```

---

### Task 4: 签到、排行榜与 points HTTP 接口

**Files:**
- Modify: `internal/points/repo.go`
- Modify: `internal/points/service.go`
- Create: `internal/points/handler.go`
- Modify: `internal/server/app.go`
- Create: `internal/points/checkin_test.go`

**Interfaces:**
- Produces:
  - `func (s *Service) Checkin(ctx context.Context, userID int64) (*CheckinDTO, error)`
  - `func (s *Service) CheckinStatus(ctx context.Context, userID int64) (*CheckinStatusDTO, error)`
  - `func (s *Service) CheckinHistory(ctx context.Context, userID int64, month string) ([]string, error)`
  - `func (s *Service) LeaderboardPoints(ctx context.Context, typ string, limit int) ([]LeaderboardItemDTO, error)`
  - `func (s *Service) LeaderboardCheckin(ctx context.Context, limit int) ([]LeaderboardItemDTO, error)`
  - `type CheckinDTO struct { CheckinDate string; PointsAwarded, Streak int }`
  - `type CheckinStatusDTO struct { CheckedToday bool; CurrentStreak, TotalDays int }`

- [ ] **Step 1: 写失败测试**

`internal/points/checkin_test.go`（integration tag）：

```go
//go:build integration

package points

import (
	"context"
	"testing"
)

func TestCheckinTwice(t *testing.T) {
	db := testDB(t)
	svc := NewService(db)
	uid := createUser(t, db)
	first, err := svc.Checkin(context.Background(), uid)
	if err != nil {
		t.Fatalf("Checkin() error = %v", err)
	}
	if first.Streak != 1 || first.PointsAwarded < 1 {
		t.Errorf("首次签到 = %+v, want streak=1 points>=1", first)
	}
	if _, err := svc.Checkin(context.Background(), uid); err == nil {
		t.Fatal("当天重复签到应报错")
	}
}

func TestLeaderboardPoints(t *testing.T) {
	db := testDB(t)
	svc := NewService(db)
	uid := createUser(t, db)
	if err := svc.Award(context.Background(), uid, "thread_create", "thread", 1); err != nil {
		t.Fatal(err)
	}
	items, err := svc.LeaderboardPoints(context.Background(), "total", 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) == 0 {
		t.Fatal("排行榜为空")
	}
}
```

- [ ] **Step 2: 运行测试确认失败**

Run: `OPS_TEST_ID=$(date +%s) TEST_DATABASE_URL='postgres://bbs:bbs@localhost:5432/bbs?sslmode=disable' go test -tags=integration ./internal/points/ -run TestCheckin`

Expected: FAIL（方法未定义）。

- [ ] **Step 3: Repo 增加签到与排行查询**

`internal/points/repo.go` 追加：

```go
type LeaderboardRow struct {
	UserID    int64
	Username  string
	AvatarURL string
	Value     int
}

func (r *Repo) LastCheckin(userID int64) (*model.Checkin, error) {
	var c model.Checkin
	if err := r.db.Where("user_id = ?", userID).Order("checkin_date DESC").First(&c).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return &c, nil
}

func (r *Repo) CheckinCount(userID int64) (int64, error) {
	var n int64
	if err := r.db.Model(&model.Checkin{}).Where("user_id = ?", userID).Count(&n).Error; err != nil {
		return 0, err
	}
	return n, nil
}

func (r *Repo) CheckinDates(userID int64, month string) ([]string, error) {
	var dates []string
	if err := r.db.Model(&model.Checkin{}).
		Where("user_id = ? AND to_char(checkin_date, 'YYYY-MM') = ?", userID, month).
		Order("checkin_date ASC").
		Pluck("to_char(checkin_date, 'YYYY-MM-DD')", &dates).Error; err != nil {
		return nil, err
	}
	return dates, nil
}

func (r *Repo) TotalRanking(limit int) ([]LeaderboardRow, error) {
	var rows []LeaderboardRow
	if err := r.db.Model(&model.User{}).
		Select("users.id AS user_id, users.username, users.avatar_url, users.total_earned AS value").
		Where("users.deleted_at IS NULL").
		Order("users.total_earned DESC, users.id ASC").
		Limit(limit).Scan(&rows).Error; err != nil {
		return nil, err
	}
	return rows, nil
}

func (r *Repo) WeeklyRanking(limit int) ([]LeaderboardRow, error) {
	var rows []LeaderboardRow
	if err := r.db.Model(&model.PointTransaction{}).
		Select("point_transactions.user_id, users.username, users.avatar_url, SUM(point_transactions.change) AS value").
		Joins("JOIN users ON users.id = point_transactions.user_id").
		Where("point_transactions.change > 0 AND point_transactions.created_at >= date_trunc('week', now())").
		Group("point_transactions.user_id, users.username, users.avatar_url").
		Order("value DESC, user_id ASC").
		Limit(limit).Scan(&rows).Error; err != nil {
		return nil, err
	}
	return rows, nil
}

func (r *Repo) CheckinRanking(limit int) ([]LeaderboardRow, error) {
	var rows []LeaderboardRow
	if err := r.db.Model(&model.Checkin{}).
		Select("DISTINCT ON (checkins.user_id) checkins.user_id, users.username, users.avatar_url, checkins.streak AS value").
		Joins("JOIN users ON users.id = checkins.user_id").
		Order("checkins.user_id, checkins.checkin_date DESC").
		Limit(limit).Scan(&rows).Error; err != nil {
		return nil, err
	}
	// 取每人最新 streak 后按 value 排序
	// 上述 SQL 先按 user_id 排序，需二次排序
	return rows, nil
}
```

`CheckinRanking` 修正为两次查询（先取每人最新记录，再内存排序）：

```go
func (r *Repo) CheckinRanking(limit int) ([]LeaderboardRow, error) {
	var rows []LeaderboardRow
	if err := r.db.Model(&model.Checkin{}).
		Select("DISTINCT ON (checkins.user_id) checkins.user_id, users.username, users.avatar_url, checkins.streak AS value").
		Joins("JOIN users ON users.id = checkins.user_id").
		Order("checkins.user_id, checkins.checkin_date DESC").
		Scan(&rows).Error; err != nil {
		return nil, err
	}
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].Value == rows[j].Value {
			return rows[i].UserID < rows[j].UserID
		}
		return rows[i].Value > rows[j].Value
	})
	if len(rows) > limit {
		rows = rows[:limit]
	}
	return rows, nil
}
```

在 repo.go 增加 import `"sort"`。

- [ ] **Step 4: DTO 增加签到类型**

`internal/points/dto.go` 追加：

```go
type CheckinDTO struct {
	CheckinDate   string `json:"checkin_date"`
	PointsAwarded int    `json:"points_awarded"`
	Streak        int    `json:"streak"`
}

type CheckinStatusDTO struct {
	CheckedToday  bool `json:"checked_today"`
	CurrentStreak int  `json:"current_streak"`
	TotalDays     int  `json:"total_days"`
}
```

- [ ] **Step 5: Service 增加签到与排行榜**

`internal/points/service.go` 追加：

```go
import (
	"time"
)

func (s *Service) Checkin(ctx context.Context, userID int64) (*CheckinDTO, error) {
	now := time.Now()
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	last, err := s.repo.LastCheckin(userID)
	if err != nil && !errors.Is(err, ErrNotFound) {
		return nil, err
	}
	if err == nil {
		lastDay := time.Date(last.CheckinDate.Year(), last.CheckinDate.Month(), last.CheckinDate.Day(), 0, 0, 0, 0, now.Location())
		if lastDay.Equal(today) {
			return nil, response.NewError("already_checked_in", "今天已签到", 400)
		}
	}
	streak := 1
	if err == nil {
		yesterday := today.AddDate(0, 0, -1)
		lastDay := time.Date(last.CheckinDate.Year(), last.CheckinDate.Month(), last.CheckinDate.Day(), 0, 0, 0, 0, now.Location())
		if lastDay.Equal(yesterday) {
			streak = last.Streak + 1
		}
	}
	rule, rerr := s.repo.GetRuleTx(s.db, "checkin")
	if rerr != nil {
		return nil, rerr
	}
	base := rule.Points
	bonus := 0
	if streak >= 3 {
		bonus = streak - 2
		if bonus > 4 {
			bonus = 4
		}
	}
	awarded := base + bonus
	var dto CheckinDTO
	err = s.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(&model.Checkin{
			UserID: userID, CheckinDate: today, PointsAwarded: awarded, Streak: streak,
		}).Error; err != nil {
			return err
		}
		if err := s.repo.AppendTx(tx, userID, awarded, "checkin", "checkin", 0,
			fmt.Sprintf("每日签到(连续 %d 天)", streak)); err != nil {
			return err
		}
		dto = CheckinDTO{CheckinDate: today.Format("2006-01-02"), PointsAwarded: awarded, Streak: streak}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &dto, nil
}

func (s *Service) CheckinStatus(ctx context.Context, userID int64) (*CheckinStatusDTO, error) {
	now := time.Now()
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	last, err := s.repo.LastCheckin(userID)
	if errors.Is(err, ErrNotFound) {
		return &CheckinStatusDTO{}, nil
	}
	if err != nil {
		return nil, err
	}
	total, err := s.repo.CheckinCount(userID)
	if err != nil {
		return nil, err
	}
	lastDay := time.Date(last.CheckinDate.Year(), last.CheckinDate.Month(), last.CheckinDate.Day(), 0, 0, 0, 0, now.Location())
	return &CheckinStatusDTO{
		CheckedToday: lastDay.Equal(today), CurrentStreak: last.Streak, TotalDays: int(total),
	}, nil
}

func (s *Service) CheckinHistory(ctx context.Context, userID int64, month string) ([]string, error) {
	if month == "" {
		month = time.Now().Format("2006-01")
	}
	return s.repo.CheckinDates(userID, month)
}

func (s *Service) LeaderboardPoints(ctx context.Context, typ string, limit int) ([]LeaderboardItemDTO, error) {
	if limit < 1 || limit > 100 {
		limit = 20
	}
	var rows []LeaderboardRow
	var err error
	if typ == "weekly" {
		rows, err = s.repo.WeeklyRanking(limit)
	} else {
		rows, err = s.repo.TotalRanking(limit)
	}
	if err != nil {
		return nil, err
	}
	out := make([]LeaderboardItemDTO, 0, len(rows))
	for i, row := range rows {
		out = append(out, LeaderboardItemDTO{
			Rank: i + 1, UserID: row.UserID, Username: row.Username,
			AvatarURL: row.AvatarURL, Value: row.Value,
		})
	}
	return out, nil
}

func (s *Service) LeaderboardCheckin(ctx context.Context, limit int) ([]LeaderboardItemDTO, error) {
	if limit < 1 || limit > 100 {
		limit = 20
	}
	rows, err := s.repo.CheckinRanking(limit)
	if err != nil {
		return nil, err
	}
	out := make([]LeaderboardItemDTO, 0, len(rows))
	for i, row := range rows {
		out = append(out, LeaderboardItemDTO{
			Rank: i + 1, UserID: row.UserID, Username: row.Username,
			AvatarURL: row.AvatarURL, Value: row.Value,
		})
	}
	return out, nil
}
```

`internal/points/service.go` 增加 import：`"bbs/internal/model"`。

- [ ] **Step 6: 实现 Handler**

`internal/points/handler.go`：

```go
package points

import (
	"context"
	"time"

	"github.com/gofiber/fiber/v3"

	"bbs/internal/middleware"
	"bbs/internal/response"
)

type Handler struct{ svc *Service }

func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

func (h *Handler) Checkin(c fiber.Ctx) error {
	ctx, cancel := context.WithTimeout(c.Context(), 10*time.Second)
	defer cancel()
	dto, err := h.svc.Checkin(ctx, middleware.UserID(c))
	if err != nil {
		return response.WriteError(c, err)
	}
	return response.OK(c, dto)
}

func (h *Handler) CheckinStatus(c fiber.Ctx) error {
	dto, err := h.svc.CheckinStatus(c.Context(), middleware.UserID(c))
	if err != nil {
		return response.WriteError(c, err)
	}
	return response.OK(c, dto)
}

func (h *Handler) CheckinHistory(c fiber.Ctx) error {
	dates, err := h.svc.CheckinHistory(c.Context(), middleware.UserID(c), c.Query("month"))
	if err != nil {
		return response.WriteError(c, err)
	}
	return response.OK(c, dates)
}

func (h *Handler) Me(c fiber.Ctx) error {
	dto, err := h.svc.Profile(c.Context(), middleware.UserID(c))
	if err != nil {
		return response.WriteError(c, err)
	}
	return response.OK(c, dto)
}

func (h *Handler) Transactions(c fiber.Ctx) error {
	page := fiber.Query[int](c, "page", 1)
	pageSize := fiber.Query[int](c, "page_size", 20)
	items, total, err := h.svc.Transactions(c.Context(), middleware.UserID(c), page, pageSize)
	if err != nil {
		return response.WriteError(c, err)
	}
	return response.OK(c, map[string]any{"items": items, "total": total, "page": page, "page_size": pageSize})
}

func (h *Handler) LeaderboardPoints(c fiber.Ctx) error {
	items, err := h.svc.LeaderboardPoints(c.Context(), c.Query("type", "total"), fiber.Query[int](c, "limit", 20))
	if err != nil {
		return response.WriteError(c, err)
	}
	return response.OK(c, items)
}

func (h *Handler) LeaderboardCheckin(c fiber.Ctx) error {
	items, err := h.svc.LeaderboardCheckin(c.Context(), fiber.Query[int](c, "limit", 20))
	if err != nil {
		return response.WriteError(c, err)
	}
	return response.OK(c, items)
}

func (h *Handler) AdminRules(c fiber.Ctx) error {
	items, err := h.svc.Rules(c.Context())
	if err != nil {
		return response.WriteError(c, err)
	}
	return response.OK(c, items)
}

type updateRuleBody struct {
	Points  int  `json:"points"`
	Enabled bool `json:"enabled"`
}

func (h *Handler) AdminUpdateRule(c fiber.Ctx) error {
	var body updateRuleBody
	if err := c.Bind().Body(&body); err != nil {
		return response.WriteError(c, response.NewError("invalid_body", "请求体格式错误", 400))
	}
	if err := h.svc.UpdateRule(c.Context(), c.Params("action"), body.Points, body.Enabled); err != nil {
		return response.WriteError(c, err)
	}
	return response.OK(c, map[string]string{"message": "已更新"})
}

func (h *Handler) AdminLevels(c fiber.Ctx) error {
	items, err := h.svc.Levels(c.Context())
	if err != nil {
		return response.WriteError(c, err)
	}
	return response.OK(c, items)
}

type updateLevelBody struct {
	MinPoints int    `json:"min_points"`
	Title     string `json:"title"`
}

func (h *Handler) AdminUpdateLevel(c fiber.Ctx) error {
	var body updateLevelBody
	if err := c.Bind().Body(&body); err != nil {
		return response.WriteError(c, response.NewError("invalid_body", "请求体格式错误", 400))
	}
	level := fiber.Params[int](c, "level")
	if err := h.svc.UpdateLevel(c.Context(), level, body.MinPoints, body.Title); err != nil {
		return response.WriteError(c, err)
	}
	return response.OK(c, map[string]string{"message": "已更新"})
}

type adjustBody struct {
	Change int    `json:"change"`
	Remark string `json:"remark"`
}

func (h *Handler) AdminAdjust(c fiber.Ctx) error {
	var body adjustBody
	if err := c.Bind().Body(&body); err != nil {
		return response.WriteError(c, response.NewError("invalid_body", "请求体格式错误", 400))
	}
	uid := fiber.Params[int64](c, "id")
	if err := h.svc.Adjust(c.Context(), uid, body.Change, body.Remark); err != nil {
		return response.WriteError(c, err)
	}
	return response.OK(c, map[string]string{"message": "已调整"})
}
```

- [ ] **Step 7: 注册路由**

`internal/server/app.go` 在 `v2` 组中追加：

```go
	pointsHandler := points.NewHandler(pointsSvc)
	v2.Post("/checkin", middleware.AuthRequired(cfg.JWTSecret), pointsHandler.Checkin)
	v2.Get("/checkin/status", middleware.AuthRequired(cfg.JWTSecret), pointsHandler.CheckinStatus)
	v2.Get("/checkin/history", middleware.AuthRequired(cfg.JWTSecret), pointsHandler.CheckinHistory)
	v2.Get("/users/me/points", middleware.AuthRequired(cfg.JWTSecret), pointsHandler.Me)
	v2.Get("/users/me/point-transactions", middleware.AuthRequired(cfg.JWTSecret), pointsHandler.Transactions)
	v2.Get("/leaderboard/points", pointsHandler.LeaderboardPoints)
	v2.Get("/leaderboard/checkin", pointsHandler.LeaderboardCheckin)

	v2Admin := v2.Group("/admin", middleware.AuthRequired(cfg.JWTSecret), middleware.RequireRole("admin"))
	v2Admin.Get("/point-rules", pointsHandler.AdminRules)
	v2Admin.Put("/point-rules/:action", pointsHandler.AdminUpdateRule)
	v2Admin.Get("/levels", pointsHandler.AdminLevels)
	v2Admin.Put("/levels/:level", pointsHandler.AdminUpdateLevel)
	v2Admin.Post("/users/:id/points", pointsHandler.AdminAdjust)
```

注意 `pointsHandler` 需在 `v2` 使用前声明；把该声明放在 `attachmentHandler` 之后。

- [ ] **Step 8: 运行测试**

Run: `OPS_TEST_ID=$(date +%s) TEST_DATABASE_URL='postgres://bbs:bbs@localhost:5432/bbs?sslmode=disable' go test -tags=integration ./internal/points/`

Run: `go build ./...`

Expected: 全部 PASS / 编译通过。

- [ ] **Step 9: 提交**

```bash
git add internal/points/ internal/server/app.go
git commit -m "feat: 签到、排行榜与积分 HTTP 接口"
```

---

### Task 3: 论坛积分挂接

**Files:**
- Modify: `internal/forum/service.go`
- Modify: `internal/server/app.go`
- Create: `internal/forum/points_hook_test.go`

**Interfaces:**
- Consumes: `points.Service.AwardTx / Award`。
- Produces: `forum.NewService` 支持 `*points.Service` 依赖；发帖/回复/点赞/收藏/加精自动发积分。

- [ ] **Step 1: 写失败测试**

`internal/forum/points_hook_test.go`（integration tag）：

```go
//go:build integration

package forum

import (
	"context"
	"os"
	"testing"

	"gorm.io/gorm"

	"bbs/internal/database"
	"bbs/internal/model"
	"bbs/internal/points"
)

func TestThreadCreateAwardsPoints(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("未设置 TEST_DATABASE_URL")
	}
	db, err := database.Open(dsn)
	if err != nil {
		t.Fatal(err)
	}
	pointsSvc := points.NewService(db)
	svc := NewService(NewRepo(db), pointsSvc)
	uid := createPointsUser(t, db)
	thread, err := svc.CreateThread(context.Background(), CreateThreadParams{
		BoardSlug: "general", AuthorID: uid, Title: "积分测试", Content: "正文",
	})
	if err != nil {
		t.Fatalf("CreateThread() error = %v", err)
	}
	var u model.User
	if err := db.First(&u, uid).Error; err != nil {
		t.Fatal(err)
	}
	if u.PointsBalance != 5 || u.TotalEarned != 5 {
		t.Errorf("Points = %d/%d, want 5/5", u.PointsBalance, u.TotalEarned)
	}
	if thread.Author.ID == 0 {
		t.Error("ThreadDTO.Author 应为空结构")
	}
}

func createPointsUser(t *testing.T, db *gorm.DB) int64 {
	t.Helper()
	u := &model.User{
		Username: "hook_" + os.Getenv("OPS_TEST_ID"), Email: "hook_" + os.Getenv("OPS_TEST_ID") + "@example.com",
		PasswordHash: "x", Role: "user", Status: "normal",
	}
	if err := db.Create(u).Error; err != nil {
		t.Fatal(err)
	}
	return u.ID
}
```

- [ ] **Step 2: 运行测试确认失败**

Run: `OPS_TEST_ID=$(date +%s) TEST_DATABASE_URL='postgres://bbs:bbs@localhost:5432/bbs?sslmode=disable' go test -tags=integration ./internal/forum/ -run TestThreadCreateAwardsPoints`

Expected: FAIL（`points` 依赖未注入，余额为 0）。

- [ ] **Step 3: Service 注入 points**

`internal/forum/service.go` 修改：

```go
import "bbs/internal/points"

type Service struct {
	repo        *Repo
	task        *asynq.Client
	filter      *filter.Machine
	attachments *attachment.Service
	points      *points.Service
}

func NewService(repo *Repo, deps ...any) *Service {
	s := &Service{repo: repo}
	for _, dep := range deps {
		switch v := dep.(type) {
		case *asynq.Client:
			s.task = v
		case *attachment.Service:
			s.attachments = v
		case *points.Service:
			s.points = v
		}
	}
	return s
}
```

- [ ] **Step 4: 挂接发帖/回复**

`CreateThread` 的事务内，`tx.Create(t)` 之后追加：

```go
			if s.points != nil {
				if err := s.points.AwardTx(tx, p.AuthorID, "thread_create", "thread", t.ID); err != nil {
					return err
				}
			}
```

`CreatePost` 的事务内，`tx.Create(p)` 之后追加：

```go
			if s.points != nil {
				if err := s.points.AwardTx(tx, authorID, "post_create", "post", p.ID); err != nil {
					return err
				}
			}
```

- [ ] **Step 5: 挂接点赞/收藏/加精**

`ToggleLike` 中创建点赞成功后追加：

```go
		if s.points != nil {
			ownerID := threadID
			if targetType == "post" {
				if p, err := s.repo.FindPostByID(targetID); err == nil {
					ownerID = p.AuthorID
				}
			} else if t, err := s.repo.FindThreadByID(targetID); err == nil {
				ownerID = t.AuthorID
			}
			if err := s.points.Award(ctx, ownerID, "like_received", targetType, targetID); err != nil {
				return nil, 0, err
			}
		}
```

`ToggleFavorite` 创建收藏成功后追加：

```go
	if s.points != nil {
		if t, err := s.repo.FindThreadByID(threadID); err == nil {
			if err := s.points.Award(ctx, t.AuthorID, "favorite_received", "thread", threadID); err != nil {
				return false, err
			}
		}
	}
```

`SetThreadEssence` 中设置 `essence=true` 成功后追加：

```go
	if essence && s.points != nil {
		if t, err := s.repo.FindThreadByID(id); err == nil {
			if err := s.points.Award(ctx, t.AuthorID, "essence", "thread", id); err != nil {
				return err
			}
		}
	}
```

`SetThreadEssence` 当前签名无 `ctx`，改为：

```go
func (s *Service) SetThreadEssence(ctx context.Context, id int64, essence bool) error
```

并同步修改 `internal/forum/handler.go` 调用处传 `ctx`。

- [ ] **Step 6: server 装配**

`internal/server/app.go` 在 `attachmentSvc` 之后新增：

```go
	pointsSvc := points.NewService(deps.DB)
```

`forum.NewService(forum.NewRepo(deps.DB), attachmentSvc)` 改为：

```go
	forum.NewService(forum.NewRepo(deps.DB), attachmentSvc, pointsSvc)
```

并新增 import `"bbs/internal/points"`。

- [ ] **Step 7: 运行测试**

Run: `OPS_TEST_ID=$(date +%s) TEST_DATABASE_URL='postgres://bbs:bbs@localhost:5432/bbs?sslmode=disable' go test -tags=integration ./internal/forum/ -run TestThreadCreateAwardsPoints`

Run: `TEST_DATABASE_URL='postgres://bbs:bbs@localhost:5432/bbs?sslmode=disable' go test -tags=integration ./internal/forum/ ./internal/admin/ ./internal/search/`

Expected: 全部 PASS。

- [ ] **Step 8: 提交**

```bash
git add internal/forum/ internal/server/app.go
git commit -m "feat: 论坛行为积分挂接"
```

---

### Task 2: 积分核心（规则/等级/账本）

**Files:**
- Create: `internal/points/dto.go`
- Create: `internal/points/repo.go`
- Create: `internal/points/service.go`
- Create: `internal/points/service_test.go`

**Interfaces:**
- Consumes: `model.PointRule / Level / PointTransaction / User`。
- Produces:
  - `type ProfileDTO struct { Balance, TotalEarned, Level int; LevelTitle string; NextLevel, NextMinPoints *int }`
  - `func NewService(db *gorm.DB) *Service`
  - `func (s *Service) AwardTx(tx *gorm.DB, userID int64, action, refType string, refID int64) error`
  - `func (s *Service) Award(ctx context.Context, userID int64, action, refType string, refID int64) error`
  - `func (s *Service) DeductTx(tx *gorm.DB, userID int64, amount int, refType string, refID int64) error`
  - `func (s *Service) Profile(ctx context.Context, userID int64) (*ProfileDTO, error)`
  - `func (s *Service) Transactions(ctx context.Context, userID int64, page, pageSize int) ([]TransactionDTO, int64, error)`
  - `func (s *Service) Rules(ctx context.Context) ([]RuleDTO, error)`
  - `func (s *Service) UpdateRule(ctx context.Context, action string, points int, enabled bool) error`
  - `func (s *Service) Levels(ctx context.Context) ([]LevelDTO, error)`
  - `func (s *Service) UpdateLevel(ctx context.Context, level, minPoints int, title string) error`
  - `func (s *Service) Adjust(ctx context.Context, userID int64, change int, remark string) error`

- [ ] **Step 1: 写失败测试**

`internal/points/service_test.go`（integration tag）：

```go
//go:build integration

package points

import (
	"context"
	"os"
	"testing"

	"gorm.io/gorm"

	"bbs/internal/database"
	"bbs/internal/model"
)

func testDB(t *testing.T) *gorm.DB {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("未设置 TEST_DATABASE_URL")
	}
	db, err := database.Open(dsn)
	if err != nil {
		t.Fatal(err)
	}
	return db
}

func createUser(t *testing.T, db *gorm.DB) int64 {
	t.Helper()
	u := &model.User{
		Username: "pts_" + os.Getenv("OPS_TEST_ID"), Email: "pts_" + os.Getenv("OPS_TEST_ID") + "@example.com",
		PasswordHash: "x", Role: "user", Status: "normal",
	}
	if err := db.Create(u).Error; err != nil {
		t.Fatal(err)
	}
	return u.ID
}

func TestAwardAndProfile(t *testing.T) {
	db := testDB(t)
	svc := NewService(db)
	uid := createUser(t, db)
	if err := db.Transaction(func(tx *gorm.DB) error {
		return svc.AwardTx(tx, uid, "thread_create", "thread", 1)
	}); err != nil {
		t.Fatalf("AwardTx() error = %v", err)
	}
	p, err := svc.Profile(context.Background(), uid)
	if err != nil {
		t.Fatal(err)
	}
	if p.Balance != 5 || p.TotalEarned != 5 || p.Level != 1 {
		t.Errorf("Profile = %+v, want balance=5 total=5 level=1", p)
	}
}

func TestDeductInsufficient(t *testing.T) {
	db := testDB(t)
	svc := NewService(db)
	uid := createUser(t, db)
	err := db.Transaction(func(tx *gorm.DB) error {
		return svc.DeductTx(tx, uid, 10, "unlock_attachment", "thread", 1)
	})
	if err == nil {
		t.Fatal("余额不足应报错")
	}
}
```

- [ ] **Step 2: 运行测试确认失败**

Run: `OPS_TEST_ID=$(date +%s) TEST_DATABASE_URL='postgres://bbs:bbs@localhost:5432/bbs?sslmode=disable' go test -tags=integration ./internal/points/`

Expected: FAIL（`points` 包不存在）。

- [ ] **Step 3: 实现 DTO**

`internal/points/dto.go`：

```go
package points

import (
	"time"

	"bbs/internal/model"
)

type ProfileDTO struct {
	Balance       int    `json:"balance"`
	TotalEarned   int    `json:"total_earned"`
	Level         int    `json:"level"`
	LevelTitle    string `json:"level_title"`
	NextLevel     *int   `json:"next_level"`
	NextMinPoints *int   `json:"next_min_points"`
}

type TransactionDTO struct {
	ID           int64     `json:"id"`
	UserID       int64     `json:"user_id"`
	Change       int       `json:"change"`
	BalanceAfter int       `json:"balance_after"`
	Action       string    `json:"action"`
	RefType      string    `json:"ref_type"`
	RefID        int64     `json:"ref_id"`
	Remark       string    `json:"remark"`
	CreatedAt    time.Time `json:"created_at"`
}

type RuleDTO struct {
	Action  string `json:"action"`
	Name    string `json:"name"`
	Points  int    `json:"points"`
	Enabled bool   `json:"enabled"`
}

type LevelDTO struct {
	Level     int    `json:"level"`
	MinPoints int    `json:"min_points"`
	Title     string `json:"title"`
}

type LeaderboardItemDTO struct {
	Rank      int    `json:"rank"`
	UserID    int64  `json:"user_id"`
	Username  string `json:"username"`
	AvatarURL string `json:"avatar_url"`
	Value     int    `json:"value"`
}

func toTransactionDTO(t *model.PointTransaction) TransactionDTO {
	return TransactionDTO{
		ID: t.ID, UserID: t.UserID, Change: t.Change, BalanceAfter: t.BalanceAfter,
		Action: t.Action, RefType: t.RefType, RefID: t.RefID, Remark: t.Remark, CreatedAt: t.CreatedAt,
	}
}
```

- [ ] **Step 4: 实现 Repo**

`internal/points/repo.go`：

```go
package points

import (
	"errors"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"bbs/internal/model"
	"bbs/internal/response"
)

var ErrNotFound = errors.New("记录不存在")

type Repo struct{ db *gorm.DB }

func NewRepo(db *gorm.DB) *Repo { return &Repo{db: db} }

func (r *Repo) GetRuleTx(tx *gorm.DB, action string) (*model.PointRule, error) {
	var rule model.PointRule
	if err := tx.Where("action = ?", action).First(&rule).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return &rule, nil
}

func (r *Repo) AppendTx(tx *gorm.DB, userID int64, change int, action, refType string, refID int64, remark string) error {
	var u model.User
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&u, userID).Error; err != nil {
		return err
	}
	balance := u.PointsBalance + change
	if balance < 0 {
		return response.NewError("points_insufficient", "积分不足", 400)
	}
	total := u.TotalEarned
	if change > 0 {
		total += change
	}
	if err := tx.Model(&model.User{}).Where("id = ?", userID).
		Updates(map[string]any{"points_balance": balance, "total_earned": total}).Error; err != nil {
		return err
	}
	return tx.Create(&model.PointTransaction{
		UserID: userID, Change: change, BalanceAfter: balance,
		Action: action, RefType: refType, RefID: refID, Remark: remark,
	}).Error
}

func (r *Repo) GetUserPoints(userID int64) (int, int, error) {
	var u model.User
	if err := r.db.First(&u, userID).Error; err != nil {
		return 0, 0, err
	}
	return u.PointsBalance, u.TotalEarned, nil
}

func (r *Repo) ListTransactions(userID int64, page, pageSize int) ([]model.PointTransaction, int64, error) {
	q := r.db.Model(&model.PointTransaction{}).Where("user_id = ?", userID)
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var items []model.PointTransaction
	if err := q.Order("id DESC").Offset((page - 1) * pageSize).Limit(pageSize).Find(&items).Error; err != nil {
		return nil, 0, err
	}
	return items, total, nil
}

func (r *Repo) LevelFor(total int) (*model.Level, *model.Level, error) {
	var levels []model.Level
	if err := r.db.Order("min_points ASC").Find(&levels).Error; err != nil {
		return nil, nil, err
	}
	var current, next *model.Level
	for i := range levels {
		if levels[i].MinPoints <= total {
			current = &levels[i]
			if i+1 < len(levels) {
				next = &levels[i+1]
			}
		}
	}
	return current, next, nil
}

func (r *Repo) ListRules() ([]model.PointRule, error) {
	var items []model.PointRule
	if err := r.db.Order("id ASC").Find(&items).Error; err != nil {
		return nil, err
	}
	return items, nil
}

func (r *Repo) UpdateRule(action string, points int, enabled bool) error {
	res := r.db.Model(&model.PointRule{}).Where("action = ?", action).
		Updates(map[string]any{"points": points, "enabled": enabled})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *Repo) ListLevels() ([]model.Level, error) {
	var items []model.Level
	if err := r.db.Order("min_points ASC").Find(&items).Error; err != nil {
		return nil, err
	}
	return items, nil
}

func (r *Repo) UpdateLevel(level, minPoints int, title string) error {
	res := r.db.Model(&model.Level{}).Where("level = ?", level).
		Updates(map[string]any{"min_points": minPoints, "title": title})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return ErrNotFound
	}
	return nil
}
```

- [ ] **Step 5: 实现 Service**

`internal/points/service.go`：

```go
package points

import (
	"context"
	"errors"
	"fmt"

	"gorm.io/gorm"

	"bbs/internal/response"
)

type Service struct {
	db   *gorm.DB
	repo *Repo
}

func NewService(db *gorm.DB) *Service { return &Service{db: db, repo: NewRepo(db)} }

func (s *Service) AwardTx(tx *gorm.DB, userID int64, action, refType string, refID int64) error {
	rule, err := s.repo.GetRuleTx(tx, action)
	if errors.Is(err, ErrNotFound) || !rule.Enabled || rule.Points == 0 {
		return nil
	}
	if err != nil {
		return err
	}
	return s.repo.AppendTx(tx, userID, rule.Points, action, refType, refID, rule.Name)
}

func (s *Service) Award(ctx context.Context, userID int64, action, refType string, refID int64) error {
	return s.db.Transaction(func(tx *gorm.DB) error {
		return s.AwardTx(tx, userID, action, refType, refID)
	})
}

func (s *Service) DeductTx(tx *gorm.DB, userID int64, amount int, refType string, refID int64) error {
	if amount <= 0 {
		return response.NewError("points_adjust_invalid", "扣除积分数必须大于 0", 400)
	}
	return s.repo.AppendTx(tx, userID, -amount, "unlock_attachment", refType, refID, "附件积分解锁")
}

func (s *Service) Profile(ctx context.Context, userID int64) (*ProfileDTO, error) {
	balance, total, err := s.repo.GetUserPoints(userID)
	if err != nil {
		return nil, err
	}
	current, next, err := s.repo.LevelFor(total)
	if err != nil {
		return nil, err
	}
	dto := &ProfileDTO{
		Balance: balance, TotalEarned: total, Level: current.Level, LevelTitle: current.Title,
	}
	if next != nil {
		dto.NextLevel = &next.Level
		dto.NextMinPoints = &next.MinPoints
	}
	return dto, nil
}

func (s *Service) Transactions(ctx context.Context, userID int64, page, pageSize int) ([]TransactionDTO, int64, error) {
	if page < 1 {
		page = 1
	}
	if pageSize < 1 || pageSize > 50 {
		pageSize = 20
	}
	items, total, err := s.repo.ListTransactions(userID, page, pageSize)
	if err != nil {
		return nil, 0, err
	}
	out := make([]TransactionDTO, 0, len(items))
	for i := range items {
		out = append(out, toTransactionDTO(&items[i]))
	}
	return out, total, nil
}

func (s *Service) Rules(ctx context.Context) ([]RuleDTO, error) {
	items, err := s.repo.ListRules()
	if err != nil {
		return nil, err
	}
	out := make([]RuleDTO, 0, len(items))
	for _, r := range items {
		out = append(out, RuleDTO{Action: r.Action, Name: r.Name, Points: r.Points, Enabled: r.Enabled})
	}
	return out, nil
}

func (s *Service) UpdateRule(ctx context.Context, action string, points int, enabled bool) error {
	if points < 0 {
		return response.NewError("points_adjust_invalid", "积分值不能为负", 400)
	}
	if err := s.repo.UpdateRule(action, points, enabled); errors.Is(err, ErrNotFound) {
		return response.NewError("rule_not_found", "积分规则不存在", 404)
	} else if err != nil {
		return err
	}
	return nil
}

func (s *Service) Levels(ctx context.Context) ([]LevelDTO, error) {
	items, err := s.repo.ListLevels()
	if err != nil {
		return nil, err
	}
	out := make([]LevelDTO, 0, len(items))
	for _, l := range items {
		out = append(out, LevelDTO{Level: l.Level, MinPoints: l.MinPoints, Title: l.Title})
	}
	return out, nil
}

func (s *Service) UpdateLevel(ctx context.Context, level, minPoints int, title string) error {
	if minPoints < 0 || title == "" {
		return response.NewError("points_adjust_invalid", "等级参数无效", 400)
	}
	if err := s.repo.UpdateLevel(level, minPoints, title); errors.Is(err, ErrNotFound) {
		return response.NewError("level_not_found", "等级不存在", 404)
	} else if err != nil {
		return err
	}
	return nil
}

func (s *Service) Adjust(ctx context.Context, userID int64, change int, remark string) error {
	if change == 0 {
		return response.NewError("points_adjust_invalid", "调整值不能为 0", 400)
	}
	if remark == "" {
		remark = "管理员手动调整"
	}
	return s.db.Transaction(func(tx *gorm.DB) error {
		return s.repo.AppendTx(tx, userID, change, "admin_adjust", "", 0, fmt.Sprintf("%s", remark))
	})
}
```

- [ ] **Step 6: 运行测试确认通过**

Run: `OPS_TEST_ID=$(date +%s) TEST_DATABASE_URL='postgres://bbs:bbs@localhost:5432/bbs?sslmode=disable' go test -tags=integration ./internal/points/`

Expected: PASS。

- [ ] **Step 7: 提交**

```bash
git add internal/points/
git commit -m "feat: 积分规则/等级/账本核心"
```

---

### Task 1: 运营玩法迁移与模型

**Files:**
- Create: `migrations/000008_operations.up.sql`
- Create: `migrations/000008_operations.down.sql`
- Create: `internal/model/operations.go`
- Modify: `internal/model/user.go:16`
- Modify: `internal/model/thread.go:16`
- Modify: `internal/database/migrate_test.go:26`

**Interfaces:**
- Produces: `model.PointRule / Level / PointTransaction / Checkin / ThreadResource / AttachmentPurchase / Poll / PollOption / PollVote`，`User.PointsBalance / TotalEarned`，`Thread.ThreadType`。

- [ ] **Step 1: 写失败测试**

修改 `internal/database/migrate_test.go`，核心表数量从 `14` 改为 `23`，表名列表追加：

```go
'point_rules', 'levels', 'point_transactions', 'checkins', 'thread_resources', 'attachment_purchases', 'polls', 'poll_options', 'poll_votes'
```

断言改为：

```go
	if n != 23 {
		t.Errorf("核心表数量 = %d, want 23", n)
	}
```

- [ ] **Step 2: 运行测试确认失败**

Run: `TEST_DATABASE_URL='postgres://bbs:bbs@localhost:5432/bbs?sslmode=disable' go test -tags=integration ./internal/database/ -run TestMigrateUp`

Expected: FAIL（计数仍为 14）。

- [ ] **Step 3: 添加迁移**

`migrations/000008_operations.up.sql`：

```sql
ALTER TABLE users ADD COLUMN points_balance INT NOT NULL DEFAULT 0;
ALTER TABLE users ADD COLUMN total_earned INT NOT NULL DEFAULT 0;
ALTER TABLE threads ADD COLUMN thread_type VARCHAR(16) NOT NULL DEFAULT 'normal';

CREATE TABLE point_rules (
    id         BIGSERIAL PRIMARY KEY,
    action     VARCHAR(64) NOT NULL UNIQUE,
    name       VARCHAR(64) NOT NULL,
    points     INT NOT NULL,
    enabled    BOOLEAN NOT NULL DEFAULT true,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE levels (
    level      INT PRIMARY KEY,
    min_points INT NOT NULL,
    title      VARCHAR(64) NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE point_transactions (
    id            BIGSERIAL PRIMARY KEY,
    user_id       BIGINT NOT NULL REFERENCES users(id),
    change        INT NOT NULL,
    balance_after INT NOT NULL,
    action        VARCHAR(64) NOT NULL,
    ref_type      VARCHAR(32) NOT NULL DEFAULT '',
    ref_id        BIGINT NOT NULL DEFAULT 0,
    remark        TEXT NOT NULL DEFAULT '',
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX idx_point_tx_user ON point_transactions (user_id, created_at DESC);

CREATE TABLE checkins (
    id             BIGSERIAL PRIMARY KEY,
    user_id        BIGINT NOT NULL REFERENCES users(id),
    checkin_date   DATE NOT NULL,
    points_awarded INT NOT NULL DEFAULT 0,
    streak         INT NOT NULL DEFAULT 1,
    created_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (user_id, checkin_date)
);

CREATE TABLE thread_resources (
    id                  BIGSERIAL PRIMARY KEY,
    thread_id           BIGINT NOT NULL UNIQUE REFERENCES threads(id),
    resource_type       VARCHAR(16) NOT NULL,
    file_attachment_id  BIGINT REFERENCES attachments(id),
    external_url        TEXT NOT NULL DEFAULT '',
    text_content        TEXT NOT NULL DEFAULT '',
    price               INT NOT NULL DEFAULT 0,
    created_at          TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at          TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE attachment_purchases (
    id            BIGSERIAL PRIMARY KEY,
    thread_id     BIGINT NOT NULL REFERENCES threads(id),
    attachment_id BIGINT REFERENCES attachments(id),
    user_id       BIGINT NOT NULL REFERENCES users(id),
    price_paid    INT NOT NULL,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (user_id, thread_id)
);

CREATE TABLE polls (
    id         BIGSERIAL PRIMARY KEY,
    thread_id  BIGINT NOT NULL UNIQUE REFERENCES threads(id),
    status     VARCHAR(16) NOT NULL DEFAULT 'open',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE poll_options (
    id         BIGSERIAL PRIMARY KEY,
    poll_id    BIGINT NOT NULL REFERENCES polls(id),
    content    VARCHAR(255) NOT NULL,
    vote_count INT NOT NULL DEFAULT 0,
    sort_order INT NOT NULL DEFAULT 0
);

CREATE TABLE poll_votes (
    id         BIGSERIAL PRIMARY KEY,
    poll_id    BIGINT NOT NULL REFERENCES polls(id),
    option_id  BIGINT NOT NULL REFERENCES poll_options(id),
    user_id    BIGINT NOT NULL REFERENCES users(id),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (poll_id, user_id)
);

INSERT INTO point_rules (action, name, points, enabled) VALUES
('thread_create', '发帖', 5, true),
('post_create', '回复', 2, true),
('checkin', '每日签到', 1, true),
('like_received', '被点赞', 1, true),
('favorite_received', '被收藏', 2, true),
('essence', '帖子加精', 10, true);

INSERT INTO levels (level, min_points, title) VALUES
(1, 0, '新手'), (2, 100, '见习'), (3, 300, '初级'), (4, 600, '中级'),
(5, 1000, '高级'), (6, 1600, '资深'), (7, 2400, '精英'), (8, 3400, '达人'),
(9, 4600, '大师'), (10, 6000, '传奇');
```

`migrations/000008_operations.down.sql`：

```sql
DROP TABLE poll_votes;
DROP TABLE poll_options;
DROP TABLE polls;
DROP TABLE attachment_purchases;
DROP TABLE thread_resources;
DROP TABLE checkins;
DROP TABLE point_transactions;
DROP TABLE levels;
DROP TABLE point_rules;
ALTER TABLE threads DROP COLUMN thread_type;
ALTER TABLE users DROP COLUMN total_earned;
ALTER TABLE users DROP COLUMN points_balance;
```

- [ ] **Step 4: 添加模型**

`internal/model/operations.go`：

```go
package model

import (
	"time"
)

type PointRule struct {
	ID        int64     `gorm:"primaryKey" json:"id"`
	Action    string    `gorm:"size:64;uniqueIndex;not null" json:"action"`
	Name      string    `gorm:"size:64;not null" json:"name"`
	Points    int       `gorm:"not null" json:"points"`
	Enabled   bool      `gorm:"not null;default:true" json:"enabled"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

type Level struct {
	Level     int       `gorm:"primaryKey" json:"level"`
	MinPoints int       `gorm:"not null" json:"min_points"`
	Title     string    `gorm:"size:64;not null" json:"title"`
	UpdatedAt time.Time `json:"updated_at"`
}

type PointTransaction struct {
	ID           int64     `gorm:"primaryKey" json:"id"`
	UserID       int64     `gorm:"not null;index" json:"user_id"`
	Change       int       `gorm:"not null" json:"change"`
	BalanceAfter int       `gorm:"not null" json:"balance_after"`
	Action       string    `gorm:"size:64;not null" json:"action"`
	RefType      string    `gorm:"size:32;not null;default:''" json:"ref_type"`
	RefID        int64     `gorm:"not null;default:0" json:"ref_id"`
	Remark       string    `gorm:"not null;default:''" json:"remark"`
	CreatedAt    time.Time `json:"created_at"`
}

type Checkin struct {
	ID            int64     `gorm:"primaryKey" json:"id"`
	UserID        int64     `gorm:"not null;uniqueIndex:idx_checkin_user_date" json:"user_id"`
	CheckinDate   time.Time `gorm:"type:date;not null;uniqueIndex:idx_checkin_user_date" json:"checkin_date"`
	PointsAwarded int       `gorm:"not null;default:0" json:"points_awarded"`
	Streak        int       `gorm:"not null;default:1" json:"streak"`
	CreatedAt     time.Time `json:"created_at"`
}

type ThreadResource struct {
	ID               int64     `gorm:"primaryKey" json:"id"`
	ThreadID         int64     `gorm:"not null;uniqueIndex" json:"thread_id"`
	ResourceType     string    `gorm:"size:16;not null" json:"resource_type"`
	FileAttachmentID *int64    `json:"file_attachment_id"`
	ExternalURL      string    `gorm:"not null;default:''" json:"external_url"`
	TextContent      string    `gorm:"not null;default:''" json:"text_content"`
	Price            int       `gorm:"not null;default:0" json:"price"`
	CreatedAt        time.Time `json:"created_at"`
	UpdatedAt        time.Time `json:"updated_at"`
}

type AttachmentPurchase struct {
	ID           int64     `gorm:"primaryKey" json:"id"`
	ThreadID     int64     `gorm:"not null;uniqueIndex:idx_purchase_user_thread" json:"thread_id"`
	AttachmentID *int64    `json:"attachment_id"`
	UserID       int64     `gorm:"not null;uniqueIndex:idx_purchase_user_thread" json:"user_id"`
	PricePaid    int       `gorm:"not null" json:"price_paid"`
	CreatedAt    time.Time `json:"created_at"`
}

type Poll struct {
	ID        int64     `gorm:"primaryKey" json:"id"`
	ThreadID  int64     `gorm:"not null;uniqueIndex" json:"thread_id"`
	Status    string    `gorm:"size:16;not null;default:open" json:"status"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

type PollOption struct {
	ID        int64  `gorm:"primaryKey" json:"id"`
	PollID    int64  `gorm:"not null;index" json:"poll_id"`
	Content   string `gorm:"size:255;not null" json:"content"`
	VoteCount int    `gorm:"not null;default:0" json:"vote_count"`
	SortOrder int    `gorm:"not null;default:0" json:"sort_order"`
}

type PollVote struct {
	ID        int64     `gorm:"primaryKey" json:"id"`
	PollID    int64     `gorm:"not null;uniqueIndex:idx_vote_poll_user" json:"poll_id"`
	OptionID  int64     `gorm:"not null" json:"option_id"`
	UserID    int64     `gorm:"not null;uniqueIndex:idx_vote_poll_user" json:"user_id"`
	CreatedAt time.Time `json:"created_at"`
}
```

`internal/model/user.go` 的 `User` 增加：

```go
	PointsBalance int `gorm:"not null;default:0" json:"points_balance"`
	TotalEarned   int `gorm:"not null;default:0" json:"total_earned"`
```

`internal/model/thread.go` 的 `Thread` 增加：

```go
	ThreadType string `gorm:"size:16;not null;default:normal" json:"thread_type"`
```

- [ ] **Step 5: 运行迁移并验证**

Run: `DATABASE_URL='postgres://bbs:bbs@localhost:5432/bbs?sslmode=disable' go run ./cmd/migrate`

Run: `TEST_DATABASE_URL='postgres://bbs:bbs@localhost:5432/bbs?sslmode=disable' go test -tags=integration ./internal/database/ -run TestMigrateUp`

Expected: 迁移完成，PASS。

- [ ] **Step 6: 提交**

```bash
git add migrations/000008_operations.up.sql migrations/000008_operations.down.sql internal/model/operations.go internal/model/user.go internal/model/thread.go internal/database/migrate_test.go
git commit -m "feat: 运营玩法迁移与模型"
```

---
