//go:build integration

package user

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"mime/multipart"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/gofiber/fiber/v3"

	"bbs/internal/auth"
	"bbs/internal/config"
	"bbs/internal/database"
	"bbs/internal/middleware"
)

func pngBytes(t *testing.T) []byte {
	t.Helper()
	var buf bytes.Buffer
	img := image.NewRGBA(image.Rect(0, 0, 10, 10))
	drawColor := color.RGBA{R: 1, G: 2, B: 3, A: 255}
	for x := 0; x < 10; x++ {
		for y := 0; y < 10; y++ {
			img.Set(x, y, drawColor)
		}
	}
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestAvatarUploadAndProfile(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("未设置 TEST_DATABASE_URL")
	}
	uploadDir := t.TempDir()
	cfg := &config.Config{UploadDir: uploadDir}
	db, err := database.Open(dsn)
	if err != nil {
		t.Fatal(err)
	}
	svc := NewService(db, cfg)

	uid, err := svc.CreateTestUser(fmt.Sprintf("dave_%d", time.Now().UnixNano()%100000000))
	if err != nil {
		t.Fatal(err)
	}

	var body bytes.Buffer
	w := multipart.NewWriter(&body)
	fw, _ := w.CreateFormFile("file", "avatar.png")
	_, _ = fw.Write(pngBytes(t))
	_ = w.Close()

	app := fiber.New()
	app.Use(middleware.AuthRequired("test-secret"))
	h := NewHandler(svc)
	app.Post("/avatar", h.UploadAvatar)
	token, _ := auth.GenerateAccessToken(uid, "user", "test-secret", time.Hour)
	req := httptest.NewRequest("POST", "/avatar", &body)
	req.Header.Set("Content-Type", w.FormDataContentType())
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != fiber.StatusOK {
		t.Fatalf("上传状态 = %d, want 200", resp.StatusCode)
	}

	matches, _ := filepath.Glob(filepath.Join(uploadDir, "avatars", "*"))
	if len(matches) != 1 {
		t.Fatalf("头像文件数量 = %d, want 1", len(matches))
	}

	bio := "新签名"
	if _, err := svc.UpdateProfile(context.Background(), uid, UpdateProfileParams{Bio: &bio}); err != nil {
		t.Fatalf("UpdateProfile() error = %v", err)
	}
	user, err := svc.GetProfile(context.Background(), uid)
	if err != nil {
		t.Fatal(err)
	}
	if user.Bio != "新签名" || user.AvatarURL == "" {
		t.Errorf("资料更新异常: bio=%q avatar=%q", user.Bio, user.AvatarURL)
	}
}
