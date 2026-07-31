//go:build integration

package forum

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

func createUser(t *testing.T, db *gorm.DB, username, role string) int64 {
	t.Helper()
	hash, _ := auth.HashPassword("Password123")
	u := &model.User{Username: username, Email: username + "@example.com", PasswordHash: hash, Role: role, Status: "normal"}
	if err := db.Create(u).Error; err != nil {
		t.Fatalf("创建用户失败: %v", err)
	}
	return u.ID
}

func TestCreateAndListThreads(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("未设置 TEST_DATABASE_URL")
	}
	gdb, err := database.Open(dsn)
	if err != nil {
		t.Fatal(err)
	}
	repo := NewRepo(gdb)
	svc := NewService(repo)
	ctx := context.Background()
	uname := fmt.Sprintf("tuser_%d", time.Now().UnixNano()%100000000)
	uid := createUser(t, gdb, uname, "user")

	thread, err := svc.CreateThread(ctx, CreateThreadParams{
		BoardSlug: "general", AuthorID: uid, Title: "第一帖", Content: "内容内容",
	})
	if err != nil {
		t.Fatalf("CreateThread() error = %v", err)
	}
	if thread.ID == 0 || thread.ReplyCount != 0 || thread.LikeCount != 0 {
		t.Errorf("创建结果异常: %+v", thread)
	}

	list, total, err := svc.ListThreads(ctx, ThreadQuery{BoardSlug: "general", Page: 1, PageSize: 10})
	if err != nil {
		t.Fatalf("ListThreads() error = %v", err)
	}
	if total < 1 || len(list) == 0 {
		t.Errorf("列表为空: total=%d", total)
	}

	detail, err := svc.ThreadDetail(ctx, thread.ID, 0)
	if err != nil {
		t.Fatalf("ThreadDetail() error = %v", err)
	}
	if detail.ViewCount != 1 {
		t.Errorf("浏览量 = %d, want 1(详情已自增)", detail.ViewCount)
	}
}
