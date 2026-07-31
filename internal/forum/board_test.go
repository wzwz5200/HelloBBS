//go:build integration

package forum

import (
	"os"
	"testing"

	"bbs/internal/database"
)

func testRepo(t *testing.T) *Repo {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("未设置 TEST_DATABASE_URL")
	}
	db, err := database.Open(dsn)
	if err != nil {
		t.Fatalf("Open db error = %v", err)
	}
	return NewRepo(db)
}

func TestListBoards(t *testing.T) {
	repo := testRepo(t)
	svc := NewService(repo)
	boards, err := svc.ListBoards()
	if err != nil {
		t.Fatalf("ListBoards() error = %v", err)
	}
	if len(boards) < 4 {
		t.Errorf("版块数量 = %d, want >= 4(seed)", len(boards))
	}
	found := false
	for _, b := range boards {
		if b.Slug == "general" {
			found = true
			break
		}
	}
	if !found {
		t.Error("列表中应包含 general 版块(seed)")
	}
}

func TestBoardBySlugNotFound(t *testing.T) {
	svc := NewService(testRepo(t))
	if _, err := svc.BoardBySlug("no-such-board"); err == nil {
		t.Error("不存在的版块应报错")
	}
}
