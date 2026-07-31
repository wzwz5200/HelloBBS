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

func TestToggleLike(t *testing.T) {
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
	uname := fmt.Sprintf("liker_%d", time.Now().UnixNano()%100000000)
	uid := createUser(t, gdb, uname, "user")

	thread, err := svc.CreateThread(ctx, CreateThreadParams{
		BoardSlug: "general", AuthorID: uid, Title: "点赞测试", Content: "正文",
	})
	if err != nil {
		t.Fatal(err)
	}
	post, err := svc.CreatePost(ctx, thread.ID, uid, 0, "回复")
	if err != nil {
		t.Fatal(err)
	}

	liked, count, err := svc.ToggleLike(ctx, uid, "thread", thread.ID)
	if err != nil {
		t.Fatalf("ToggleLike(thread) error = %v", err)
	}
	if !liked || count != 1 {
		t.Errorf("首次点赞: liked=%v count=%d, want true/1", liked, count)
	}
	liked, count, err = svc.ToggleLike(ctx, uid, "thread", thread.ID)
	if err != nil {
		t.Fatal(err)
	}
	if liked || count != 0 {
		t.Errorf("取消点赞: liked=%v count=%d, want false/0", liked, count)
	}

	_, count, err = svc.ToggleLike(ctx, uid, "post", post.ID)
	if err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Errorf("回复点赞数 = %d, want 1", count)
	}
}
