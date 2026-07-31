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

func TestCreatePostWithParent(t *testing.T) {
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
	uname := fmt.Sprintf("poster_%d", time.Now().UnixNano()%100000000)
	uid := createUser(t, gdb, uname, "user")

	thread, err := svc.CreateThread(ctx, CreateThreadParams{
		BoardSlug: "general", AuthorID: uid, Title: "回复测试", Content: "正文",
	})
	if err != nil {
		t.Fatal(err)
	}

	post1, err := svc.CreatePost(ctx, thread.ID, uid, 0, "一楼回复")
	if err != nil {
		t.Fatalf("CreatePost() error = %v", err)
	}
	post2, err := svc.CreatePost(ctx, thread.ID, uid, post1.ID, "楼中楼回复")
	if err != nil {
		t.Fatalf("CreatePost(parent) error = %v", err)
	}
	if post2.ParentID == nil || *post2.ParentID != post1.ID {
		t.Errorf("楼中楼 parent_id 异常: %+v", post2)
	}

	detail, err := svc.ThreadDetail(ctx, thread.ID, 0)
	if err != nil {
		t.Fatal(err)
	}
	if detail.ReplyCount != 2 {
		t.Errorf("reply_count = %d, want 2", detail.ReplyCount)
	}

	items, total, err := svc.ListPosts(ctx, thread.ID, 1, 20)
	if err != nil {
		t.Fatal(err)
	}
	if total != 2 || len(items) != 2 {
		t.Errorf("回复列表 total=%d len=%d", total, len(items))
	}

	if err := svc.DeletePost(ctx, post2.ID, uid); err != nil {
		t.Fatalf("DeletePost() error = %v", err)
	}
	if _, _, err := svc.ListPosts(ctx, thread.ID, 1, 20); err != nil {
		t.Fatal(err)
	}
}
