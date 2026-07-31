//go:build integration

package forum

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"bbs/internal/database"
	"bbs/pkg/filter"
)

func TestSensitiveWordBlocked(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("未设置 TEST_DATABASE_URL")
	}
	gdb, err := database.Open(dsn)
	if err != nil {
		t.Fatal(err)
	}
	m := filter.New()
	m.Build([]string{"赌博", "诈骗"})
	svc := NewServiceWithFilter(NewRepo(gdb), nil, m)
	ctx := context.Background()
	uname := fmt.Sprintf("filt_%d", time.Now().UnixNano()%100000000)
	uid := createUser(t, gdb, uname, "user")

	if _, err := svc.CreateThread(ctx, CreateThreadParams{
		BoardSlug: "general", AuthorID: uid, Title: "正常标题", Content: "这里有赌博内容",
	}); err == nil {
		t.Error("含敏感词的发帖应被拦截")
	}
	thread, err := svc.CreateThread(ctx, CreateThreadParams{
		BoardSlug: "general", AuthorID: uid, Title: "正常帖子", Content: "完全正常",
	})
	if err != nil {
		t.Fatalf("正常发帖失败: %v", err)
	}
	if _, err := svc.CreatePost(ctx, thread.ID, uid, 0, "诈骗广告"); err == nil {
		t.Error("含敏感词的回复应被拦截")
	}
}
