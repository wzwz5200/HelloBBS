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

func TestAdminLists(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("未设置 TEST_DATABASE_URL")
	}
	gdb, err := database.Open(dsn)
	if err != nil {
		t.Fatal(err)
	}
	svc := NewService(NewRepo(gdb))
	fsvc := forum.NewService(forum.NewRepo(gdb))
	ctx := context.Background()
	uid := createUser(t, gdb, fmt.Sprintf("admlist_%d", time.Now().UnixNano()%100000000), "user")
	thread, err := fsvc.CreateThread(ctx, forum.CreateThreadParams{
		BoardSlug: "general", AuthorID: uid, Title: "管理列表测试帖", Content: "正文",
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := fsvc.CreatePost(ctx, thread.ID, uid, 0, "管理列表测试回复"); err != nil {
		t.Fatal(err)
	}

	users, total, err := svc.ListUsers(ctx, "", 1, 20)
	if err != nil {
		t.Fatalf("ListUsers() error = %v", err)
	}
	foundUser := false
	for _, u := range users {
		if u.ID == uid {
			foundUser = true
			break
		}
	}
	if total < 1 || !foundUser {
		t.Errorf("用户列表异常: total=%d found=%v", total, foundUser)
	}

	threads, total, err := svc.ListThreads(ctx, "", 1, 20)
	if err != nil {
		t.Fatalf("ListThreads() error = %v", err)
	}
	foundThread := false
	for _, th := range threads {
		if th.ID == thread.ID {
			foundThread = true
			break
		}
	}
	if total < 1 || !foundThread {
		t.Errorf("帖子列表异常: total=%d found=%v", total, foundThread)
	}

	posts, total, err := svc.ListPosts(ctx, "", 1, 20)
	if err != nil {
		t.Fatalf("ListPosts() error = %v", err)
	}
	if total < 1 || len(posts) == 0 {
		t.Errorf("回复列表异常: total=%d len=%d", total, len(posts))
	}

	boards, total, err := svc.ListBoards(ctx, 1, 20)
	if err != nil {
		t.Fatalf("ListBoards() error = %v", err)
	}
	if total < 1 || len(boards) == 0 {
		t.Errorf("版块列表异常: total=%d len=%d", total, len(boards))
	}
}

func TestAdminStats(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("未设置 TEST_DATABASE_URL")
	}
	gdb, err := database.Open(dsn)
	if err != nil {
		t.Fatal(err)
	}
	svc := NewService(NewRepo(gdb))
	fsvc := forum.NewService(forum.NewRepo(gdb))
	ctx := context.Background()

	before, err := svc.Stats(ctx)
	if err != nil {
		t.Fatalf("Stats() error = %v", err)
	}
	uid := createUser(t, gdb, fmt.Sprintf("admstat_%d", time.Now().UnixNano()%100000000), "user")
	thread, err := fsvc.CreateThread(ctx, forum.CreateThreadParams{
		BoardSlug: "general", AuthorID: uid, Title: "统计测试帖", Content: "正文",
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := fsvc.CreatePost(ctx, thread.ID, uid, 0, "统计测试回复"); err != nil {
		t.Fatal(err)
	}

	after, err := svc.Stats(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if after.Users < before.Users+1 {
		t.Errorf("users 统计异常: before=%d after=%d", before.Users, after.Users)
	}
	if after.Threads < before.Threads+1 {
		t.Errorf("threads 统计异常: before=%d after=%d", before.Threads, after.Threads)
	}
	if after.Posts < before.Posts+1 {
		t.Errorf("posts 统计异常: before=%d after=%d", before.Posts, after.Posts)
	}
	if after.Boards < before.Boards {
		t.Errorf("boards 统计异常: before=%d after=%d", before.Boards, after.Boards)
	}
}
