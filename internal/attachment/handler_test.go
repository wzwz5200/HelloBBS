//go:build integration

package attachment

import (
	"bytes"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/gofiber/fiber/v3"
	"gorm.io/gorm"

	"bbs/internal/config"
	"bbs/internal/database"
	"bbs/internal/middleware"
	"bbs/internal/model"
	"bbs/internal/storage"
)

func mustDB(t *testing.T) *gorm.DB {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("未设置 TEST_DATABASE_URL")
	}
	db, err := database.Open(dsn)
	if err != nil {
		t.Fatal(err)
	}
	return db
}

func testApp(t *testing.T, db *gorm.DB) (*fiber.App, int64) {
	t.Helper()
	cfg := &config.Config{AttachmentMaxSizeMB: 20, AttachmentMaxFiles: 9, AttachmentMaxPerContent: 20}
	svc := NewService(db, storage.NewLocal(t.TempDir()), cfg)
	h := NewHandler(svc, nil)
	u := &model.User{
		Username: fmt.Sprintf("h%d", time.Now().UnixNano()%100000000),
		Email:    fmt.Sprintf("h%d@example.com", time.Now().UnixNano()%100000000),
		PasswordHash: "x", Role: "user", Status: "normal",
	}
	if err := db.Create(u).Error; err != nil {
		t.Fatalf("create user: %v", err)
	}
	app := fiber.New()
	v2 := app.Group("/api/v2")
	v2.Post("/attachments", func(c fiber.Ctx) error {
		c.Locals(middleware.LocalsUserID, u.ID)
		return h.Upload(c)
	})
	return app, u.ID
}

func TestHandlerUpload(t *testing.T) {
	app, _ := testApp(t, mustDB(t))
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	fw, _ := w.CreateFormFile("files", "hello.txt")
	_, _ = fw.Write([]byte("hello"))
	_ = w.Close()
	req := httptest.NewRequest(http.MethodPost, "/api/v2/attachments", &buf)
	req.Header.Set("Content-Type", w.FormDataContentType())
	resp, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		body, _ := io.ReadAll(resp.Body)
		t.Fatalf("状态 = %d, body = %s", resp.StatusCode, body)
	}
}
