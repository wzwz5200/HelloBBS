//go:build integration

package server

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestAdminE2E(t *testing.T) {
	app := e2eApp(t)
	uid, userToken := createRoleUser(t, "user")
	_, adminToken := createRoleUser(t, "admin")

	req := httptest.NewRequest(http.MethodPost, "/api/v1/reports", bodyReader(`{"target_type":"thread","target_id":1,"reason":"疑似广告内容"}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+userToken)
	resp, _ := app.Test(req)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("举报状态 = %d", resp.StatusCode)
	}
	resp.Body.Close()

	req = httptest.NewRequest(http.MethodGet, "/api/v1/admin/reports?status=pending", nil)
	req.Header.Set("Authorization", "Bearer "+adminToken)
	resp, _ = app.Test(req)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("举报列表状态 = %d", resp.StatusCode)
	}
	resp.Body.Close()

	req = httptest.NewRequest(http.MethodGet, "/api/v1/admin/sensitive-words", nil)
	req.Header.Set("Authorization", "Bearer "+userToken)
	resp, _ = app.Test(req)
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("普通用户访问敏感词 = %d, want 403", resp.StatusCode)
	}
	resp.Body.Close()

	req = httptest.NewRequest(http.MethodPost, "/api/v1/admin/users/"+itoa(uid)+"/ban", bodyReader(`{"reason":"测试"}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+adminToken)
	resp, _ = app.Test(req)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("封禁状态 = %d", resp.StatusCode)
	}
	resp.Body.Close()
}
