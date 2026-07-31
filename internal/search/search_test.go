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

	if _, _, err := svc.Search(ctx, "字", 1, 10); err == nil {
		t.Error("过短关键词应报错")
	}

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
