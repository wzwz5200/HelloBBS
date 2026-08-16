package server

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestDocsEndpoint(t *testing.T) {
	app := newTestApp()
	req := httptest.NewRequest(http.MethodGet, "/api/docs/openapi.yaml", nil)
	resp, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("状态 = %d, want 200", resp.StatusCode)
	}
	buf := make([]byte, 32)
	n, _ := resp.Body.Read(buf)
	if n < 7 || string(buf[:7]) != "openapi" {
		t.Errorf("响应不是 OpenAPI 文档: %q", buf[:n])
	}
}

func TestDocsV2Endpoint(t *testing.T) {
	app := newTestApp()
	req := httptest.NewRequest(http.MethodGet, "/api/docs/openapi-v2.yaml", nil)
	resp, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("状态 = %d, want 200", resp.StatusCode)
	}
	buf := make([]byte, 32)
	n, _ := resp.Body.Read(buf)
	if n < 7 || string(buf[:7]) != "openapi" {
		t.Errorf("响应不是 OpenAPI 文档: %q", buf[:n])
	}
}
