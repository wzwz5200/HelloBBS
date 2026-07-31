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

func TestUpdateAndDeleteThread(t *testing.T) {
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
	uname := fmt.Sprintf("mgr_%d", time.Now().UnixNano()%100000000)
	uid := createUser(t, gdb, uname, "user")
	other := createUser(t, gdb, uname+"_o", "user")

	thread, err := svc.CreateThread(ctx, CreateThreadParams{
		BoardSlug: "general", AuthorID: uid, Title: "管理测试帖", Content: "正文",
	})
	if err != nil {
		t.Fatal(err)
	}

	updated, err := svc.UpdateThread(ctx, thread.ID, uid, "新标题", "新内容")
	if err != nil {
		t.Fatalf("UpdateThread() error = %v", err)
	}
	if updated.Title != "新标题" || updated.Content != "新内容" {
		t.Errorf("更新结果异常: %+v", updated)
	}

	if _, err := svc.UpdateThread(ctx, thread.ID, other, "x", "y"); err == nil {
		t.Error("他人不能编辑帖子")
	}

	if err := svc.DeleteThread(ctx, thread.ID, other); err == nil {
		t.Error("他人不能删除帖子")
	}
	if err := svc.DeleteThread(ctx, thread.ID, uid); err != nil {
		t.Fatalf("DeleteThread() error = %v", err)
	}
	if _, err := svc.ThreadDetail(ctx, thread.ID, 0); err == nil {
		t.Error("删除后详情应 404")
	}
}
