//go:build integration

package server

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"bbs/internal/auth"
	"bbs/internal/database"
	"bbs/internal/model"
)

func createRoleUser(t *testing.T, role string) (int64, string) {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	gdb, err := database.Open(dsn)
	if err != nil {
		t.Fatal(err)
	}
	uname := fmt.Sprintf("api_%s_%d", role, time.Now().UnixNano()%100000000)
	hash, _ := auth.HashPassword("Password123")
	u := &model.User{Username: uname, Email: uname + "@example.com", PasswordHash: hash, Role: role, Status: "normal"}
	if err := gdb.Create(u).Error; err != nil {
		t.Fatal(err)
	}
	token, _ := auth.GenerateAccessToken(u.ID, role, "e2e-secret", time.Hour)
	return u.ID, token
}

func bodyReader(s string) *bytes.Reader {
	return bytes.NewReader([]byte(s))
}

func extractThreadID(t *testing.T, resp *http.Response) int64 {
	t.Helper()
	body, _ := io.ReadAll(resp.Body)
	var env struct {
		Data struct {
			ID int64 `json:"id"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &env); err != nil || env.Data.ID == 0 {
		t.Fatalf("解析帖子 ID 失败: %s (err=%v)", body, err)
	}
	return env.Data.ID
}

func TestForumE2E(t *testing.T) {
	app := e2eApp(t)
	_, userToken := createRoleUser(t, "user")
	_, adminToken := createRoleUser(t, "admin")

	req := httptest.NewRequest(http.MethodGet, "/api/v1/boards", nil)
	resp, _ := app.Test(req)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("版块列表状态 = %d", resp.StatusCode)
	}
	resp.Body.Close()

	body := `{"board_slug":"general","title":"端到端帖子","content":"正文内容"}`
	req = httptest.NewRequest(http.MethodPost, "/api/v1/threads", bodyReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+userToken)
	resp, _ = app.Test(req)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("发帖状态 = %d", resp.StatusCode)
	}
	threadID := extractThreadID(t, resp)
	resp.Body.Close()

	body = `{"content":"回复内容"}`
	req = httptest.NewRequest(http.MethodPost, fmt.Sprintf("/api/v1/threads/%d/posts", threadID), bodyReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+userToken)
	resp, _ = app.Test(req)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("回复状态 = %d", resp.StatusCode)
	}
	resp.Body.Close()

	req = httptest.NewRequest(http.MethodPost, fmt.Sprintf("/api/v1/admin/threads/%d/sticky", threadID), bodyReader(`{"value":true}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+adminToken)
	resp, _ = app.Test(req)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("置顶状态 = %d", resp.StatusCode)
	}
	resp.Body.Close()

	req = httptest.NewRequest(http.MethodPost, "/api/v1/admin/boards", bodyReader(`{"name":"x","slug":"x123456"}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+userToken)
	resp, _ = app.Test(req)
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("普通用户建版块状态 = %d, want 403", resp.StatusCode)
	}
	resp.Body.Close()
}
