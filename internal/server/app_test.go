package server

import (
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gofiber/fiber/v3"

	"bbs/internal/config"
	"bbs/internal/response"
)

func newTestApp() *fiber.App {
	return New(
		&config.Config{AllowedOrigins: "*"},
		Dependencies{},
		slog.New(slog.NewTextHandler(io.Discard, nil)),
	)
}

func doGet(t *testing.T, app *fiber.App, path string) (*http.Response, response.Envelope) {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, path, nil)
	resp, err := app.Test(req)
	if err != nil {
		t.Fatalf("app.Test(%s) error = %v", path, err)
	}
	var env response.Envelope
	_ = json.NewDecoder(resp.Body).Decode(&env)
	resp.Body.Close()
	return resp, env
}

func TestHealthz(t *testing.T) {
	resp, env := doGet(t, newTestApp(), "/healthz")
	if resp.StatusCode != http.StatusOK {
		t.Errorf("status = %d, want 200", resp.StatusCode)
	}
	if env.Code != "ok" {
		t.Errorf("code = %q, want ok", env.Code)
	}
	if env.RequestID == "" {
		t.Error("RequestID 应为非空")
	}
}

func TestNotFound(t *testing.T) {
	resp, env := doGet(t, newTestApp(), "/no-such-route")
	if resp.StatusCode != http.StatusNotFound {
		t.Errorf("status = %d, want 404", resp.StatusCode)
	}
	if env.Code != "not_found" {
		t.Errorf("code = %q, want not_found", env.Code)
	}
}

func TestMetricsEndpoint(t *testing.T) {
	app := newTestApp()
	if _, env := doGet(t, app, "/healthz"); env.Code != "ok" {
		t.Fatalf("healthz code = %q", env.Code)
	}
	req := httptest.NewRequest(http.MethodGet, "/metrics", nil)
	resp, err := app.Test(req)
	if err != nil {
		t.Fatalf("metrics error = %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("metrics status = %d, want 200", resp.StatusCode)
	}
	body, _ := io.ReadAll(resp.Body)
	if !bytes.Contains(body, []byte("http_requests_total")) {
		t.Error("metrics 响应缺少 http_requests_total")
	}
}
