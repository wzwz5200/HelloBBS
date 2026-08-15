//go:build integration

package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/gofiber/fiber/v3"

	"bbs/internal/database"
	"bbs/internal/model"
)

func getJSONWithToken(t *testing.T, app *fiber.App, path, token string) (int, map[string]any) {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, path, nil)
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

func deleteWithToken(t *testing.T, app *fiber.App, path, token string) (int, map[string]any) {
	t.Helper()
	req := httptest.NewRequest(http.MethodDelete, path, nil)
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var m map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&m)
	return resp.StatusCode, m
}

func TestContractV2EndpointsE2E(t *testing.T) {
	app := e2eApp(t)
	uname := fmt.Sprintf("v2_%d", os.Getpid())

	code, m := postJSON(t, app, "/api/v1/auth/register", "", map[string]string{
		"username": uname, "email": uname + "@example.com", "password": "Password123",
	})
	if code != http.StatusCreated {
		t.Fatalf("注册状态 = %d, body = %v", code, m)
	}
	uid := int64(m["data"].(map[string]any)["id"].(float64))

	code, m = postJSON(t, app, "/api/v1/auth/login", "", map[string]string{
		"username_or_email": uname, "password": "Password123",
	})
	if code != http.StatusOK {
		t.Fatalf("登录状态 = %d", code)
	}
	token := m["data"].(map[string]any)["access_token"].(string)

	code, m = postJSON(t, app, "/api/v1/auth/change-password", token, map[string]string{
		"old_password": "Password123", "new_password": "NewPass1234",
	})
	if code != http.StatusOK {
		t.Fatalf("修改密码状态 = %d, body = %v", code, m)
	}
	code, _ = postJSON(t, app, "/api/v1/auth/login", "", map[string]string{
		"username_or_email": uname, "password": "Password123",
	})
	if code != http.StatusUnauthorized {
		t.Errorf("旧密码登录状态 = %d, want 401", code)
	}
	code, m = postJSON(t, app, "/api/v1/auth/login", "", map[string]string{
		"username_or_email": uname, "password": "NewPass1234",
	})
	if code != http.StatusOK {
		t.Fatalf("新密码登录状态 = %d", code)
	}
	token = m["data"].(map[string]any)["access_token"].(string)

	code, _ = postJSON(t, app, "/api/v1/auth/resend-verification", "", map[string]string{
		"email": uname + "@example.com",
	})
	if code != http.StatusOK {
		t.Errorf("重发验证邮件状态 = %d, want 200", code)
	}

	code, m = getJSONWithToken(t, app, "/api/v1/users/"+itoa(uid), token)
	if code != http.StatusOK {
		t.Fatalf("公开主页状态 = %d", code)
	}
	if !strings.Contains(fmt.Sprintf("%v", m["data"]), uname) {
		t.Errorf("公开主页缺少用户名: %v", m["data"])
	}
	code, _ = getJSONWithToken(t, app, "/api/v1/users/"+itoa(uid)+"/threads", token)
	if code != http.StatusOK {
		t.Errorf("用户帖子列表状态 = %d, want 200", code)
	}
	code, _ = getJSONWithToken(t, app, "/api/v1/users/"+itoa(uid)+"/posts", token)
	if code != http.StatusOK {
		t.Errorf("用户回复列表状态 = %d, want 200", code)
	}

	code, m = postJSON(t, app, "/api/v1/threads", token, map[string]string{
		"board_slug": "general", "title": "契约测试帖", "content": "契约测试正文",
	})
	if code != http.StatusCreated {
		t.Fatalf("发帖状态 = %d, body = %v", code, m)
	}
	threadID := int64(m["data"].(map[string]any)["id"].(float64))

	code, m = postJSON(t, app, "/api/v1/threads/"+itoa(threadID)+"/posts", token, map[string]string{
		"content": "可编辑回复",
	})
	if code != http.StatusCreated {
		t.Fatalf("回复状态 = %d", code)
	}
	postID := int64(m["data"].(map[string]any)["id"].(float64))

	req := httptest.NewRequest(http.MethodPatch, "/api/v1/posts/"+itoa(postID), bodyReader(`{"content":"编辑后的回复"}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Errorf("回复编辑状态 = %d, want 200", resp.StatusCode)
	}

	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn != "" {
		db, err := database.Open(dsn)
		if err != nil {
			t.Fatal(err)
		}
		if err := db.Create(&model.Notification{
			RecipientID: uid, Type: "reply", RefType: "thread", RefID: threadID,
		}).Error; err != nil {
			t.Fatal(err)
		}
	}
	code, m = getJSONWithToken(t, app, "/api/v1/users/me/notifications", token)
	if code != http.StatusOK {
		t.Fatalf("通知列表状态 = %d", code)
	}
	items := m["data"].(map[string]any)["items"].([]any)
	if len(items) == 0 {
		t.Fatal("通知列表为空,无法测试已读/删除")
	}
	notifyID := int64(items[0].(map[string]any)["id"].(float64))
	code, _ = postJSON(t, app, "/api/v1/users/me/notifications/"+itoa(notifyID)+"/read", token, nil)
	if code != http.StatusOK {
		t.Errorf("通知已读状态 = %d, want 200", code)
	}
	code, _ = deleteWithToken(t, app, "/api/v1/users/me/notifications/"+itoa(notifyID), token)
	if code != http.StatusOK {
		t.Errorf("通知删除状态 = %d, want 200", code)
	}

	otherID, otherToken := createRoleUser(t, "user")
	code, m = postJSON(t, app, "/api/v1/users/me/messages", token, map[string]any{
		"recipient_id": otherID, "content": "测试私信",
	})
	if code != http.StatusCreated {
		t.Fatalf("发私信状态 = %d, body = %v", code, m)
	}
	code, _ = deleteWithToken(t, app, "/api/v1/users/me/messages/with/"+itoa(otherID), otherToken)
	if code != http.StatusOK {
		t.Errorf("删除会话状态 = %d, want 200", code)
	}

	_, adminToken := createRoleUser(t, "admin")
	code, _ = getJSONWithToken(t, app, "/api/v1/admin/stats", adminToken)
	if code != http.StatusOK {
		t.Errorf("管理统计状态 = %d, want 200", code)
	}
	code, _ = getJSONWithToken(t, app, "/api/v1/admin/users", adminToken)
	if code != http.StatusOK {
		t.Errorf("管理用户列表状态 = %d, want 200", code)
	}
	code, _ = getJSONWithToken(t, app, "/api/v1/admin/threads", adminToken)
	if code != http.StatusOK {
		t.Errorf("管理帖子列表状态 = %d, want 200", code)
	}
	code, _ = getJSONWithToken(t, app, "/api/v1/admin/posts", adminToken)
	if code != http.StatusOK {
		t.Errorf("管理回复列表状态 = %d, want 200", code)
	}
	code, _ = getJSONWithToken(t, app, "/api/v1/admin/boards", adminToken)
	if code != http.StatusOK {
		t.Errorf("管理版块列表状态 = %d, want 200", code)
	}
}
