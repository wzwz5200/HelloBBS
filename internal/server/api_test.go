//go:build integration

package server

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/gofiber/fiber/v3"

	"bbs/internal/config"
	"bbs/internal/database"
	"bbs/internal/redisx"
	"bbs/internal/task"
)

func e2eApp(t *testing.T) *fiber.App {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	raddr := os.Getenv("TEST_REDIS_ADDR")
	if dsn == "" || raddr == "" {
		t.Skip("未设置 TEST_DATABASE_URL / TEST_REDIS_ADDR")
	}
	db, err := database.Open(dsn)
	if err != nil {
		t.Fatal(err)
	}
	rdb := redisx.NewClient(raddr, "", 0)
	cfg := &config.Config{
		AllowedOrigins:  "*",
		JWTSecret:       "e2e-secret",
		UploadDir:       t.TempDir(),
		AppBaseURL:      "http://localhost:8080",
		AccessTokenTTL:  15 * 60 * 1e9,
		RefreshTokenTTL: 30 * 24 * 3600 * 1e9,
		CaptchaEnabled:  false,
	}
	return New(cfg, Dependencies{
		DB: db, RDB: rdb, Tasks: task.NewClient(raddr, "", 0),
	}, slog.New(slog.NewTextHandler(io.Discard, nil)))
}

func postJSON(t *testing.T, app *fiber.App, path, token string, body any) (int, map[string]any) {
	t.Helper()
	b, _ := json.Marshal(body)
	req := httptest.NewRequest(http.MethodPost, path, bytes.NewReader(b))
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var m map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&m)
	return resp.StatusCode, m
}

func TestE2E(t *testing.T) {
	app := e2eApp(t)
	uname := fmt.Sprintf("e2e_%d", os.Getpid())

	code, m := postJSON(t, app, "/api/v1/auth/register", "", map[string]string{
		"username": uname, "email": uname + "@example.com", "password": "Password123",
	})
	if code != http.StatusCreated {
		t.Fatalf("注册状态 = %d, body = %v", code, m)
	}

	code, m = postJSON(t, app, "/api/v1/auth/login", "", map[string]string{
		"username_or_email": uname, "password": "Password123",
	})
	if code != http.StatusOK {
		t.Fatalf("登录状态 = %d, body = %v", code, m)
	}
	data, _ := m["data"].(map[string]any)
	access, _ := data["access_token"].(string)
	refresh, _ := data["refresh_token"].(string)
	if access == "" || refresh == "" {
		t.Fatalf("登录未返回令牌: %v", m)
	}

	code, m = postJSON(t, app, "/api/v1/auth/refresh", "", map[string]string{"refresh_token": refresh})
	if code != http.StatusOK {
		t.Fatalf("刷新状态 = %d, body = %v", code, m)
	}

	req := httptest.NewRequest(http.MethodGet, "/api/v1/users/me", nil)
	req.Header.Set("Authorization", "Bearer "+access)
	resp, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("me 状态 = %d", resp.StatusCode)
	}
	body, _ := io.ReadAll(resp.Body)
	if !strings.Contains(string(body), uname) {
		t.Errorf("me 响应缺少用户名: %s", body)
	}
}
