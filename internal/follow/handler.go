package follow

import (
	"context"
	"time"

	"github.com/gofiber/fiber/v3"

	"bbs/internal/middleware"
	"bbs/internal/response"
)

type Handler struct{ svc *Service }

func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

func (h *Handler) Toggle(c fiber.Ctx) error {
	id := fiber.Params[int64](c, "id")
	ctx, cancel := context.WithTimeout(c.Context(), 10*time.Second)
	defer cancel()
	following, err := h.svc.Toggle(ctx, middleware.UserID(c), id)
	if err != nil {
		return response.WriteError(c, response.NewError("self_follow", "不能关注自己", 400))
	}
	return response.OK(c, map[string]bool{"following": following})
}

func (h *Handler) Followers(c fiber.Ctx) error {
	id := fiber.Params[int64](c, "id")
	page := fiber.Query[int](c, "page", 1)
	pageSize := fiber.Query[int](c, "page_size", 20)
	if pageSize > 50 {
		pageSize = 50
	}
	ctx, cancel := context.WithTimeout(c.Context(), 10*time.Second)
	defer cancel()
	items, total, err := h.svc.Followers(ctx, id, page, pageSize)
	if err != nil {
		return response.WriteError(c, err)
	}
	return response.OK(c, map[string]any{"items": items, "total": total, "page": page, "page_size": pageSize})
}

func (h *Handler) Following(c fiber.Ctx) error {
	id := fiber.Params[int64](c, "id")
	page := fiber.Query[int](c, "page", 1)
	pageSize := fiber.Query[int](c, "page_size", 20)
	if pageSize > 50 {
		pageSize = 50
	}
	ctx, cancel := context.WithTimeout(c.Context(), 10*time.Second)
	defer cancel()
	items, total, err := h.svc.Following(ctx, id, page, pageSize)
	if err != nil {
		return response.WriteError(c, err)
	}
	return response.OK(c, map[string]any{"items": items, "total": total, "page": page, "page_size": pageSize})
}
