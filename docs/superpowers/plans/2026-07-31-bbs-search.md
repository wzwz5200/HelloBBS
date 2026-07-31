# BBS 第一期 · 计划 5:搜索 Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 实现全文搜索:PostgreSQL pg_trgm 三字母组索引(兼容中文子串匹配)+ 标题加权排序 + Redis 热词缓存,提供 `GET /api/v1/search` 接口。

**Architecture:** 新增 `internal/search` 包(独立 Repo/Service/Handler),复用 forum 的 `ThreadDTO`(将 forum 的 `toThreadDTO` 导出为 `ThreadToDTO`)。搜索直接查 Postgres GIN 三字母组索引,无需异步索引任务;热词结果缓存到 Redis(60 秒 TTL)。

**Tech Stack:** 无新依赖;新增迁移 `000004`(pg_trgm 扩展 + threads 标题/正文 GIN 索引)。

---

### Task 1: 迁移 000004(pg_trgm + 索引)

**Files:**
- Create: `migrations/000004_search.up.sql`、`migrations/000004_search.down.sql`
- Modify: `internal/database/migrate_test.go`(追加扩展断言)

- [ ] **Step 1: 写迁移 SQL**

`migrations/000004_search.up.sql`:

```sql
CREATE EXTENSION IF NOT EXISTS pg_trgm;

CREATE INDEX idx_threads_title_trgm ON threads USING gin (title gin_trgm_ops);
CREATE INDEX idx_threads_content_trgm ON threads USING gin (content gin_trgm_ops);
```

`migrations/000004_search.down.sql`:

```sql
DROP INDEX IF EXISTS idx_threads_content_trgm;
DROP INDEX IF EXISTS idx_threads_title_trgm;
```

- [ ] **Step 2: 追加迁移测试断言**

在 `TestMigrateUp` 末尾追加:

```go
	var idxCount int64
	if err := db.Raw(`SELECT count(*) FROM pg_indexes WHERE indexname IN ('idx_threads_title_trgm', 'idx_threads_content_trgm')`).Scan(&idxCount).Error; err != nil {
		t.Fatalf("查询索引失败: %v", err)
	}
	if idxCount != 2 {
		t.Errorf("搜索索引数量 = %d, want 2", idxCount)
	}
```

- [ ] **Step 3: 运行确认通过并提交**

Run: `TEST_DATABASE_URL=postgres://bbs:bbs@localhost:5432/bbs?sslmode=disable go test -tags=integration ./internal/database/ -run TestMigrateUp -v`

Expected: PASS。

```bash
git add migrations/ internal/database/
git commit -m "feat: 搜索迁移 000004(pg_trgm 索引)"
```

---

### Task 2: forum 导出 ThreadToDTO

**Files:**
- Modify: `internal/forum/service.go`

- [ ] **Step 1: 导出转换函数**

将 `internal/forum/service.go` 中的 `func toThreadDTO(...)` 重命名为 `func ThreadToDTO(...)`,并全局替换包内所有 `toThreadDTO(` 调用为 `ThreadToDTO(`(共 5 处:CreateThread、ListThreads、ThreadDetail、UpdateThread、MyFavorites)。

- [ ] **Step 2: 验证并提交**

Run: `go build ./... && go test ./internal/forum/ 2>&1 | tail -2`

Expected: 编译通过。

```bash
git add internal/forum/
git commit -m "refactor: 导出 forum.ThreadToDTO"
```

---

### Task 3: search 仓库与查询

**Files:**
- Create: `internal/search/repo.go`

- [ ] **Step 1: 实现仓库**

```go
package search

import (
	"gorm.io/gorm"

	"bbs/internal/model"
)

type Repo struct{ db *gorm.DB }

func NewRepo(db *gorm.DB) *Repo { return &Repo{db: db} }

type Query struct {
	Keyword  string
	Page     int
	PageSize int
}

func (r *Repo) SearchThreads(q Query) ([]model.Thread, int64, error) {
	pattern := "%" + q.Keyword + "%"
	base := r.db.Model(&model.Thread{}).Preload("Author").Preload("Board").
		Where("status = ?", "normal").
		Where("title ILIKE ? OR content ILIKE ?", pattern, pattern)
	var total int64
	if err := base.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var threads []model.Thread
	if err := base.
		Order(gorm.Expr("CASE WHEN title ILIKE ? THEN 0 ELSE 1 END", pattern)).
		Order("last_replied_at DESC, id DESC").
		Offset((q.Page - 1) * q.PageSize).Limit(q.PageSize).
		Find(&threads).Error; err != nil {
		return nil, 0, err
	}
	return threads, total, nil
}
```

