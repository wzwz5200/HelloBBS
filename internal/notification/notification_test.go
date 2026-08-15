//go:build integration

package notification

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"gorm.io/gorm"

	"bbs/internal/database"
	"bbs/internal/model"
)

func createUser(t *testing.T, db *gorm.DB, username string) int64 {
	t.Helper()
	u := &model.User{Username: username, Email: username + "@example.com", PasswordHash: "test-hash", Role: "user", Status: "normal"}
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

func TestNotificationMarkReadSingle(t *testing.T) {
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
	uid := createUser(t, gdb, fmt.Sprintf("ntfread_%d", time.Now().UnixNano()%100000000))
	other := createUser(t, gdb, fmt.Sprintf("ntfother_%d", time.Now().UnixNano()%100000000))

	if err := svc.Create(ctx, uid, 0, "reply", "thread", 10); err != nil {
		t.Fatal(err)
	}
	if err := svc.Create(ctx, uid, 0, "like", "thread", 11); err != nil {
		t.Fatal(err)
	}
	items, _, err := svc.List(ctx, uid, 1, 20)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 2 {
		t.Fatalf("通知数量 = %d, want 2", len(items))
	}
	target := items[0].ID

	if err := svc.MarkRead(ctx, target, uid); err != nil {
		t.Fatalf("MarkRead() error = %v", err)
	}
	items, _, _ = svc.List(ctx, uid, 1, 20)
	read := 0
	for _, n := range items {
		if n.IsRead {
			read++
		}
	}
	if read != 1 {
		t.Errorf("已读通知数 = %d, want 1", read)
	}
	if err := svc.MarkRead(ctx, target, other); err == nil {
		t.Error("他人通知标记已读应返回错误")
	}
}

func TestNotificationDelete(t *testing.T) {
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
	uid := createUser(t, gdb, fmt.Sprintf("ntfdel_%d", time.Now().UnixNano()%100000000))
	other := createUser(t, gdb, fmt.Sprintf("ntfdel2_%d", time.Now().UnixNano()%100000000))

	if err := svc.Create(ctx, uid, 0, "reply", "thread", 10); err != nil {
		t.Fatal(err)
	}
	items, total, err := svc.List(ctx, uid, 1, 20)
	if err != nil {
		t.Fatal(err)
	}
	if total != 1 || len(items) != 1 {
		t.Fatalf("初始通知 total=%d len=%d", total, len(items))
	}
	target := items[0].ID

	if err := svc.Delete(ctx, target, other); err == nil {
		t.Error("删除他人通知应返回错误")
	}
	if err := svc.Delete(ctx, target, uid); err != nil {
		t.Fatalf("Delete() error = %v", err)
	}
	if _, total, err := svc.List(ctx, uid, 1, 20); err != nil || total != 0 {
		t.Errorf("删除后 total=%d err=%v, want 0", total, err)
	}
	if err := svc.Delete(ctx, target, uid); err == nil {
		t.Error("重复删除应返回错误")
	}
}
