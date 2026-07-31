//go:build integration

package message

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

	if _, err := svc.Send(ctx, u1, u2, "你好"); err != nil {
		t.Fatalf("Send() error = %v", err)
	}
	if _, err := svc.Send(ctx, u2, u1, "回复你"); err != nil {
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
		t.Errorf("u1 未读 = %d, want 1", n)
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
