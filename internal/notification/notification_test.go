//go:build integration

package notification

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
