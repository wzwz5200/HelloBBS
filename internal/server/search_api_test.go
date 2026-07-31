//go:build integration

package server

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestSearchE2E(t *testing.T) {
	app := e2eApp(t)
	// 短关键词 → 400
	req := httptest.NewRequest(http.MethodGet, "/api/v1/search?q=%E5%AD%97", nil)
	resp, _ := app.Test(req)
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("短关键词状态 = %d, want 400", resp.StatusCode)
	}
	resp.Body.Close()

	// 正常搜索(结果可为空,接口可用即可)
	req = httptest.NewRequest(http.MethodGet, "/api/v1/search?q=%E7%8B%AC%E8%A7%92%E5%85%BD", nil)
	resp, _ = app.Test(req)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("搜索状态 = %d", resp.StatusCode)
	}
	resp.Body.Close()
}
