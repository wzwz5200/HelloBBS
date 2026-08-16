package resource

import (
	"context"
	"time"

	"github.com/gofiber/fiber/v3"

	"bbs/internal/middleware"
	"bbs/internal/response"
)

type Handler struct{ svc *Service }

func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

func (h *Handler) Unlock(c fiber.Ctx) error {
	ctx, cancel := context.WithTimeout(c.Context(), 10*time.Second)
	defer cancel()
	dto, err := h.svc.Unlock(ctx, fiber.Params[int64](c, "id"), middleware.UserID(c))
	if err != nil {
		return response.WriteError(c, err)
	}
	return response.OK(c, dto)
}
