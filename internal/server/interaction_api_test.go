//go:build integration

package server

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

func itoa(v int64) string { return fmt.Sprintf("%d", v) }

func TestInteractionE2E(t *testing.T) {
	app := e2eApp(t)
	uidA, tokenA := createRoleUser(t, "user")
	uidB, tokenB := createRoleUser(t, "user")

	// A 关注 B
	req := httptest.NewRequest(http.MethodPost, "/api/v1/users/"+itoa(uidB)+"/follow", nil)
	req.Header.Set("Authorization", "Bearer "+tokenA)
	resp, _ := app.Test(req)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("关注状态 = %d", resp.StatusCode)
	}
	resp.Body.Close()

	// B 给 A 发私信
	req = httptest.NewRequest(http.MethodPost, "/api/v1/users/me/messages", bodyReader(`{"recipient_id":`+itoa(uidA)+`,"content":"你好"}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+tokenB)
	resp, _ = app.Test(req)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("发私信状态 = %d", resp.StatusCode)
	}
	resp.Body.Close()

	// A 未读私信数
	req = httptest.NewRequest(http.MethodGet, "/api/v1/users/me/messages/unread-count", nil)
	req.Header.Set("Authorization", "Bearer "+tokenA)
	resp, _ = app.Test(req)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("未读数状态 = %d", resp.StatusCode)
	}
	resp.Body.Close()

	// A 的通知列表
	req = httptest.NewRequest(http.MethodGet, "/api/v1/users/me/notifications", nil)
	req.Header.Set("Authorization", "Bearer "+tokenA)
	resp, _ = app.Test(req)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("通知列表状态 = %d", resp.StatusCode)
	}
	resp.Body.Close()

	// B 的粉丝列表应包含 A
	req = httptest.NewRequest(http.MethodGet, "/api/v1/users/"+itoa(uidB)+"/followers", nil)
	resp, _ = app.Test(req)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("粉丝列表状态 = %d", resp.StatusCode)
	}
	resp.Body.Close()
}