- [ ] **Step 2: 验证并提交**

Run: `go build ./... && go vet ./internal/search/`

Expected: 通过。

```bash
git add internal/search/repo.go
git commit -m "feat: search 仓库与查询"
```

---

### Task 4: search service(校验 + 热词缓存)

**Files:**
- Create: `internal/search/service.go`
- Test: `internal/search/search_test.go`(integration 标签)

- [ ] **Step 1: 写失败测试**

`internal/search/search_test.go`:

```go
//go:build integration

package search

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"gorm.io/gorm"

	"bbs/internal/database"
	"bbs/internal/forum"
	"bbs/internal/model"
	"bbs/internal/redisx"
)

func TestSearchThreads(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	raddr := os.Getenv("TEST_REDIS_ADDR")
	if dsn == "" || raddr == "" {
		t.Skip("未设置 TEST_DATABASE_URL / TEST_REDIS_ADDR")
	}
	gdb, err := database.Open(dsn)
	if err != nil {
		t.Fatal(err)
	}
	rdb := redisx.NewClient(raddr, "", 0)
	svc := NewService(NewRepo(gdb), rdb)
	ctx := context.Background()

	// 准备一条可被搜到的帖子
	fsvc := forum.NewService(forum.NewRepo(gdb))
	uname := fmt.Sprintf("srch_%d", time.Now().UnixNano()%100000000)
	uid := createTestUser(t, gdb, uname)
	if _, err := fsvc.CreateThread(ctx, forum.CreateThreadParams{
		BoardSlug: "general", AuthorID: uid,
		Title: "独角兽 漂流瓶 搜索引擎测试帖", Content: "正文包含特殊词 云母矿",
	}); err != nil {
		t.Fatal(err)
	}

	items, total, err := svc.Search(ctx, "独角兽", 1, 10)
	if err != nil {
		t.Fatalf("Search() error = %v", err)
	}
	if total < 1 || len(items) == 0 {
		t.Fatalf("搜索无结果: total=%d", total)
	}
	if items[0].Title != "独角兽 漂流瓶 搜索引擎测试帖" {
		t.Errorf("首个结果异常: %+v", items[0])
	}

	// 短关键词应报错
	if _, _, err := svc.Search(ctx, "字", 1, 10); err == nil {
		t.Error("过短关键词应报错")
	}

	// 缓存命中
	items2, total2, err := svc.Search(ctx, "独角兽", 1, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(items2) != len(items) || total2 != total {
		t.Errorf("缓存结果不一致: %d/%d vs %d/%d", len(items2), total2, len(items), total)
	}
}

func createTestUser(t *testing.T, db *gorm.DB, username string) int64 {
	t.Helper()
	u := &model.User{Username: username, Email: username + "@example.com", PasswordHash: "test-hash", Role: "user", Status: "normal"}
	if err := db.Create(u).Error; err != nil {
		t.Fatalf("创建用户失败: %v", err)
	}
	return u.ID
}
```

- [ ] **Step 2: 运行确认失败**

Run: `TEST_DATABASE_URL=postgres://bbs:bbs@localhost:5432/bbs?sslmode=disable TEST_REDIS_ADDR=localhost:6379 go test -tags=integration ./internal/search/ -v`

Expected: FAIL,`undefined: NewService`。

- [ ] **Step 3: 实现 service**

`internal/search/service.go`:

