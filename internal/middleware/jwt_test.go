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
