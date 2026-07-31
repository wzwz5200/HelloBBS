package middleware

import (
	"strings"

	"github.com/gofiber/fiber/v3"

	"bbs/internal/auth"
	"bbs/internal/response"
)

const (
	LocalsUserID = "user_id"
	LocalsRole   = "role"
)

func AuthRequired(secret string) fiber.Handler {
	return func(c fiber.Ctx) error {
		header := c.Get("Authorization")
		if !strings.HasPrefix(header, "Bearer ") {
			return response.WriteError(c, response.NewError("auth_required", "请先登录", fiber.StatusUnauthorized))
		}
		token := strings.TrimSpace(strings.TrimPrefix(header, "Bearer "))
		claims, err := auth.ParseAccessToken(token, secret)
		if err != nil {
			return response.WriteError(c, response.NewError("auth_invalid", "登录状态无效或已过期", fiber.StatusUnauthorized))
		}
		c.Locals(LocalsUserID, claims.UserID)
		c.Locals(LocalsRole, claims.Role)
		return c.Next()
	}
}

func UserID(c fiber.Ctx) int64 {
	if v, ok := c.Locals(LocalsUserID).(int64); ok {
		return v
	}
	return 0
}

func Role(c fiber.Ctx) string {
	if v, ok := c.Locals(LocalsRole).(string); ok {
		return v
	}
	return ""
}

func RequireRole(roles ...string) fiber.Handler {
	return func(c fiber.Ctx) error {
		role := Role(c)
		for _, r := range roles {
			if role == r {
				return c.Next()
			}
		}
		return response.WriteError(c, response.NewError("forbidden", "没有权限", fiber.StatusForbidden))
	}
}

func OptionalAuth(secret string) fiber.Handler {
	return func(c fiber.Ctx) error {
		header := c.Get("Authorization")
		if strings.HasPrefix(header, "Bearer ") {
			token := strings.TrimSpace(strings.TrimPrefix(header, "Bearer "))
			if claims, err := auth.ParseAccessToken(token, secret); err == nil {
				c.Locals(LocalsUserID, claims.UserID)
				c.Locals(LocalsRole, claims.Role)
			}
		}
		return c.Next()
	}
}