```go
package search

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"

	"bbs/internal/forum"
	"bbs/internal/response"
)

const cacheTTL = 60 * time.Second

type Service struct {
	repo *Repo
	rdb  *redis.Client
}

func NewService(repo *Repo, rdb *redis.Client) *Service {
	return &Service{repo: repo, rdb: rdb}
}

type Result struct {
	Items    []forum.ThreadDTO `json:"items"`
	Total    int64             `json:"total"`
	Page     int               `json:"page"`
	PageSize int               `json:"page_size"`
}

func (s *Service) Search(ctx context.Context, keyword string, page, pageSize int) ([]forum.ThreadDTO, int64, error) {
	keyword = trimSpace(keyword)
	if len([]rune(keyword)) < 2 || len([]rune(keyword)) > 50 {
		return nil, 0, response.NewError("keyword_invalid", "关键词需为 2-50 字", 400)
	}
	if page < 1 {
		page = 1
	}
	if pageSize < 1 || pageSize > 50 {
		pageSize = 20
	}
	cacheKey := cacheKeyFor(keyword, page, pageSize)
	if s.rdb != nil {
		if cached, err := s.rdb.Get(ctx, cacheKey).Bytes(); err == nil {
			var r Result
			if json.Unmarshal(cached, &r) == nil {
				return r.Items, r.Total, nil
			}
		}
	}
	threads, total, err := s.repo.SearchThreads(Query{
		Keyword: keyword, Page: page, PageSize: pageSize,
	})
	if err != nil {
		return nil, 0, err
	}
	items := make([]forum.ThreadDTO, 0, len(threads))
	for i := range threads {
		items = append(items, forum.ThreadToDTO(&threads[i], false, false))
	}
	if s.rdb != nil {
		if b, err := json.Marshal(Result{Items: items, Total: total, Page: page, PageSize: pageSize}); err == nil {
			_ = s.rdb.Set(ctx, cacheKey, b, cacheTTL).Err()
		}
	}
	return items, total, nil
}

func trimSpace(s string) string {
	return strings.TrimSpace(s)
}

func cacheKeyFor(keyword string, page, pageSize int) string {
	sum := sha256.Sum256([]byte(keyword))
	return fmt.Sprintf("search:%s:%d:%d", hex.EncodeToString(sum[:8]), page, pageSize)
}
```

注意:需要 import `"strings"`。

- [ ] **Step 4: 运行确认通过并提交**

Run: `TEST_DATABASE_URL=postgres://bbs:bbs@localhost:5432/bbs?sslmode=disable TEST_REDIS_ADDR=localhost:6379 go test -tags=integration ./internal/search/ -v`

Expected: PASS。

```bash
git add internal/search/
git commit -m "feat: search service 与热词缓存"
```

---

### Task 5: search handler、路由与端到端验证

**Files:**
- Create: `internal/search/handler.go`
- Modify: `internal/server/app.go`
- Test: `internal/server/search_api_test.go`(integration 标签)

- [ ] **Step 1: 实现 handler**

`internal/search/handler.go`:

```go
package search

import (
	"context"
	"time"

	"github.com/gofiber/fiber/v3"

	"bbs/internal/response"
)

type Handler struct{ svc *Service }

func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

func (h *Handler) Search(c fiber.Ctx) error {
	keyword := c.Query("q")
	page := fiber.Query[int](c, "page", 1)
	pageSize := fiber.Query[int](c, "page_size", 20)
	ctx, cancel := context.WithTimeout(c.Context(), 10*time.Second)
	defer cancel()
	items, total, err := h.svc.Search(ctx, keyword, page, pageSize)
	if err != nil {
		return response.WriteError(c, err)
	}
	return response.OK(c, Result{Items: items, Total: total, Page: page, PageSize: pageSize})
}
```

- [ ] **Step 2: 路由接入**

`internal/server/app.go` 中 forum 路由之后追加:

```go
	searchSvc := search.NewService(search.NewRepo(deps.DB), deps.RDB)
	searchHandler := search.NewHandler(searchSvc)
	v1.Get("/search", searchHandler.Search)
```

补 import `"bbs/internal/search"`。

- [ ] **Step 3: 端到端测试**

`internal/server/search_api_test.go`:

```go
//go:build integration

package server

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestSearchE2E(t *testing.T) {
	app := e2eApp(t)
	// 短关键词 → 400
	req := httptest.NewRequest(http.MethodGet, "/api/v1/search?q=%E5%AD%97", nil)
	resp, _ := app.Test(req)
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("短关键词状态 = %d, want 400", resp.StatusCode)
	}
	resp.Body.Close()

	// 正常搜索(结果可为空,接口可用即可)
	req = httptest.NewRequest(http.MethodGet, "/api/v1/search?q=%E7%8B%AC%E8%A7%92%E5%85%BD", nil)
	resp, _ = app.Test(req)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("搜索状态 = %d", resp.StatusCode)
	}
	resp.Body.Close()
}
```

- [ ] **Step 4: 全量验证并提交**

Run: `TEST_DATABASE_URL=postgres://bbs:bbs@localhost:5432/bbs?sslmode=disable TEST_REDIS_ADDR=localhost:6379 go test -tags=integration ./... && make vet && make test-unit && make build`

Expected: 全部 PASS。

```bash
git add internal/search/ internal/server/
git commit -m "feat: 搜索路由接入与端到端验证"
```

---

## 完成标准

- `make vet`、`make test-unit`、`make test-integration`、`make build` 全部通过
- `GET /api/v1/search?q=...` 支持中文关键词、标题加权排序、分页与 60 秒热词缓存
