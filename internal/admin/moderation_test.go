//go:build integration

package admin

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"bbs/internal/database"
	"bbs/internal/forum"
)

func TestModerationActions(t *testing.T) {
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
	uid := createUser(t, gdb, fmt.Sprintf("mod_%d", time.Now().UnixNano()%100000000), "user")
	adminID := createUser(t, gdb, fmt.Sprintf("mgr_%d", time.Now().UnixNano()%100000000), "admin")

	fsvc := forum.NewService(forum.NewRepo(gdb))
	thread, err := fsvc.CreateThread(ctx, forum.CreateThreadParams{
		BoardSlug: "general", AuthorID: uid, Title: "待管理帖", Content: "正文",
	})
	if err != nil {
		t.Fatal(err)
	}
	post, err := fsvc.CreatePost(ctx, thread.ID, uid, 0, "待删除回复")
	if err != nil {
		t.Fatal(err)
	}

	if err := svc.DeleteThread(ctx, thread.ID, adminID, "违规"); err != nil {
		t.Fatalf("DeleteThread() error = %v", err)
	}
	if err := svc.DeletePost(ctx, post.ID, adminID, "违规"); err != nil {
		t.Fatalf("DeletePost() error = %v", err)
	}
	if err := svc.MoveThreadBySlug(ctx, thread.ID, "tech", adminID, "移版块"); err != nil {
		t.Fatalf("MoveThread() error = %v", err)
	}
	words, err := svc.ListSensitiveWords(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(words) < 4 {
		t.Errorf("敏感词数量 = %d, want >= 4(seed)", len(words))
	}
}
