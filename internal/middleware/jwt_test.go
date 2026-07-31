package middleware

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gofiber/fiber/v3"

	"bbs/internal/auth"
	"bbs/internal/response"
)

const testSecret = "test-secret"

func jwtApp() *fiber.App {
	app := fiber.New()
	app.Use(AuthRequired(testSecret))
	app.Get("/me", func(c fiber.Ctx) error {
		return response.OK(c, map[string]any{
			"user_id": UserID(c),
			"role":    Role(c),
		})
	})
	return app
}

func TestAuthRequiredMissingHeader(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/me", nil)
	resp, err := jwtApp().Test(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401", resp.StatusCode)
	}
}

func TestAuthRequiredValidToken(t *testing.T) {
	token, _ := auth.GenerateAccessToken(7, "user", testSecret, time.Minute)
	req := httptest.NewRequest(http.MethodGet, "/me", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := jwtApp().Test(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}
	var env response.Envelope
	_ = json.NewDecoder(resp.Body).Decode(&env)
	data, ok := env.Data.(map[string]any)
	if !ok || data["user_id"] != float64(7) || data["role"] != "user" {
		t.Errorf("Data = %v, want user_id=7 role=user", env.Data)
	}
}

func TestAuthRequiredInvalidToken(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/me", nil)
	req.Header.Set("Authorization", "Bearer not-a-jwt")
	resp, err := jwtApp().Test(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401", resp.StatusCode)
	}
}

func TestRequireRole(t *testing.T) {
	app := fiber.New()
	app.Use(AuthRequired(testSecret))
	app.Get("/admin", RequireRole("admin"), func(c fiber.Ctx) error {
		return c.SendString("ok")
	})
	app.Get("/mod", RequireRole("admin", "mod"), func(c fiber.Ctx) error {
		return c.SendString("ok")
	})

	userToken, _ := auth.GenerateAccessToken(1, "user", testSecret, time.Minute)
	modToken, _ := auth.GenerateAccessToken(2, "mod", testSecret, time.Minute)
	adminToken, _ := auth.GenerateAccessToken(3, "admin", testSecret, time.Minute)

	req := httptest.NewRequest(http.MethodGet, "/admin", nil)
	req.Header.Set("Authorization", "Bearer "+userToken)
	resp, _ := app.Test(req)
	if resp.StatusCode != http.StatusForbidden {
		t.Errorf("普通用户访问 admin = %d, want 403", resp.StatusCode)
	}

	req = httptest.NewRequest(http.MethodGet, "/admin", nil)
	req.Header.Set("Authorization", "Bearer "+adminToken)
	resp, _ = app.Test(req)
	if resp.StatusCode != http.StatusOK {
		t.Errorf("admin 访问 admin = %d, want 200", resp.StatusCode)
	}

	req = httptest.NewRequest(http.MethodGet, "/mod", nil)
	req.Header.Set("Authorization", "Bearer "+modToken)
	resp, _ = app.Test(req)
	if resp.StatusCode != http.StatusOK {
		t.Errorf("mod 访问 mod = %d, want 200", resp.StatusCode)
	}
}

func TestOptionalAuth(t *testing.T) {
	app := fiber.New()
	app.Use(OptionalAuth(testSecret))
	app.Get("/any", func(c fiber.Ctx) error {
		return response.OK(c, map[string]any{"user_id": UserID(c)})
	})

	req := httptest.NewRequest(http.MethodGet, "/any", nil)
	resp, _ := app.Test(req)
	if resp.StatusCode != http.StatusOK {
		t.Errorf("匿名访问 = %d, want 200", resp.StatusCode)
	}

	token, _ := auth.GenerateAccessToken(9, "user", testSecret, time.Minute)
	req = httptest.NewRequest(http.MethodGet, "/any", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	resp, _ = app.Test(req)
	var env response.Envelope
	_ = json.NewDecoder(resp.Body).Decode(&env)
	data, _ := env.Data.(map[string]any)
	if data["user_id"] != float64(9) {
		t.Errorf("user_id = %v, want 9", data["user_id"])
	}
}
