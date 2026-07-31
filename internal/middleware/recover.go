package middleware

import (
	"log/slog"
	"runtime/debug"

	"github.com/gofiber/fiber/v3"

	"bbs/internal/response"
)

func Recover(log *slog.Logger) fiber.Handler {
	return func(c fiber.Ctx) error {
		defer func() {
			if r := recover(); r != nil {
				log.Error("panic_recovered",
					"error", r,
					"stack", string(debug.Stack()),
					"request_id", c.RequestID(),
				)
				_ = response.WriteError(c, response.NewError("internal_error", "服务器内部错误", fiber.StatusInternalServerError))
			}
		}()
		return c.Next()
	}
}
