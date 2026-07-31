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

func TestBoardAdminAndSticky(t *testing.T) {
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
	uname := fmt.Sprintf("adm_%d", time.Now().UnixNano()%100000000)
	adminID := createUser(t, gdb, uname, "admin")

	slug := fmt.Sprintf("newb_%d", time.Now().UnixNano()%100000000)
	board, err := svc.CreateBoard(ctx, CreateBoardParams{Name: "新版块", Slug: slug})
	if err != nil {
		t.Fatalf("CreateBoard() error = %v", err)
	}
	if board.ID == 0 {
		t.Error("建版块失败")
	}

	thread, err := svc.CreateThread(ctx, CreateThreadParams{
		BoardSlug: "general", AuthorID: adminID, Title: "置顶测试", Content: "正文",
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.SetThreadSticky(ctx, thread.ID, true); err != nil {
		t.Fatalf("SetThreadSticky error = %v", err)
	}
	if err := svc.SetThreadEssence(ctx, thread.ID, true); err != nil {
		t.Fatalf("SetThreadEssence error = %v", err)
	}
	detail, err := svc.ThreadDetail(ctx, thread.ID, 0)
	if err != nil {
		t.Fatal(err)
	}
	if !detail.IsSticky || !detail.IsEssence {
		t.Errorf("置顶/精华未生效: %+v", detail)
	}
}
