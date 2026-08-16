//go:build integration

package attachment

import (
	"bytes"
	"context"
	"fmt"
	"mime/multipart"
	"os"
	"strconv"
	"testing"
	"time"

	"gorm.io/gorm"

	"bbs/internal/config"
	"bbs/internal/database"
	"bbs/internal/model"
	"bbs/internal/storage"
)

func testService(t *testing.T) (*Service, *gorm.DB) {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("未设置 TEST_DATABASE_URL")
	}
	db, err := database.Open(dsn)
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	cfg := &config.Config{AttachmentMaxSizeMB: 20, AttachmentMaxFiles: 9, AttachmentMaxPerContent: 20}
	return NewService(db, storage.NewLocal(t.TempDir()), cfg), db
}

type mockFile struct{ *bytes.Reader }

func newMockFile(data string) *mockFile { return &mockFile{bytes.NewReader([]byte(data))} }

func (m *mockFile) Close() error { return nil }

func makeFile(t *testing.T, name, content string) FileInput {
	t.Helper()
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	fw, _ := w.CreateFormFile("files", name)
	_, _ = fw.Write([]byte(content))
	_ = w.Close()
	return FileInput{
		Header: &multipart.FileHeader{Filename: name, Size: int64(len(content))},
		File:   newMockFile(content),
	}
}

func createUser(t *testing.T, db *gorm.DB) int64 {
	t.Helper()
	ts := time.Now().UnixNano() % 100000000
	u := &model.User{
		Username: fmt.Sprintf("att%d", ts), Email: fmt.Sprintf("att%d@example.com", ts),
		PasswordHash: "x", Role: "user", Status: "normal",
	}
	if err := db.Create(u).Error; err != nil {
		t.Fatalf("create user: %v", err)
	}
	return u.ID
}

func TestUploadCreatesPendingAttachment(t *testing.T) {
	svc, db := testService(t)
	uid := createUser(t, db)
	dtos, err := svc.Upload(context.Background(), uid, []FileInput{makeFile(t, "a.txt", "hello")})
	if err != nil {
		t.Fatalf("Upload() error = %v", err)
	}
	if len(dtos) != 1 {
		t.Fatalf("len = %d, want 1", len(dtos))
	}
	if dtos[0].Status != "pending" || dtos[0].Kind != "file" {
		t.Errorf("DTO = %+v, want pending/file", dtos[0])
	}
	if dtos[0].URL != "/api/v2/attachments/"+strconv.FormatInt(dtos[0].ID, 10)+"/file" {
		t.Errorf("URL = %q", dtos[0].URL)
	}
}

func TestListAllAdmin(t *testing.T) {
	svc, db := testService(t)
	uid := createUser(t, db)
	if _, err := svc.Upload(context.Background(), uid, []FileInput{makeFile(t, "admin.txt", "admin")}); err != nil {
		t.Fatal(err)
	}
	items, total, err := svc.ListAll(context.Background(), "", 0, 1, 20)
	if err != nil {
		t.Fatal(err)
	}
	if total < 1 || len(items) == 0 {
		t.Fatalf("管理列表为空: total=%d", total)
	}
	if items[0].UploaderName == "" {
		t.Error("管理列表应包含上传者用户名")
	}
}
