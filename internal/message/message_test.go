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

func TestDeleteConversationOneSide(t *testing.T) {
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
	u1 := createUser(t, gdb, fmt.Sprintf("msgdel_%d_a", time.Now().UnixNano()%100000000))
	u2 := createUser(t, gdb, fmt.Sprintf("msgdel_%d_b", time.Now().UnixNano()%100000000))

	for i := 0; i < 2; i++ {
		if _, err := svc.Send(ctx, u1, u2, "u1 消息"); err != nil {
			t.Fatal(err)
		}
		if _, err := svc.Send(ctx, u2, u1, "u2 消息"); err != nil {
			t.Fatal(err)
		}
	}
	if err := svc.DeleteConversation(ctx, u1, u2); err != nil {
		t.Fatalf("DeleteConversation() error = %v", err)
	}

	if items, total, err := svc.Conversation(ctx, u1, u2, 1, 20); err != nil || total != 0 || len(items) != 0 {
		t.Errorf("u1 删除后会话 total=%d len=%d err=%v, want 0/0", total, len(items), err)
	}
	convs, err := svc.Conversations(ctx, u1, 1, 20)
	if err != nil {
		t.Fatal(err)
	}
	if len(convs) != 0 {
		t.Errorf("u1 删除后会话列表 = %+v, want 空", convs)
	}

	if items, total, err := svc.Conversation(ctx, u2, u1, 1, 20); err != nil || total != 4 || len(items) != 4 {
		t.Errorf("u2 侧会话不应受影响: total=%d len=%d err=%v, want 4/4", total, len(items), err)
	}
	convs2, err := svc.Conversations(ctx, u2, 1, 20)
	if err != nil {
		t.Fatal(err)
	}
	if len(convs2) != 1 || convs2[0].OtherID != u1 {
		t.Errorf("u2 会话列表异常: %+v", convs2)
	}

	if err := svc.DeleteConversation(ctx, u1, u2); err != nil {
		t.Errorf("重复删除应幂等成功, got %v", err)
	}
}

func TestUnreadCountIgnoresDeletedConversation(t *testing.T) {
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
	u1 := createUser(t, gdb, fmt.Sprintf("msgdelu_%d_a", time.Now().UnixNano()%100000000))
	u2 := createUser(t, gdb, fmt.Sprintf("msgdelu_%d_b", time.Now().UnixNano()%100000000))

	if _, err := svc.Send(ctx, u1, u2, "未读消息"); err != nil {
		t.Fatal(err)
	}
	if err := svc.DeleteConversation(ctx, u2, u1); err != nil {
		t.Fatal(err)
	}
	n, err := svc.UnreadCount(ctx, u2)
	if err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Errorf("删除会话后未读 = %d, want 0", n)
	}
}
