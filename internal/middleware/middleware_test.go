package middleware

import (
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gofiber/fiber/v3"
	"github.com/gofiber/fiber/v3/middleware/requestid"

	"bbs/internal/response"
)

func newApp(t *testing.T) (*fiber.App, *bytes.Buffer) {
	t.Helper()
	var buf bytes.Buffer
	log := slog.New(slog.NewJSONHandler(&buf, nil))

	app := fiber.New()
	app.Use(requestid.New())
	app.Use(Recover(log))
	app.Use(RequestLogger(log))
	app.Get("/normal", func(c fiber.Ctx) error {
		return response.OK(c, map[string]string{"x": "1"})
	})
	app.Get("/panic", func(c fiber.Ctx) error {
		panic("boom")
	})
	return app, &buf
}

func TestNormalRequestLogged(t *testing.T) {
	app, buf := newApp(t)
	req := httptest.NewRequest(http.MethodGet, "/normal", nil)
	resp, err := app.Test(req)
	if err != nil {
		t.Fatalf("app.Test error = %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}
	out := buf.String()
	if !strings.Contains(out, "http_request") {
		t.Errorf("日志缺少 http_request: %s", out)
	}
	if !strings.Contains(out, "/normal") {
		t.Errorf("日志缺少路径: %s", out)
	}
}

func TestPanicRecovered(t *testing.T) {
	app, buf := newApp(t)
	req := httptest.NewRequest(http.MethodGet, "/panic", nil)
	resp, err := app.Test(req)
	if err != nil {
		t.Fatalf("app.Test error = %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", resp.StatusCode)
	}
	var env response.Envelope
	if err := json.NewDecoder(resp.Body).Decode(&env); err != nil {
		t.Fatalf("解码失败: %v", err)
	}
	if env.Code != "internal_error" {
		t.Errorf("code = %q, want internal_error", env.Code)
	}
	if env.RequestID == "" {
		t.Error("RequestID 应为非空")
	}
	if !strings.Contains(buf.String(), "panic_recovered") {
		t.Error("日志缺少 panic_recovered")
	}
}

var _ = io.Discard
