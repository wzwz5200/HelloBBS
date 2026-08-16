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
	"bbs/internal/storage"
)

func TestBindAttachmentsToThread(t *testing.T) {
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
	svc := NewService(NewRepo(db), attachSvc)

	uid := createForumUser(t, db)
	a := &model.Attachment{
		UploaderID: uid, OriginalName: "a.txt",
		StorageKey: fmt.Sprintf("attachments/202608/test-%d.txt", time.Now().UnixNano()%100000000),
		ContentType: "text/plain", Size: 2, Kind: "file", Status: "pending",
	}
	if err := db.Create(a).Error; err != nil {
		t.Fatal(err)
	}
	thread, err := svc.CreateThread(context.Background(), CreateThreadParams{
		BoardSlug: "general", AuthorID: uid, Title: "附件测试", Content: "正文", AttachmentIDs: []int64{a.ID},
	})
	if err != nil {
		t.Fatalf("CreateThread() error = %v", err)
	}
	if len(thread.Attachments) != 1 || thread.Attachments[0].ID != a.ID {
		t.Errorf("Attachments = %+v, want 1 个且 ID=%d", thread.Attachments, a.ID)
	}
	var saved model.Attachment
	if err := db.First(&saved, a.ID).Error; err != nil {
		t.Fatal(err)
	}
	if saved.Status != "active" || saved.TargetType != "thread" {
		t.Errorf("绑定状态 = %s/%s, want active/thread", saved.Status, saved.TargetType)
	}
}

func createForumUser(t *testing.T, db *gorm.DB) int64 {
	t.Helper()
	ts := time.Now().UnixNano() % 100000000
	u := &model.User{
		Username: fmt.Sprintf("f%d", ts), Email: fmt.Sprintf("f%d@example.com", ts),
		PasswordHash: "x", Role: "user", Status: "normal",
	}
	if err := db.Create(u).Error; err != nil {
		t.Fatalf("create user: %v", err)
	}
	return u.ID
}
