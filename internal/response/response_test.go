package response

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gofiber/fiber/v3"
	"github.com/gofiber/fiber/v3/middleware/requestid"
)

func newApp() *fiber.App {
	app := fiber.New()
	app.Use(requestid.New())
	app.Get("/ok", func(c fiber.Ctx) error {
		return OK(c, map[string]string{"a": "b"})
	})
	app.Get("/apperr", func(c fiber.Ctx) error {
		return WriteError(c, NewError("auth_invalid", "凭证无效", fiber.StatusUnauthorized))
	})
	app.Get("/unknownerr", func(c fiber.Ctx) error {
		return WriteError(c, errors.New("boom"))
	})
	return app
}

func doRequest(t *testing.T, app *fiber.App, path string) (Envelope, int) {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, path, nil)
	resp, err := app.Test(req)
	if err != nil {
		t.Fatalf("app.Test(%s) error = %v", path, err)
	}
	defer resp.Body.Close()
	var env Envelope
	if err := json.NewDecoder(resp.Body).Decode(&env); err != nil {
		t.Fatalf("解码响应失败: %v", err)
	}
	return env, resp.StatusCode
}

func TestOK(t *testing.T) {
	env, status := doRequest(t, newApp(), "/ok")
	if status != http.StatusOK {
		t.Errorf("status = %d, want 200", status)
	}
	if env.Code != "ok" || env.Message != "ok" {
		t.Errorf("code/message = %q/%q, want ok/ok", env.Code, env.Message)
	}
	data, ok := env.Data.(map[string]any)
	if !ok || data["a"] != "b" {
		t.Errorf("Data = %v, want map[a:b]", env.Data)
	}
	if env.RequestID == "" {
		t.Error("RequestID 应为非空")
	}
}

func TestAppError(t *testing.T) {
	env, status := doRequest(t, newApp(), "/apperr")
	if status != http.StatusUnauthorized {
		t.Errorf("status = %d, want 401", status)
	}
	if env.Code != "auth_invalid" || env.Message != "凭证无效" {
		t.Errorf("code/message = %q/%q, want auth_invalid/凭证无效", env.Code, env.Message)
	}
}

func TestUnknownError(t *testing.T) {
	env, status := doRequest(t, newApp(), "/unknownerr")
	if status != http.StatusInternalServerError {
		t.Errorf("status = %d, want 500", status)
	}
	if env.Code != "internal_error" {
		t.Errorf("code = %q, want internal_error", env.Code)
	}
}
