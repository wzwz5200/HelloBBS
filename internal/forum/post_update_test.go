//go:build integration

package forum

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"bbs/internal/database"
)

func TestUpdatePostByAuthor(t *testing.T) {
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
	uname := fmt.Sprintf("postupd_%d", time.Now().UnixNano()%100000000)
	uid := createUser(t, gdb, uname, "user")
	other := createUser(t, gdb, uname+"_other", "user")

	thread, err := svc.CreateThread(ctx, CreateThreadParams{
		BoardSlug: "general", AuthorID: uid, Title: "回复编辑测试", Content: "正文",
	})
	if err != nil {
		t.Fatal(err)
	}
	post, err := svc.CreatePost(ctx, thread.ID, uid, 0, "原始回复")
	if err != nil {
		t.Fatal(err)
	}

	updated, err := svc.UpdatePost(ctx, post.ID, uid, "编辑后的回复")
	if err != nil {
		t.Fatalf("UpdatePost() error = %v", err)
	}
	if updated.Content != "编辑后的回复" {
		t.Errorf("更新后内容 = %q, want 编辑后的回复", updated.Content)
	}

	if _, err := svc.UpdatePost(ctx, post.ID, other, "他人修改"); err == nil {
		t.Error("他人修改回复应返回错误")
	}
	if _, err := svc.UpdatePost(ctx, post.ID, uid, ""); err == nil {
		t.Error("空内容应返回错误")
	}
}
