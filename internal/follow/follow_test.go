//go:build integration

package follow

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"gorm.io/gorm"

	"bbs/internal/auth"
	"bbs/internal/database"
	"bbs/internal/model"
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
