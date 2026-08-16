//go:build integration

package forum

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"gorm.io/gorm"

	"bbs/internal/attachment"
	"bbs/internal/config"
	"bbs/internal/database"
	"bbs/internal/model"
	"bbs/internal/points"
	"bbs/internal/poll"
	"bbs/internal/resource"
	"bbs/internal/storage"
)

func TestDeleteThreadCleansPollAndResource(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("未设置 TEST_DATABASE_URL")
	}
	db, err := database.Open(dsn)
	if err != nil {
		t.Fatal(err)
	}
	cfg := &config.Config{AttachmentMaxSizeMB: 20, AttachmentMaxFiles: 9, AttachmentMaxPerContent: 20}
	attachSvc := attachment.NewService(db, storage.NewLocal(t.TempDir()), cfg)
	pointsSvc := points.NewService(db)
	pollSvc := poll.NewService(db)
	resourceSvc := resource.NewService(db, pointsSvc)
	svc := NewService(NewRepo(db), attachSvc, pointsSvc, pollSvc, resourceSvc)
	uid := createCleanupUser(t, db)

	pollThread, err := svc.CreatePollThread(context.Background(), CreatePollParams{
		BoardSlug: "general", AuthorID: uid, Title: "清理投票", Content: "正文", Options: []string{"A", "B"},
	})
	if err != nil {
		t.Fatal(err)
	}
	resThread, err := svc.CreateThread(context.Background(), CreateThreadParams{
		BoardSlug: "general", AuthorID: uid, Title: "清理资源", Content: "正文",
		Resource: &resource.ResourceInput{Type: "text", Price: 10, TextContent: "secret"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.DeleteThread(context.Background(), pollThread.ID, uid); err != nil {
		t.Fatal(err)
	}
	if err := svc.DeleteThread(context.Background(), resThread.ID, uid); err != nil {
		t.Fatal(err)
	}
	var polls int64
	if err := db.Model(&model.Poll{}).Where("thread_id = ?", pollThread.ID).Count(&polls).Error; err != nil {
		t.Fatal(err)
	}
	if polls != 0 {
		t.Errorf("删除帖子后 polls 残留: %d", polls)
	}
	var resources int64
	if err := db.Model(&model.ThreadResource{}).Where("thread_id = ?", resThread.ID).Count(&resources).Error; err != nil {
		t.Fatal(err)
	}
	if resources != 0 {
		t.Errorf("删除帖子后 thread_resources 残留: %d", resources)
	}
}

func TestDeletePollThread(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("未设置 TEST_DATABASE_URL")
	}
	db, err := database.Open(dsn)
	if err != nil {
		t.Fatal(err)
	}
	pointsSvc := points.NewService(db)
	pollSvc := poll.NewService(db)
	resourceSvc := resource.NewService(db, pointsSvc)
	svc := NewService(NewRepo(db), nil, pointsSvc, pollSvc, resourceSvc)
	uid := createCleanupUser(t, db)
	thread, err := svc.CreatePollThread(context.Background(), CreatePollParams{
		BoardSlug: "general", AuthorID: uid, Title: "删除投票", Content: "正文", Options: []string{"A", "B"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.DeletePollThread(context.Background(), thread.ID, uid, "user"); err != nil {
		t.Fatal(err)
	}
	var polls int64
	if err := db.Model(&model.Poll{}).Where("thread_id = ?", thread.ID).Count(&polls).Error; err != nil {
		t.Fatal(err)
	}
	if polls != 0 {
		t.Errorf("删除投票后 polls 残留: %d", polls)
	}
}

func createCleanupUser(t *testing.T, db *gorm.DB) int64 {
	t.Helper()
	ts := time.Now().UnixNano() % 100000000
	u := &model.User{
		Username: fmt.Sprintf("cln%d", ts), Email: fmt.Sprintf("cln%d@example.com", ts),
		PasswordHash: "x", Role: "user", Status: "normal",
	}
	if err := db.Create(u).Error; err != nil {
		t.Fatal(err)
	}
	return u.ID
}
