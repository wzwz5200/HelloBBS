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

func TestToggleFavorite(t *testing.T) {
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
	uname := fmt.Sprintf("favor_%d", time.Now().UnixNano()%100000000)
	uid := createUser(t, gdb, uname, "user")

	thread, err := svc.CreateThread(ctx, CreateThreadParams{
		BoardSlug: "general", AuthorID: uid, Title: "收藏测试", Content: "正文",
	})
	if err != nil {
		t.Fatal(err)
	}

	favorited, err := svc.ToggleFavorite(ctx, uid, thread.ID)
	if err != nil {
		t.Fatalf("ToggleFavorite() error = %v", err)
	}
	if !favorited {
		t.Error("首次收藏应为 true")
	}
	favorited, err = svc.ToggleFavorite(ctx, uid, thread.ID)
	if err != nil {
		t.Fatal(err)
	}
	if favorited {
		t.Error("再次切换应取消收藏")
	}

	_, err = svc.ToggleFavorite(ctx, uid, thread.ID)
	if err != nil {
		t.Fatal(err)
	}
	items, total, err := svc.MyFavorites(ctx, uid, 1, 20)
	if err != nil {
		t.Fatal(err)
	}
	if total != 1 || len(items) != 1 || items[0].ID != thread.ID {
		t.Errorf("我的收藏异常: total=%d len=%d", total, len(items))
	}
}
