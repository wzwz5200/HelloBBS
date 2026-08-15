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

func TestUserThreadsAndPosts(t *testing.T) {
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
	uname := fmt.Sprintf("author_%d", time.Now().UnixNano()%100000000)
	uid := createUser(t, gdb, uname, "user")

	thread, err := svc.CreateThread(ctx, CreateThreadParams{
		BoardSlug: "general", AuthorID: uid, Title: "作者主页测试", Content: "正文内容",
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreatePost(ctx, thread.ID, uid, 0, "作者自己的回复"); err != nil {
		t.Fatal(err)
	}

	threads, total, err := svc.ListThreadsByAuthor(ctx, uid, 0, 1, 20)
	if err != nil {
		t.Fatalf("ListThreadsByAuthor() error = %v", err)
	}
	if total != 1 || len(threads) != 1 || threads[0].ID != thread.ID {
		t.Errorf("用户帖子列表异常: total=%d len=%d", total, len(threads))
	}

	posts, total, err := svc.ListPostsByAuthor(ctx, uid, 1, 20)
	if err != nil {
		t.Fatalf("ListPostsByAuthor() error = %v", err)
	}
	if total != 1 || len(posts) != 1 || posts[0].Content != "作者自己的回复" {
		t.Errorf("用户回复列表异常: total=%d len=%d", total, len(posts))
	}
}

func TestUserContentExcludesDeleted(t *testing.T) {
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
	uname := fmt.Sprintf("author2_%d", time.Now().UnixNano()%100000000)
	uid := createUser(t, gdb, uname, "user")

	thread, err := svc.CreateThread(ctx, CreateThreadParams{
		BoardSlug: "general", AuthorID: uid, Title: "待删除帖子", Content: "正文",
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.DeleteThread(ctx, thread.ID, uid); err != nil {
		t.Fatal(err)
	}
	threads, total, err := svc.ListThreadsByAuthor(ctx, uid, 0, 1, 20)
	if err != nil {
		t.Fatal(err)
	}
	if total != 0 || len(threads) != 0 {
		t.Errorf("软删帖子不应出现在用户主页: total=%d len=%d", total, len(threads))
	}
}
